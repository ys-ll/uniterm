package jdbcbridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/platform"
)

// Frame is one decoded protocol line. Values keep json.Number so integers
// survive the round trip as driver.Value-typed int64.
type Frame map[string]any

func (f Frame) has(key string) bool {
	_, ok := f[key]
	return ok
}

func (f Frame) str(key string) string {
	if v, ok := f[key]; ok {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

func (f Frame) int64(key string) int64 {
	switch v := f[key].(type) {
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
	case float64:
		return int64(v)
	}
	return 0
}

// err turns an error frame into a Go error (nil when the frame is not one).
func (f Frame) err() error {
	msg, ok := f["error"]
	if !ok {
		return nil
	}
	text := fmt.Sprintf("%v", msg)
	if typ := f.str("type"); typ != "" {
		text += " (" + typ + ")"
	}
	if hint, ok := f["hint"]; ok {
		text += ": " + fmt.Sprintf("%v", hint)
	}
	return errors.New(text)
}

// Client is one live bridge JVM process. Requests are multiplexed by id over
// a single stdio pair; responses (including streamed row chunks) are routed
// back through per-id channels by the reader goroutine.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	wmu    sync.Mutex
	wb     *bufio.Writer
	pendMu sync.Mutex
	pend   map[int64]chan Frame
	idSeq  int64
	done   chan struct{}
	deadMu sync.Mutex
	dead   error // process exit reason, set once done is closed
}

var (
	mgrMu     sync.Mutex
	mgrClient *Client
)

// errProcessDead marks failures that database/sql should retry through a
// fresh connection (its ErrBadConn path respawns the bridge).
var errProcessDead = errors.New("jdbc bridge process not running")

// GetClient returns the shared bridge client, starting (or restarting after
// a crash) the JVM process if needed.
func GetClient(ctx context.Context) (*Client, error) {
	mgrMu.Lock()
	defer mgrMu.Unlock()
	if mgrClient != nil {
		select {
		case <-mgrClient.done:
			mgrClient = nil // crashed; fall through to restart
		default:
			return mgrClient, nil
		}
	}
	cli, err := startClient()
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	id, ch := cli.request(map[string]any{"op": "ping"})
	if _, err := cli.wait(pingCtx, id, ch); err != nil {
		cli.kill()
		return nil, fmt.Errorf("jdbc bridge ping: %w", err)
	}
	mgrClient = cli
	return mgrClient, nil
}

func startClient() (*Client, error) {
	if jarPath == "" {
		return nil, errors.New("jdbc bridge not initialized (no data dir)")
	}
	java := DetectJava()
	if !java.Found {
		return nil, errors.New("no Java runtime found: install a JRE 8+ or set JAVA_HOME / UNITERM_JAVA")
	}
	cmd := exec.Command(java.Path,
		"-Dfile.encoding=UTF-8",
		// Fallback classpath scan dir for connections opened without an
		// explicit jars list (never in the app flow, but keep it pointing at
		// the real user-jar location).
		"-Duniterm.drivers.dir="+pluginJarDir,
		"-jar", jarPath,
	)
	// The JVM is a console subsystem child: on Windows it would flash a
	// console window. Funnel through the shared CREATE_NO_WINDOW helper.
	platform.HideConsoleWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start java: %w", err)
	}
	c := &Client{
		cmd:   cmd,
		stdin: stdin,
		wb:    bufio.NewWriterSize(stdin, 1<<16),
		pend:  make(map[int64]chan Frame),
		done:  make(chan struct{}),
	}
	log.Writef("[jdbcbridge] started pid=%d java=%s", cmd.Process.Pid, java.Version)
	go c.readLoop(stdout)
	go func() {
		// Driver stdout/stderr chatter is logged, never lost.
		data, _ := io.ReadAll(stderr)
		if len(strings.TrimSpace(string(data))) > 0 {
			log.Writef("[jdbcbridge stderr] %s", strings.TrimSpace(string(data)))
		}
	}()
	return c, nil
}

// request sends one operation and registers a response channel under its id.
func (c *Client) request(params map[string]any) (int64, <-chan Frame) {
	id := atomic.AddInt64(&c.idSeq, 1)
	params["id"] = id
	ch := make(chan Frame, 16)
	c.pendMu.Lock()
	if c.isDead() {
		c.pendMu.Unlock()
		close(ch)
		return id, ch
	}
	c.pend[id] = ch
	c.pendMu.Unlock()

	line, err := json.Marshal(params)
	if err == nil {
		c.wmu.Lock()
		if _, werr := c.wb.Write(append(line, '\n')); werr == nil {
			err = c.wb.Flush()
		} else {
			err = werr
		}
		c.wmu.Unlock()
	}
	if err != nil {
		// write failed (dead pipe): unregister and close the channel so the
		// waiter sees the process is gone instead of blocking forever.
		c.pendMu.Lock()
		delete(c.pend, id)
		c.pendMu.Unlock()
		close(ch)
		return id, ch
	}
	return id, ch
}

func (c *Client) unregister(id int64) {
	c.pendMu.Lock()
	delete(c.pend, id)
	c.pendMu.Unlock()
}

// release cancels a still-running request (best effort) and unregisters its
// channel so the reader stops routing frames to it.
func (c *Client) release(id int64) {
	c.unregister(id)
	c.cancelRequest(id)
}

func (c *Client) isDead() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// wait reads the first frame of a response sequence. On context cancellation
// it asks the bridge to cancel the running statement and drains the leftover
// frames in the background so the channel never blocks its reader.
func (c *Client) wait(ctx context.Context, id int64, ch <-chan Frame) (Frame, error) {
	select {
	case f, ok := <-ch:
		if !ok {
			c.unregister(id)
			return nil, deadOrContextErr(ctx)
		}
		// Keep the pending entry: streaming sequences deliver more frames
		// through this channel until the terminal frame or release(id).
		return f, nil
	case <-ctx.Done():
		c.release(id)
		return nil, context.Cause(ctx)
	case <-c.done:
		return nil, deadOrContextErr(ctx)
	}
}

func deadOrContextErr(ctx context.Context) error {
	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return errProcessDead
}

// waitMore reads a subsequent frame of an already-started sequence (used by
// the streaming rows iterator). The channel stays registered until the
// terminal frame, so frames keep flowing.
func (c *Client) waitMore(ctx context.Context, ch <-chan Frame) (Frame, bool) {
	select {
	case f, ok := <-ch:
		return f, ok
	case <-ctx.Done():
		return nil, false
	}
}

func (c *Client) cancelRequest(target int64) {
	if c.isDead() {
		return
	}
	c.request(map[string]any{"op": "cancel", "target": target})
}

// readLoop demultiplexes response frames by id.
func (c *Client) readLoop(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<16)
	for {
		line, err := br.ReadString('\n')
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			dec := json.NewDecoder(strings.NewReader(trimmed))
			dec.UseNumber()
			var m map[string]any
			if derr := dec.Decode(&m); derr == nil {
				if idv, ok := m["id"].(json.Number); ok {
					if id, ierr := idv.Int64(); ierr == nil {
						c.pendMu.Lock()
						ch, registered := c.pend[id]
						c.pendMu.Unlock()
						if registered {
							// blocking send with backpressure: a slow consumer
							// blocks the reader until it consumes (or releases);
							// dropping would silently corrupt the row stream.
							select {
							case ch <- Frame(m):
							case <-c.done:
							}
						}
					}
				}
			}
		}
		if err != nil {
			c.finish(err)
			return
		}
	}
}

// finish marks the process dead and fails every pending waiter.
func (c *Client) finish(cause error) {
	c.deadMu.Lock()
	if c.dead == nil {
		c.dead = cause
	}
	c.deadMu.Unlock()
	c.pendMu.Lock()
	pend := c.pend
	c.pend = make(map[int64]chan Frame)
	c.pendMu.Unlock()
	for _, ch := range pend {
		close(ch)
	}
	close(c.done)
	log.Writef("[jdbcbridge] process exited: %v", cause)
}

func (c *Client) kill() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

// Shutdown terminates the shared bridge process (app shutdown hook).
func Shutdown() {
	mgrMu.Lock()
	cli := mgrClient
	mgrClient = nil
	mgrMu.Unlock()
	if cli != nil && !cli.isDead() {
		id, ch := cli.request(map[string]any{"op": "shutdown"})
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = cli.wait(ctx, id, ch)
		cancel()
		cli.kill()
	}
}
