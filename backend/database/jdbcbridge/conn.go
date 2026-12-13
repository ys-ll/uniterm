package jdbcbridge

import (
	"context"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"

	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// conn.go: the database/sql connection object. Every operation is one bridge
// RPC (id-multiplexed over the shared stdio pipe), with query results
// streaming back in chunks through the request's response channel.
type Conn struct {
	cli     *Client
	connID  int64
	catalog string // effective catalog reported by the driver at open
	user    string // effective user reported by the driver at open
	pingSQL string // dialect-rendered liveness query ("" → plain "SELECT 1")
	release func()
	closed  bool
	mu      sync.Mutex
}

// Close sends "close" (best effort) and drops the forward listener reference.
func (c *Conn) Close() error {
	c.mu.Lock()
	already := c.closed
	c.closed = true
	c.mu.Unlock()
	if already {
		return nil
	}
	if !c.cli.isDead() {
		id, ch := c.cli.request(map[string]any{"op": "close", "conn": c.connID})
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = c.cli.wait(ctx, id, ch)
		cancel()
	}
	if c.release != nil {
		c.release()
	}
	return nil
}

// pingQuery resolves the liveness SELECT: the DSN's pingSql (rendered by the
// Dialect from the family preset) wins; DSNs from older builds or without it
// fall back to plain "SELECT 1".
func (c *Conn) pingQuery() string {
	if c.pingSQL != "" {
		return c.pingSQL
	}
	return "SELECT 1"
}

// Ping implements driver.Pinger via a cheap round trip on a dialect-aware
// liveness query.
func (c *Conn) Ping(ctx context.Context) error {
	return c.withConn(ctx, func(connID int64) error {
		id, ch := c.cli.request(map[string]any{"op": "query", "conn": connID, "sql": c.pingQuery()})
		f, err := c.cli.wait(ctx, id, ch)
		if err != nil {
			return err
		}
		if ferr := f.err(); ferr != nil {
			return ferr
		}
		c.cli.release(id)
		return nil
	})
}

// withConn guards closed connections and unwraps the bridge-side conn id.
func (c *Conn) withConn(ctx context.Context, fn func(int64) error) error {
	c.mu.Lock()
	closed := c.closed
	connID := c.connID
	c.mu.Unlock()
	if closed {
		return driver.ErrBadConn
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(connID)
}

// ExecContext implements driver.ExecerContext.
func (c *Conn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	var res driver.Result
	err := c.withConn(ctx, func(connID int64) error {
		id, ch := c.cli.request(map[string]any{
			"op": "exec", "conn": connID, "sql": q, "args": encodeArgs(args),
		})
		f, err := c.cli.wait(ctx, id, ch)
		if err != nil {
			return err
		}
		if ferr := f.err(); ferr != nil {
			return ferr
		}
		res = driver.RowsAffected(f.int64("updateCount"))
		c.cli.release(id)
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return res, nil
}

// QueryContext implements driver.QueryerContext.
func (c *Conn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	var rows driver.Rows
	err := c.withConn(ctx, func(connID int64) error {
		id, ch := c.cli.request(map[string]any{
			"op": "query", "conn": connID, "sql": q, "args": encodeArgs(args),
		})
		f, err := c.cli.wait(ctx, id, ch)
		if err != nil {
			return err
		}
		if ferr := f.err(); ferr != nil {
			return ferr
		}
		if !f.has("cols") {
			// statement returned an update count (DDL via "query" op): empty rows
			c.cli.release(id)
			rows = &Rows{cols: []string{}, done: true}
			return nil
		}
		rows = &Rows{cli: c.cli, id: id, ch: ch, ctx: ctx, cols: decodeCols(f)}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return rows, nil
}

// encodeArgs converts database/sql argument values into protocol values.
func encodeArgs(args []driver.NamedValue) []any {
	out := make([]any, 0, len(args))
	for _, a := range args {
		out = append(out, encodeArg(a.Value))
	}
	return out
}

func encodeArg(v driver.Value) any {
	switch t := v.(type) {
	case nil:
		return nil
	case bool, string, int64, float64:
		return t
	case []byte:
		return map[string]any{"__bin": base64.StdEncoding.EncodeToString(t)}
	case time.Time:
		return t.Format(time.RFC3339Nano)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// decodeCols reads the column list from the query header frame.
func decodeCols(f Frame) []string {
	raw, ok := f["cols"].([]any)
	if !ok {
		return nil
	}
	cols := make([]string, 0, len(raw))
	for _, c := range raw {
		cols = append(cols, fmt.Sprintf("%v", c))
	}
	return cols
}

// Rows streams result rows from the bridge in chunks. The pending request
// stays registered until the terminal frame; Close cancels the statement and
// unregisters so late frames stop flowing.
type Rows struct {
	cli  *Client
	id   int64
	ch   <-chan Frame
	ctx  context.Context
	cols []string
	cur  []any
	pos  int
	done bool
}

func (r *Rows) Columns() []string { return r.cols }

func (r *Rows) Close() error {
	if r.done {
		return nil
	}
	r.done = true
	if r.cli != nil {
		r.cli.release(r.id)
	}
	return nil
}

func (r *Rows) Next(dest []driver.Value) error {
	for r.pos >= len(r.cur) {
		if r.done {
			return io.EOF
		}
		f, ok := r.cli.waitMore(r.ctx, r.ch)
		if !ok {
			r.done = true
			return io.EOF
		}
		if ferr := f.err(); ferr != nil {
			r.done = true
			r.cli.release(r.id)
			return mapErr(ferr)
		}
		if rcli, ok := f["rows"].([]any); ok && len(rcli) > 0 {
			for _, row := range rcli {
				r.cur = append(r.cur, row)
			}
		}
		if more, ok := f["more"].(bool); ok && !more {
			r.done = true
			r.cli.release(r.id)
		}
	}
	row := r.cur[r.pos].([]any)
	r.pos++
	for i := range dest {
		if i < len(row) {
			dest[i] = decodeValue(row[i])
		} else {
			dest[i] = nil
		}
	}
	return nil
}

// decodeValue converts a protocol value into a driver.Value.
func decodeValue(v any) driver.Value {
	switch t := v.(type) {
	case nil:
		return nil
	case bool:
		return t
	case string:
		return t
	case json.Number:
		s := string(t)
		if !strings.ContainsAny(s, ".eE") {
			if n, err := t.Int64(); err == nil {
				return n
			}
		}
		if fl, err := t.Float64(); err == nil {
			return fl
		}
		return string(t)
	case []any:
		if len(t) == 2 {
			// {"__bin": "..."} arrives as an unkeyed pair only in theory; the
			// real shape is a map — see the map branch.
			_ = t
		}
		return fmt.Sprintf("%v", t)
	case map[string]any:
		if b64, ok := t["__bin"].(string); ok {
			if data, err := base64.StdEncoding.DecodeString(b64); err == nil {
				return data
			}
		}
		return fmt.Sprintf("%v", t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

// mapErr converts transport-level failures into database/sql retryable
// ErrBadConn (pool respawns a fresh connection and the bridge with it).
func mapErr(err error) error {
	if errors.Is(err, errProcessDead) {
		return driver.ErrBadConn
	}
	return err
}

// Prepare returns a stateless statement wrapper (each call is one RPC; the
// bridge keeps no server-side statement objects).
func (c *Conn) Prepare(q string) (driver.Stmt, error) {
	return &stmt{c: c, q: q}, nil
}

type stmt struct {
	c *Conn
	q string
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }

func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.c.ExecContext(context.Background(), s.q, namedValues(args))
}

func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.c.QueryContext(context.Background(), s.q, namedValues(args))
}

func namedValues(args []driver.Value) []driver.NamedValue {
	out := make([]driver.NamedValue, 0, len(args))
	for i, a := range args {
		out = append(out, driver.NamedValue{Ordinal: i + 1, Value: a})
	}
	return out
}

// BeginTx implements driver.ConnBeginTx.
func (c *Conn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
	var tx driver.Tx
	err := c.withConn(ctx, func(connID int64) error {
		id, ch := c.cli.request(map[string]any{"op": "tx", "conn": connID, "action": "begin"})
		f, err := c.cli.wait(ctx, id, ch)
		if err != nil {
			return err
		}
		if ferr := f.err(); ferr != nil {
			return ferr
		}
		c.cli.release(id)
		tx = &txHandle{c: c}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return tx, nil
}

type txHandle struct{ c *Conn }

func (t *txHandle) Commit() error   { return t.c.txEnd("commit") }
func (t *txHandle) Rollback() error { return t.c.txEnd("rollback") }

func (c *Conn) txEnd(action string) error {
	return c.withConn(context.Background(), func(connID int64) error {
		id, ch := c.cli.request(map[string]any{"op": "tx", "conn": connID, "action": action})
		f, err := c.cli.wait(context.Background(), id, ch)
		if err != nil {
			return err
		}
		if ferr := f.err(); ferr != nil {
			return ferr
		}
		c.cli.release(id)
		return nil
	})
}

// Begin is the legacy path for drivers without ConnBeginTx; BeginTx above is
// always preferred by database/sql.
func (c *Conn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
