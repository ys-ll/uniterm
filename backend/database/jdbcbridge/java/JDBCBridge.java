import java.io.BufferedReader;
import java.io.File;
import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.io.Reader;
import java.lang.reflect.Constructor;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.charset.StandardCharsets;
import java.sql.Clob;
import java.sql.Connection;
import java.sql.DatabaseMetaData;
import java.sql.Driver;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.ResultSetMetaData;
import java.sql.SQLException;
import java.sql.Statement;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Properties;
import java.util.ServiceLoader;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * uniTerm JDBC bridge. Sits between the Go host process and JDBC drivers:
 * reads JSON-line requests from stdin, runs them against java.sql, and writes
 * JSON-line responses to stdout. Only the JDK standard library is used so the
 * built jar stays dependency-free (< 100 KB).
 *
 * Protocol (one JSON object per line):
 *   request  {"id":N,"op":"open","url":"jdbc:...","driverClass":"...","user":"...","password":"...","props":{"k":"v"}}
 *   response {"id":N,"ok":true,"conn":C,"product":"...","version":"..."}
 *   request  {"id":N,"op":"query","conn":C,"sql":"...","args":[...]}
 *   response {"id":N,"cols":[...],"types":[...],"more":true}
 *            {"id":N,"rows":[[...]],"more":true}          (chunks of ROW_CHUNK)
 *            {"id":N,"rows":[],"more":false}              (terminal frame)
 *   request  {"id":N,"op":"exec","conn":C,"sql":"...","args":[...]}
 *   response {"id":N,"ok":true,"updateCount":M}
 *   request  {"id":N,"op":"tx","conn":C,"action":"begin|commit|rollback"}
 *   request  {"id":N,"op":"close","conn":C}
 *   request  {"id":N,"op":"cancel","target":M}   (ctrl lane, answers immediately)
 *   request  {"id":N,"op":"ping"} / {"id":N,"op":"shutdown"}
 *   error    {"id":N,"error":"msg","type":"java.sql.SQLException","hint":"..."}
 *
 * Binary values travel as {"__bin":"<base64>"} in both directions. Everything
 * else is JSON string/number/boolean/null. JDBC driver stdout chatter is
 * redirected to stderr so it can never corrupt the protocol stream.
 */
public class JDBCBridge {

    private static final int ROW_CHUNK = 500;

    /** stdout as captured at startup: the only writer allowed on the pipe. */
    private static final PrintStream PROTOCOL_OUT = openProtocolOut();

    private static PrintStream openProtocolOut() {
        try {
            return new PrintStream(new FileOutputStream(FileDescriptor.out), true, "UTF-8");
        } catch (java.io.UnsupportedEncodingException e) {
            throw new AssertionError("UTF-8 always supported", e);
        }
    }
    private static final Object OUT_LOCK = new Object();

    private final Map<Long, ConnEntry> conns = new ConcurrentHashMap<>();
    private final Map<Long, Statement> running = new ConcurrentHashMap<>();
    private final ExecutorService opPool = Executors.newFixedThreadPool(8);
    private final ExecutorService ctrlPool = Executors.newSingleThreadExecutor();
    private volatile boolean closed = false;

    private static final class ConnEntry {
        final Connection conn;
        final URLClassLoader loader;
        // pg-family drivers reject "$N" as a JDBC parameter marker (only "?"
        // is accepted), while provider-side SQL for this family is written in
        // the native pgx "$N" style. Executed statements get translated.
        final String flavor;
        ConnEntry(Connection conn, URLClassLoader loader, String flavor) {
            this.conn = conn;
            this.loader = loader;
            this.flavor = flavor;
        }
    }

    public static void main(String[] args) throws IOException {
        // JDBC drivers love writing to stdout; silence the stream they see so
        // the protocol channel stays clean.
        System.setOut(System.err);
        new JDBCBridge().run();
    }

    private void run() {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8), 1 << 16);
        String line;
        try {
            while ((line = in.readLine()) != null) {
                final String l = line;
                if (l.trim().isEmpty()) {
                    continue;
                }
                Object parsed;
                try {
                    parsed = MiniJson.parse(l);
                } catch (Exception e) {
                    respond(err(null, "bad request line: " + e.getMessage()));
                    continue;
                }
                if (!(parsed instanceof Map)) {
                    respond(err(null, "bad request: not a JSON object"));
                    continue;
                }
                @SuppressWarnings("unchecked")
                final Map<String, Object> req = (Map<String, Object>) parsed;
                final Object id = req.get("id");
                final String op = str(req.get("op"));
                if ("cancel".equals(op) || "ping".equals(op) || "shutdown".equals(op)) {
                    ctrlPool.execute(new Runnable() { public void run() { handle(req); } });
                } else {
                    opPool.execute(new Runnable() { public void run() { handle(req); } });
                }
            }
        } catch (IOException e) {
            // stdin closed: fall through to shutdown
        }
        shutdown();
    }

    private void shutdown() {
        if (closed) {
            return;
        }
        closed = true;
        for (ConnEntry e : conns.values()) {
            try {
                e.conn.close();
            } catch (Exception ignore) {
                // best effort
            }
        }
        conns.clear();
        opPool.shutdownNow();
        ctrlPool.shutdownNow();
        PROTOCOL_OUT.flush();
        System.exit(0);
    }

    // ── request dispatch ────────────────────────────────────────────────────

    private void handle(Map<String, Object> req) {
        Object id = req.get("id");
        String op = str(req.get("op"));
        try {
            if ("open".equals(op)) {
                handleOpen(req, id);
            } else if ("query".equals(op) || "exec".equals(op)) {
                handleQueryExec(req, id, "query".equals(op));
            } else if ("tx".equals(op)) {
                handleTx(req, id);
            } else if ("close".equals(op)) {
                handleClose(req, id);
            } else if ("cancel".equals(op)) {
                handleCancel(req, id);
            } else if ("meta".equals(op)) {
                handleMeta(req, id);
            } else if ("ping".equals(op)) {
                Map<String, Object> resp = ok(id);
                resp.put("java", System.getProperty("java.version"));
                resp.put("conns", Long.valueOf(conns.size()));
                respond(resp);
            } else if ("shutdown".equals(op)) {
                respond(ok(id));
                shutdown();
            } else {
                respond(err(id, "unknown op: " + op));
            }
        } catch (Throwable t) {
            respond(err(id, t));
        }
    }

    // ── open ────────────────────────────────────────────────────────────────

    private void handleOpen(Map<String, Object> req, Object id) throws Exception {
        String url = str(req.get("url"));
        String driverClass = str(req.get("driverClass"));
        if (url.isEmpty()) {
            respond(err(id, "missing url"));
            return;
        }
        URLClassLoader loader = null;
        try {
            loader = buildLoader(req.get("jars"));
            Driver driver = resolveDriver(driverClass, loader);
            Properties props = new Properties();
            Object propsObj = req.get("props");
            if (propsObj instanceof Map) {
                for (Object en0 : ((Map<?, ?>) propsObj).entrySet()) {
                    Map.Entry<?, ?> en = (Map.Entry<?, ?>) en0;
                    if (en.getKey() != null && en.getValue() != null) {
                        props.setProperty(String.valueOf(en.getKey()), str(en.getValue()));
                    }
                }
            }
            String user = str(req.get("user"));
            String password = str(req.get("password"));
            if (!user.isEmpty()) {
                props.setProperty("user", user);
            }
            if (!password.isEmpty()) {
                props.setProperty("password", password);
            }
            Connection conn;
            if (driver != null) {
                conn = driver.connect(url, props);
                if (conn == null) {
                    respond(err(id, "driver " + (driverClass.isEmpty() ? "(auto)" : driverClass)
                            + " does not accept url: " + url));
                    return;
                }
            } else {
                conn = DriverManagerConnect(url, props);
            }
            // Optional default catalog/database (JDBC-standard setCatalog):
            // mirrors how native DSNs select a database at connect time.
            // Drivers without catalog support may throw — tolerate and go on,
            // the driver then behaves as if no default database was set.
            String catalog = str(req.get("catalog"));
            if (!catalog.isEmpty()) {
                try {
                    conn.setCatalog(catalog);
                } catch (Throwable ignore) {
                    // driver does not support catalogs
                }
            }
            long connId = nextConnId();
            conns.put(Long.valueOf(connId), new ConnEntry(conn, loader, flavorOf(url, driverClass)));
            Map<String, Object> resp = ok(id);
            resp.put("conn", Long.valueOf(connId));
            try {
                resp.put("product", conn.getMetaData().getDatabaseProductName());
                resp.put("version", conn.getMetaData().getDatabaseProductVersion());
                // Report the requested catalog first: some drivers echo back
                // URL-embedded junk from getCatalog() (e.g. YashanDB returns
                // "db?compatVector=mysql"), which would poison tree node names.
                String cat = str(req.get("catalog"));
                if (cat.isEmpty()) {
                    String got = conn.getCatalog();
                    if (got != null) cat = got;
                }
                if (!cat.isEmpty()) {
                    resp.put("catalog", cat);
                }
                String usr = conn.getMetaData().getUserName();
                if (usr != null && !usr.isEmpty()) {
                    resp.put("user", usr);
                }
            } catch (Throwable ignore) {
                // metadata is best-effort
            }
            respond(resp);
        } catch (Throwable t) {
            // Serialize the error BEFORE closing the loader: drivers like the
            // Db2 JCC resolve message-text classes lazily through the
            // connection's classloader, and a closed loader turns
            // getMessage() into NoClassDefFoundError, masking the real error.
            Map<String, Object> e = err(id, t);
            if (t instanceof ClassNotFoundException) {
                e.put("hint", "driver class not found; put the driver jar into the drivers/ directory and check driverClass");
            }
            if (loader != null) {
                try {
                    loader.close();
                } catch (IOException ignore) {
                    // best effort
                }
            }
            respond(e);
        }
    }

    private static long connSeq = 0;

    private static synchronized long nextConnId() {
        return ++connSeq;
    }

    /** One URLClassLoader per connection over the requested jars. Each plugin
     * connection passes its own jar list, so unrelated drivers (and their
     * bundled dependencies) never share a classloader. Empty list falls back
     * to every jar in the drivers directory. */
    private URLClassLoader buildLoader(Object jarsParam) throws IOException {
        List<URL> urls = new ArrayList<URL>();
        if (jarsParam instanceof List) {
            for (Object o : (List<?>) jarsParam) {
                if (o == null) continue;
                File f = new File(String.valueOf(o));
                if (f.isFile()) {
                    urls.add(f.toURI().toURL());
                }
            }
        }
        if (urls.isEmpty()) {
            File[] jars = driversDir().listFiles(new java.io.FilenameFilter() {
                public boolean accept(File d, String n) {
                    return n.toLowerCase().endsWith(".jar");
                }
            });
            if (jars != null) {
                for (File f : jars) {
                    urls.add(f.toURI().toURL());
                }
            }
        }
        return new URLClassLoader(urls.toArray(new URL[0]), JDBCBridge.class.getClassLoader());
    }

    /** Drivers directory next to the bridge jar (set by the Go host via
     * -Duniterm.drivers.dir) or ./drivers as a fallback. */
    private static File driversDir() {
        String prop = System.getProperty("uniterm.drivers.dir");
        if (prop != null && !prop.isEmpty()) {
            return new File(prop);
        }
        return new File("drivers");
    }

    private Driver resolveDriver(String driverClass, URLClassLoader loader) throws Exception {
        if (driverClass != null && !driverClass.isEmpty()) {
            Class<?> cls = Class.forName(driverClass, true, loader);
            // Newer drivers expose a static instance; older ones need a ctor.
            try {
                java.lang.reflect.Field f = cls.getField("INSTANCE");
                Object v = f.get(null);
                if (v instanceof Driver) {
                    return (Driver) v;
                }
            } catch (NoSuchFieldException ignore) {
                // fall through to newInstance
            }
            try {
                Constructor<?> c = cls.getDeclaredConstructor();
                c.setAccessible(true);
                Object v = c.newInstance();
                if (v instanceof Driver) {
                    return (Driver) v;
                }
            } catch (Exception ignore) {
                // fall through to asSubclass check
            }
            return cls.asSubclass(Driver.class).newInstance();
        }
        // No explicit class: try every SPI-declared driver in the loader.
        java.util.Iterator<Driver> it = ServiceLoader.load(Driver.class, loader).iterator();
        while (it.hasNext()) {
            try {
                return it.next();
            } catch (Throwable ignore) {
                // a broken jar in drivers/ should not block the others
            }
        }
        return null;
    }

    /** DriverManager fallback for system-classloader drivers; only used when
     * neither driverClass nor a SPI entry resolved. */
    private static Connection DriverManagerConnect(String url, Properties props) throws SQLException {
        java.sql.DriverManager.setLoginTimeout(0);
        return java.sql.DriverManager.getConnection(url, props);
    }

    // ── query / exec ────────────────────────────────────────────────────────

    private void handleQueryExec(Map<String, Object> req, Object id, boolean streaming) throws Exception {
        ConnEntry entry = requireConn(id, req);
        String sql = toJdbcSql(entry, str(req.get("sql")));
        List<Object> args = req.get("args") instanceof List ? asList(req.get("args")) : new ArrayList<Object>();
        Statement stmt = null;
        ResultSet rs = null;
        Long stmtKey = Long.valueOf(((Number) id).longValue());
        try {
            ResultSet localRs;
            if (streaming) {
                // query op: executeQuery — some drivers misreport
                // Statement.execute() for SELECTs, which would surface as
                // empty result sets.
                if (args.isEmpty()) {
                    stmt = entry.conn.createStatement();
                    running.put(stmtKey, stmt);
                    localRs = ((Statement) stmt).executeQuery(sql);
                } else {
                    PreparedStatement ps = entry.conn.prepareStatement(sql);
                    stmt = ps;
                    running.put(stmtKey, stmt);
                    for (int i = 0; i < args.size(); i++) {
                        ps.setObject(i + 1, decodeArg(args.get(i)));
                    }
                    // A PreparedStatement must be executed without an SQL
                    // argument: execute(sql) would run the raw string and hit
                    // unbound "?".
                    localRs = ps.executeQuery();
                }
            } else {
                // exec op: executeUpdate covers writes and DDL; SELECTs are
                // routed to the query op by database/sql.
                if (args.isEmpty()) {
                    stmt = entry.conn.createStatement();
                    running.put(stmtKey, stmt);
                    localRs = null;
                    Map<String, Object> resp = ok(id);
                    resp.put("updateCount", Long.valueOf(((Statement) stmt).executeUpdate(sql)));
                    respond(resp);
                    return;
                } else {
                    PreparedStatement ps = entry.conn.prepareStatement(sql);
                    stmt = ps;
                    running.put(stmtKey, stmt);
                    for (int i = 0; i < args.size(); i++) {
                        ps.setObject(i + 1, decodeArg(args.get(i)));
                    }
                    localRs = null;
                    Map<String, Object> resp = ok(id);
                    resp.put("updateCount", Long.valueOf(ps.executeUpdate()));
                    respond(resp);
                    return;
                }
            }
            rs = localRs;
            ResultSetMetaData md = rs.getMetaData();
            int n = md.getColumnCount();
            List<Object> cols = new ArrayList<Object>(n);
            List<Object> types = new ArrayList<Object>(n);
            for (int i = 1; i <= n; i++) {
                cols.add(md.getColumnLabel(i));
                types.add(md.getColumnTypeName(i));
            }
            Map<String, Object> header = ok(id);
            header.put("cols", cols);
            header.put("types", types);
            header.put("more", Boolean.TRUE);
            respond(header);

            List<Object> chunk = new ArrayList<Object>(ROW_CHUNK);
            while (rs.next()) {
                List<Object> row = new ArrayList<Object>(n);
                for (int i = 1; i <= n; i++) {
                    row.add(normalize(rs.getObject(i)));
                }
                chunk.add(row);
                if (chunk.size() >= ROW_CHUNK) {
                    Map<String, Object> fr = new LinkedHashMap<String, Object>();
                    fr.put("id", id);
                    fr.put("rows", chunk);
                    fr.put("more", Boolean.TRUE);
                    respond(fr);
                    chunk = new ArrayList<Object>(ROW_CHUNK);
                }
            }
            Map<String, Object> tail = new LinkedHashMap<String, Object>();
            tail.put("id", id);
            tail.put("rows", chunk);
            tail.put("more", Boolean.FALSE);
            respond(tail);
        } catch (Throwable t) {
            if (streaming && rs != null) {
                // header already sent: report the failure as an error frame so
                // the Go-side rows iterator aborts instead of hanging.
                respond(err(id, t));
            } else {
                respond(err(id, t));
            }
        } finally {
            running.remove(stmtKey);
            if (rs != null) {
                try {
                    rs.close();
                } catch (SQLException ignore) {
                    // best effort
                }
            }
            if (stmt != null) {
                try {
                    stmt.close();
                } catch (SQLException ignore) {
                    // best effort
                }
            }
        }
    }

    // ── tx / close / cancel ─────────────────────────────────────────────────

    private void handleTx(Map<String, Object> req, Object id) throws Exception {
        ConnEntry entry = requireConn(id, req);
        String action = str(req.get("action"));
        if ("begin".equals(action)) {
            entry.conn.setAutoCommit(false);
        } else if ("commit".equals(action)) {
            entry.conn.commit();
            entry.conn.setAutoCommit(true);
        } else if ("rollback".equals(action)) {
            entry.conn.rollback();
            entry.conn.setAutoCommit(true);
        } else {
            respond(err(id, "unknown tx action: " + action));
            return;
        }
        respond(ok(id));
    }

    private void handleClose(Map<String, Object> req, Object id) throws Exception {
        Object key = req.get("conn");
        if (key instanceof Number) {
            ConnEntry entry = conns.remove(Long.valueOf(((Number) key).longValue()));
            if (entry != null) {
                try {
                    entry.conn.close();
                } catch (SQLException ignore) {
                    // best effort
                }
                try {
                    entry.loader.close();
                } catch (IOException ignore) {
                    // best effort
                }
            }
        }
        respond(ok(id));
    }

    /** Metadata browsing via java.sql.DatabaseMetaData. One frame with the
     * full result (catalog/schema/table/column lists are bounded in practice):
     * kind=catalogs|schemas|tables|columns|pks|indexes, with catalog /
     * schemaPattern / namePattern narrowing per kind. */
    private void handleMeta(Map<String, Object> req, Object id) throws Exception {
        ConnEntry entry = requireConn(id, req);
        String kind = str(req.get("kind"));
        DatabaseMetaData md = entry.conn.getMetaData();
        String catalog = emptyToNull(str(req.get("catalog")));
        String schemaPattern = emptyToNull(str(req.get("schemaPattern")));
        String namePattern = emptyToNull(str(req.get("namePattern")));
        ResultSet rs;
        switch (kind) {
            case "catalogs":
                rs = md.getCatalogs();
                break;
            case "schemas":
                // Catalog-aware overload (JDBC 4.1) filters drivers that host
                // schemas per catalog (Trino, SQL Server); older drivers lacking
                // the method or rejecting the catalog fall back to the plain form.
                if (catalog != null) {
                    try {
                        rs = md.getSchemas(catalog, schemaPattern);
                    } catch (SQLException | AbstractMethodError | UnsupportedOperationException e) {
                        rs = md.getSchemas();
                    }
                } else {
                    rs = md.getSchemas();
                }
                break;
            case "tables":
                rs = md.getTables(catalog, schemaPattern, namePattern == null ? "%" : namePattern,
                        new String[]{"TABLE", "VIEW"});
                break;
            case "columns":
                rs = md.getColumns(catalog, schemaPattern, namePattern == null ? "%" : namePattern, "%");
                break;
            case "pks":
                rs = md.getPrimaryKeys(catalog, schemaPattern, str(req.get("name")));
                break;
            case "indexes":
                rs = md.getIndexInfo(catalog, schemaPattern, str(req.get("name")), false, false);
                break;
            default:
                respond(err(id, "unknown meta kind: " + kind));
                return;
        }
        try {
            ResultSetMetaData rmd = rs.getMetaData();
            int n = rmd.getColumnCount();
            List<Object> cols = new ArrayList<Object>(n);
            for (int i = 1; i <= n; i++) {
                cols.add(rmd.getColumnLabel(i));
            }
            List<Object> rows = new ArrayList<Object>();
            while (rs.next()) {
                List<Object> row = new ArrayList<Object>(n);
                for (int i = 1; i <= n; i++) {
                    row.add(normalize(rs.getObject(i)));
                }
                rows.add(row);
            }
            Map<String, Object> resp = ok(id);
            resp.put("cols", cols);
            resp.put("rows", rows);
            respond(resp);
        } finally {
            try {
                rs.close();
            } catch (SQLException ignore) {
                // best effort
            }
        }
    }

    private static String emptyToNull(String s) {
        return (s == null || s.isEmpty()) ? null : s;
    }

    private void handleCancel(Map<String, Object> req, Object id) {
        Object target = req.get("target");
        if (target instanceof Number) {
            Statement st = running.get(Long.valueOf(((Number) target).longValue()));
            if (st != null) {
                try {
                    st.cancel();
                } catch (Throwable ignore) {
                    // best effort; the query thread reports the real outcome
                }
            }
        }
        respond(ok(id));
    }

    // ── helpers ─────────────────────────────────────────────────────────────

    private ConnEntry requireConn(Object id, Map<String, Object> req) throws SQLException {
        Object key = req.get("conn");
        if (key instanceof Number) {
            ConnEntry e = conns.get(Long.valueOf(((Number) key).longValue()));
            if (e != null) {
                return e;
            }
        }
        throw new SQLException("unknown connection: " + key);
    }

    /** pg-family providers write "$N" placeholders (native pgx style); pg
     * JDBC only accepts "?". Translate for pg-flavor connections. */
    private static String flavorOf(String url, String driverClass) {
        if (url.startsWith("jdbc:postgresql") || driverClass.toLowerCase().contains("postgresql")) {
            return "pg";
        }
        if (url.startsWith("jdbc:sqlserver") || driverClass.toLowerCase().contains("sqlserver")) {
            return "sqlserver";
        }
        if (url.startsWith("jdbc:oracle") || driverClass.toLowerCase().contains("oracle")) {
            return "oracle";
        }
        return "generic";
    }

    /** Translates the native driver placeholder styles ($N / @pN / :N) into
     * JDBC "?" for the flavors whose drivers reject their native style inside
     * JDBC prepared statements. */
    private static String toJdbcSql(ConnEntry entry, String sql) {
        if (sql.indexOf('$') < 0 && sql.indexOf("@p") < 0 && sql.indexOf(":") < 0) {
            return sql;
        }
        switch (entry.flavor) {
            case "pg":
                return sql.replaceAll("\\$\\d+", "?");
            case "sqlserver":
                return sql.replaceAll("\\@p\\d+", "?");
            case "oracle":
                return sql.replaceAll("\\:\\d+", "?");
            default:
                return sql;
        }
    }

    /** Converts a JDBC value into a protocol-safe JSON value. */
    private static Object normalize(Object v) throws SQLException {
        if (v == null) {
            return null;
        }
        if (v instanceof byte[]) {
            Map<String, Object> bin = new LinkedHashMap<String, Object>();
            bin.put("__bin", Base64.getEncoder().encodeToString((byte[]) v));
            return bin;
        }
        if (v instanceof Timestamp) {
            return ((Timestamp) v).toInstant().toString();
        }
        if (v instanceof java.sql.Date || v instanceof java.sql.Time) {
            return String.valueOf(v);
        }
        if (v instanceof Clob) {
            Clob c = (Clob) v;
            return c.getSubString(1, (int) c.length());
        }
        if (v instanceof Integer || v instanceof Long || v instanceof Short || v instanceof Byte) {
            return Long.valueOf(((Number) v).longValue());
        }
        if (v instanceof BigInteger) {
            BigInteger b = (BigInteger) v;
            try {
                return Long.valueOf(b.longValueExact());
            } catch (ArithmeticException ignore) {
                return b.toString();
            }
        }
        if (v instanceof Double || v instanceof Float) {
            return Double.valueOf(((Number) v).doubleValue());
        }
        if (v instanceof BigDecimal) {
            BigDecimal d = (BigDecimal) v;
            try {
                return Long.valueOf(d.longValueExact());
            } catch (ArithmeticException ignore) {
                return d.toPlainString();
            }
        }
        if (v instanceof Boolean) {
            return v;
        }
        return String.valueOf(v);
    }

    /** Decodes one protocol argument into a JDBC setObject value. */
    private static Object decodeArg(Object v) {
        if (v instanceof Map) {
            Object bin = ((Map<?, ?>) v).get("__bin");
            if (bin instanceof String) {
                return Base64.getDecoder().decode((String) bin);
            }
        }
        return v; // String/Long/Double/Boolean/null pass through
    }

    private static List<Object> asList(Object o) {
        @SuppressWarnings("unchecked")
        List<Object> l = (List<Object>) o;
        return l;
    }

    private static String str(Object o) {
        return o == null ? "" : String.valueOf(o);
    }

    private static Map<String, Object> ok(Object id) {
        Map<String, Object> m = new LinkedHashMap<String, Object>();
        m.put("id", id);
        m.put("ok", Boolean.TRUE);
        return m;
    }

    private static Map<String, Object> err(Object id, Throwable t) {
        Map<String, Object> m = new LinkedHashMap<String, Object>();
        m.put("id", id);
        String msg = t.getMessage();
        m.put("error", msg == null || msg.isEmpty() ? t.toString() : msg);
        m.put("type", t.getClass().getName());
        return m;
    }

    private static Map<String, Object> err(Object id, String msg) {
        Map<String, Object> m = new LinkedHashMap<String, Object>();
        m.put("id", id);
        m.put("error", msg);
        return m;
    }

    /** The single protocol write point: one line, flushed atomically. */
    private static void respond(Map<String, Object> resp) {
        StringBuilder sb = new StringBuilder(256);
        MiniJson.write(resp, sb);
        synchronized (OUT_LOCK) {
            PROTOCOL_OUT.print(sb);
            PROTOCOL_OUT.print('\n');
            PROTOCOL_OUT.flush();
        }
    }

    // ── minimal JSON (parse + write, JDK-only) ──────────────────────────────

    static final class MiniJson {
        private MiniJson() {
        }

        static Object parse(String s) {
            P p = new P(s);
            p.ws();
            Object v = p.value();
            p.ws();
            if (p.i < p.n) {
                throw new IllegalArgumentException("trailing content at " + p.i);
            }
            return v;
        }

        private static final class P {
            final String s;
            final int n;
            int i;

            P(String s) {
                this.s = s;
                this.n = s.length();
            }

            void ws() {
                while (i < n) {
                    char c = s.charAt(i);
                    if (c == ' ' || c == '\t' || c == '\n' || c == '\r') {
                        i++;
                    } else {
                        break;
                    }
                }
            }

            Object value() {
                if (i >= n) {
                    throw new IllegalArgumentException("unexpected end of input");
                }
                char c = s.charAt(i);
                switch (c) {
                    case '{': return object();
                    case '[': return array();
                    case '"': return string();
                    case 't': expect("true"); return Boolean.TRUE;
                    case 'f': expect("false"); return Boolean.FALSE;
                    case 'n': expect("null"); return null;
                    default: return number();
                }
            }

            void expect(String word) {
                if (!s.startsWith(word, i)) {
                    throw new IllegalArgumentException("invalid literal at " + i);
                }
                i += word.length();
            }

            Map<String, Object> object() {
                Map<String, Object> m = new LinkedHashMap<String, Object>();
                i++; // {
                ws();
                if (i < n && s.charAt(i) == '}') {
                    i++;
                    return m;
                }
                while (true) {
                    ws();
                    if (i >= n || s.charAt(i) != '"') {
                        throw new IllegalArgumentException("expected key at " + i);
                    }
                    String k = string();
                    ws();
                    if (i >= n || s.charAt(i) != ':') {
                        throw new IllegalArgumentException("expected ':' at " + i);
                    }
                    i++;
                    ws();
                    m.put(k, value());
                    ws();
                    if (i >= n) {
                        throw new IllegalArgumentException("unterminated object");
                    }
                    char c = s.charAt(i++);
                    if (c == '}') {
                        return m;
                    }
                    if (c != ',') {
                        throw new IllegalArgumentException("expected ',' or '}' at " + (i - 1));
                    }
                }
            }

            List<Object> array() {
                List<Object> l = new ArrayList<Object>();
                i++; // [
                ws();
                if (i < n && s.charAt(i) == ']') {
                    i++;
                    return l;
                }
                while (true) {
                    ws();
                    l.add(value());
                    ws();
                    if (i >= n) {
                        throw new IllegalArgumentException("unterminated array");
                    }
                    char c = s.charAt(i++);
                    if (c == ']') {
                        return l;
                    }
                    if (c != ',') {
                        throw new IllegalArgumentException("expected ',' or ']' at " + (i - 1));
                    }
                }
            }

            String string() {
                i++; // opening quote
                StringBuilder sb = new StringBuilder();
                while (i < n) {
                    char c = s.charAt(i++);
                    if (c == '"') {
                        return sb.toString();
                    }
                    if (c == '\\') {
                        if (i >= n) {
                            break;
                        }
                        char e = s.charAt(i++);
                        switch (e) {
                            case '"': sb.append('"'); break;
                            case '\\': sb.append('\\'); break;
                            case '/': sb.append('/'); break;
                            case 'b': sb.append('\b'); break;
                            case 'f': sb.append('\f'); break;
                            case 'n': sb.append('\n'); break;
                            case 'r': sb.append('\r'); break;
                            case 't': sb.append('\t'); break;
                            case 'u':
                                if (i + 4 > n) {
                                    throw new IllegalArgumentException("bad \\u escape");
                                }
                                sb.append((char) Integer.parseInt(s.substring(i, i + 4), 16));
                                i += 4;
                                break;
                            default:
                                throw new IllegalArgumentException("bad escape \\" + e);
                        }
                    } else {
                        sb.append(c);
                    }
                }
                throw new IllegalArgumentException("unterminated string");
            }

            Object number() {
                int start = i;
                boolean fp = false;
                while (i < n) {
                    char c = s.charAt(i);
                    if ((c >= '0' && c <= '9') || c == '-' || c == '+') {
                        i++;
                    } else if (c == '.' || c == 'e' || c == 'E') {
                        fp = true;
                        i++;
                    } else {
                        break;
                    }
                }
                if (i == start) {
                    throw new IllegalArgumentException("unexpected char '" + s.charAt(i) + "' at " + i);
                }
                String tok = s.substring(start, i);
                if (fp) {
                    return Double.valueOf(Double.parseDouble(tok));
                }
                try {
                    return Long.valueOf(Long.parseLong(tok));
                } catch (NumberFormatException ignore) {
                    return new java.math.BigDecimal(tok);
                }
            }
        }

        static void write(Object v, StringBuilder sb) {
            if (v == null) {
                sb.append("null");
            } else if (v instanceof String) {
                writeString((String) v, sb);
            } else if (v instanceof Boolean) {
                sb.append(((Boolean) v).booleanValue() ? "true" : "false");
            } else if (v instanceof Double || v instanceof Float) {
                double d = ((Number) v).doubleValue();
                if (Double.isNaN(d) || Double.isInfinite(d)) {
                    writeString(String.valueOf(d), sb);
                } else {
                    sb.append(Double.toString(d));
                }
            } else if (v instanceof Number) {
                sb.append(((Number) v).toString());
            } else if (v instanceof Map) {
                sb.append('{');
                boolean first = true;
                for (Map.Entry<?, ?> e : ((Map<?, ?>) v).entrySet()) {
                    if (!first) {
                        sb.append(',');
                    }
                    first = false;
                    writeString(String.valueOf(e.getKey()), sb);
                    sb.append(':');
                    write(e.getValue(), sb);
                }
                sb.append('}');
            } else if (v instanceof List) {
                sb.append('[');
                boolean first = true;
                for (Object o : (List<?>) v) {
                    if (!first) {
                        sb.append(',');
                    }
                    first = false;
                    write(o, sb);
                }
                sb.append(']');
            } else {
                writeString(String.valueOf(v), sb);
            }
        }

        private static void writeString(String s, StringBuilder sb) {
            sb.append('"');
            for (int i = 0; i < s.length(); i++) {
                char c = s.charAt(i);
                switch (c) {
                    case '"': sb.append("\\\""); break;
                    case '\\': sb.append("\\\\"); break;
                    case '\n': sb.append("\\n"); break;
                    case '\r': sb.append("\\r"); break;
                    case '\t': sb.append("\\t"); break;
                    case '\b': sb.append("\\b"); break;
                    case '\f': sb.append("\\f"); break;
                    default:
                        if (c < 0x20) {
                            sb.append(String.format("\\u%04x", Integer.valueOf(c)));
                        } else {
                            sb.append(c);
                        }
                }
            }
            sb.append('"');
        }
    }
}
