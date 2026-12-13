package jdbcbridge

import (
	"context"
	"database/sql/driver"
	"strings"
	"sync"
	"time"
)

// meta.go: JDBC DatabaseMetaData browsing for JDBC plugins — the
// dialect-agnostic standard. Same-dialect databases name their system
// catalogs differently (Hive has no information_schema, Db2 uses SYSCAT,
// sqlite-family engines may answer catalog SQL with empty result sets),
// so hardcoded catalog SQL cannot be relied on.

// MetaSession is a per-session browsing helper holding one long-lived JDBC
// connection for metadata queries. Every call through the shared bridge is
// id-multiplexed, so one connection serves concurrent callers safely.
// The connection idles closed after idleTTL to free server-side resources.
type MetaSession struct {
	mu        sync.Mutex
	cfg       *Config
	dial      DialFunc
	conn      *Conn
	catalog   string // effective catalog of the browsing connection
	user      string // effective user of the browsing connection
	idleTimer *time.Timer
}

// Catalog returns the browsing connection's effective catalog, opening the
// connection if this is the first metadata call ("" when the driver reports
// none).
func (s *MetaSession) Catalog(ctx context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.ensureConn(ctx); err != nil {
		return s.catalog
	}
	cat := s.conn.catalog
	// some drivers (older clickhouse-jdbc) return no catalog: fall back to
	// the database carried in the JDBC URL path ("jdbc:<db>://host[:port]/db")
	// — url.Parse treats "jdbc:" schemes as opaque, so extract by hand
	if cat == "" && s.cfg != nil && s.cfg.URL != "" {
		if i := strings.Index(s.cfg.URL, "://"); i >= 0 {
			rest := s.cfg.URL[i+3:]
			if j := strings.Index(rest, "/"); j >= 0 {
				cat = strings.Trim(rest[j+1:], "/")
			}
		}
	}
	return cat
}

// User returns the browsing connection's effective user (oracle-family:
// the login user IS the default schema).
func (s *MetaSession) User(ctx context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.ensureConn(ctx); err != nil {
		return s.user
	}
	return s.conn.user
}

const metaIdleTTL = 2 * time.Minute

// NewMetaSession creates a browsing session over the resolved connection.
func NewMetaSession(cfg *Config, dial DialFunc) *MetaSession {
	return &MetaSession{cfg: cfg, dial: dial}
}

func (s *MetaSession) resetIdle() {
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	s.idleTimer = time.AfterFunc(metaIdleTTL, func() {
		s.mu.Lock()
		conn := s.conn
		s.conn = nil
		s.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
	})
}

// conn returns the live browsing connection, opening one if needed.
// Callers must hold s.mu.
func (s *MetaSession) ensureConn(ctx context.Context) (*Conn, error) {
	if s.conn != nil {
		return s.conn, nil
	}
	c := &Connector{cfg: s.cfg, dial: s.dial}
	dc, err := c.Connect(ctx)
	if err != nil {
		return nil, err
	}
	jc, ok := dc.(*Conn)
	if !ok {
		_ = dc.Close()
		return nil, errProcessDead
	}
	s.conn = jc
	if jc.catalog != "" {
		s.catalog = jc.catalog
	}
	if jc.user != "" {
		s.user = jc.user
	}
	return jc, nil
}

func (s *MetaSession) dropConn() {
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
}

// Query runs one metadata query.
// kind: catalogs | schemas | tables | columns | pks | indexes.
func (s *MetaSession) Query(ctx context.Context, kind string, params map[string]any) ([]string, [][]driver.Value, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	jc, err := s.ensureConn(ctx)
	if err != nil {
		return nil, nil, err
	}
	req := map[string]any{"op": "meta", "conn": jc.connID, "kind": kind}
	for k, v := range params {
		if v == nil || v == "" {
			continue
		}
		req[k] = v
	}
	id, ch := jc.cli.request(req)
	f, err := jc.cli.wait(ctx, id, ch)
	if err != nil {
		// the browsing connection may be stale (bridge restarted) — drop it
		// so the next call opens a fresh one
		s.dropConn()
		return nil, nil, err
	}
	if ferr := f.err(); ferr != nil {
		return nil, nil, ferr
	}
	s.resetIdle()
	return decodeMetaFrame(f)
}

func (s *MetaSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	s.dropConn()
}

// MetaBrowse runs one metadata query over a short-lived connection. Kept for
// callers without a session (tests); production browsing should use
// MetaSession to avoid paying connection setup per query.
func MetaBrowse(ctx context.Context, cfg *Config, dial DialFunc, kind string, params map[string]any) ([]string, [][]driver.Value, error) {
	s := NewMetaSession(cfg, dial)
	defer s.Close()
	return s.Query(ctx, kind, params)
}

func decodeMetaFrame(f Frame) ([]string, [][]driver.Value, error) {
	cols := decodeCols(f)
	var rows [][]driver.Value
	if raw, ok := f["rows"].([]any); ok {
		for _, r := range raw {
			cells, ok := r.([]any)
			if !ok {
				continue
			}
			row := make([]driver.Value, len(cells))
			for i, cell := range cells {
				row[i] = decodeValue(cell)
			}
			rows = append(rows, row)
		}
	}
	return cols, rows, nil
}

// MetaBrowseTimeout bounds one metadata query.
func MetaBrowseTimeout(cfg *Config, dial DialFunc, kind string, params map[string]any) ([]string, [][]driver.Value, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return MetaBrowse(ctx, cfg, dial, kind, params)
}
