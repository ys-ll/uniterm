package jdbcbridge

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Config is the parsed jdbcbridge DSN. URL is the effective JDBC URL after
// placeholder substitution; Host/Port mirror the connection config (they may
// be the SSH-tunnel listener when a tunnel is active).
type Config struct {
	URL         string
	DriverClass string
	User        string
	Password    string
	Props       map[string]string
	Host        string
	Port        int
	Dialect     string
	PingSQL     string // liveness SELECT rendered by the Dialect (empty → "SELECT 1")
	Jar         string
	Catalog     string
}

// ParseConfig parses a "uniterm://open?..." DSN.
func ParseConfig(dsn string) (*Config, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("jdbcbridge: bad DSN: %w", err)
	}
	q := u.Query()
	cfg := &Config{
		URL:         q.Get("url"),
		DriverClass: q.Get("driverClass"),
		User:        q.Get("user"),
		Password:    q.Get("password"),
		Props:       parseKv(q.Get("props")),
		Host:        q.Get("host"),
		Port:        atoiDefault(q.Get("port"), 0),
		Dialect:     q.Get("dialect"),
		PingSQL:     q.Get("pingSql"),
		Jar:         q.Get("jar"),
		Catalog:     q.Get("catalog"),
	}
	if cfg.URL == "" {
		return nil, errors.New("jdbcbridge: DSN missing url parameter")
	}
	return cfg, nil
}

func parseKv(s string) map[string]string {
	m := make(map[string]string)
	for _, pair := range strings.Split(s, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		m[k] = v
	}
	return m
}

func atoiDefault(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// DialFunc is the proxy dial hook (matches database.DialContextFunc shape).
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Connector builds connections to the shared bridge process.
type Connector struct {
	cfg  *Config
	dial DialFunc
}

// NewConnector builds a connector for sql.OpenDB.
func NewConnector(dsn string, dial DialFunc) (*Connector, error) {
	cfg, err := ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	return &Connector{cfg: cfg, dial: dial}, nil
}

// Driver is the database/sql driver registered as "jdbcbridge".
type Driver struct{}

func init() {
	sql.Register("jdbcbridge", Driver{})
}

// OpenConnector implements driver.DriverContext so sql.Open validates the
// DSN at open time.
func (Driver) OpenConnector(dsn string) (driver.Connector, error) {
	return NewConnector(dsn, nil)
}

func (Driver) Open(dsn string) (driver.Conn, error) {
	c, err := NewConnector(dsn, nil)
	if err != nil {
		return nil, err
	}
	return c.Connect(context.Background())
}

func (c *Connector) Driver() driver.Driver { return Driver{} }

// Connect opens a bridge connection: ensures the JVM process is running,
// applies proxy forward routing when a proxy dial hook is present, and
// registers the JDBC connection on the bridge.
func (c *Connector) Connect(ctx context.Context) (driver.Conn, error) {
	cli, err := GetClient(ctx)
	if err != nil {
		return nil, err
	}
	url := c.cfg.URL
	release := func() {}
	if c.dial != nil && c.cfg.Host != "" && c.cfg.Port > 0 {
		var stop func()
		url, stop, err = routeThroughForward(c.cfg, c.dial)
		if err != nil {
			release()
			return nil, err
		}
		release = stop
	}
	// build the "open" request after routing is settled; the jar list (one
	// plugin jar per connection) isolates driver classloaders from each other
	params := map[string]any{
		"op":          "open",
		"url":         url,
		"driverClass": c.cfg.DriverClass,
		"user":        c.cfg.User,
		"password":    c.cfg.Password,
		"props":       c.cfg.Props,
	}
	if c.cfg.Jar != "" {
		params["jars"] = []string{c.cfg.Jar}
	}
	if c.cfg.Catalog != "" {
		params["catalog"] = c.cfg.Catalog
	}
	id, ch := cli.request(params)
	f, err := cli.wait(ctx, id, ch)
	if err != nil {
		release()
		if errors.Is(err, errProcessDead) {
			return nil, driver.ErrBadConn
		}
		return nil, err
	}
	if ferr := f.err(); ferr != nil {
		// Java-side failure (bad URL, missing driver class): report directly.
		release()
		return nil, ferr
	}
	connID := f.int64("conn")
	if connID == 0 {
		release()
		return nil, driver.ErrBadConn
	}
	return &Conn{cli: cli, connID: connID, catalog: f.str("catalog"), user: f.str("user"), pingSQL: c.cfg.PingSQL, release: release}, nil
}

// Config exposes the parsed DSN configuration (used by the generic dialect
// to capture the resolved connection for metadata browsing).
func (c *Connector) Config() *Config { return c.cfg }
