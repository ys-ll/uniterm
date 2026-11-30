//go:build darwin

package packetcap

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// darwinDaemonArgPrefix is the argv marker that selects the resident elevated
// capture daemon mode on macOS. It mirrors the Linux daemon design: keep ONE
// elevated helper alive for the whole app lifetime so the administrator
// password is only prompted oncechl. The helper owns /dev/bpf (the raw capture
// device) and runs the capture loop; the parent (normal-user GUI) sends it
// start/stop commands over stdin and reads newline-delimited JSON events
// (packets / stopped) from stdout. Reusing the daemon across captures means
// Start/Stop never re-elevate.
//
// macOS's `osascript ... with administrator privileges` does NOT cache
// credentials across separate invocations, so without a persistent daemon every
// capture would re-prompt. The daemon is what gives "提权后，软件关闭之前一直
// 拥有权限".
const darwinDaemonArgPrefix = "--packetcap-darwin-daemon"

// darwinDaemonHello is the first line the daemon writes once its stdin/stdout
// connection is live; it doubles as the connect synchronization point.
const darwinDaemonHello = "packetcap:darwin-daemon"

// darwinDaemonCmd is the command the parent sends over the daemon's stdin.
type darwinDaemonCmd struct {
	Cmd    string `json:"cmd"`    // "start" | "stop"
	ID     string `json:"id"`     // capture id (start only)
	Iface  string `json:"iface"`  // interface IP (start only)
	Filter string `json:"filter"` // filter (start only)
}

// darwinDaemonEvent is the event the daemon emits over its stdout.
type darwinDaemonEvent struct {
	Event  string  `json:"event"`            // "packet" | "stopped"
	ID     string  `json:"id"`               // capture id
	Packet *Packet `json:"packet,omitempty"` // present for "packet"
	Reason string  `json:"reason,omitempty"` // "stopped" | "error" | "limit"
	Count  int     `json:"count,omitempty"`  // packets captured (stopped)
}

// ---------------------------------------------------------------------------
// Worker (daemon) side — runs inside the elevated process.
// ---------------------------------------------------------------------------

// serverDarwinDaemon returns true when this process was re-launched as the
// resident elevated capture daemon, and parks in runDarwinDaemon (no GUI). The
// optional "=<socket>" suffix tells the daemon where the parent is listening.
func serverDarwinDaemon(args []string) bool {
	for _, a := range args {
		if a == darwinDaemonArgPrefix || strings.HasPrefix(a, darwinDaemonArgPrefix+"=") {
			sock := ""
			if i := strings.Index(a, "="); i >= 0 {
				sock = a[i+1:]
			}
			if err := runDarwinDaemon(sock); err != nil {
				os.Stderr.WriteString("packetcap daemon: " + err.Error() + "\n")
			}
			return true
		}
	}
	return false
}

type darwinDaemonSession struct {
	mu     sync.Mutex
	id     string
	cancel context.CancelFunc
}

// runDarwinDaemon is the elevated daemon's main loop. It reads commands until
// the connection closes — the parent closing it (process exit) makes EOF, which
// exits the daemon and cleans up the root process. It writes events back on the
// same connection.
//
// The protocol runs over a unix socket when sockPath is set, because AppleScript's
// `do shell script` captures the child's stdout and gives it no usable stdin —
// i.e. a pipe-based protocol would die the moment it was spawned.
func runDarwinDaemon(sockPath string) error {
	var (
		r   io.Reader = os.Stdin
		out io.Writer = os.Stdout
	)
	if sockPath != "" {
		c, err := net.Dial("unix", sockPath)
		if err != nil {
			return fmt.Errorf("connect to parent: %w", err)
		}
		defer c.Close()
		r, out = c, c
	}

	w := bufio.NewWriter(out)
	fmt.Fprintln(w, darwinDaemonHello)
	if err := w.Flush(); err != nil {
		return err
	}

	var daemonMu sync.Mutex
	var cur *darwinDaemonSession

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var cmd darwinDaemonCmd
		if err := json.Unmarshal(sc.Bytes(), &cmd); err != nil {
			continue
		}
		enc := json.NewEncoder(w)
		switch cmd.Cmd {
		case "start":
			daemonMu.Lock()
			if cur != nil { // one capture at a time
				daemonMu.Unlock()
				continue
			}
			ctx, cancel := context.WithCancel(context.Background())
			sess := &darwinDaemonSession{id: cmd.ID, cancel: cancel}
			cur = sess
			daemonMu.Unlock()

			cfg := CaptureConfig{InterfaceIP: cmd.Iface, Filter: cmd.Filter, MaxPackets: 3000}
			go func(s *darwinDaemonSession) {
				count := 0
				reason := "stopped"
				err := platformCapture(ctx, cfg, func(frame []byte) {
					p := ParseFrame(frame, time.Now())
					if p == nil {
						return
					}
					count++
					_ = enc.Encode(darwinDaemonEvent{Event: "packet", ID: s.id, Packet: p})
					_ = w.Flush()
				})
				if err != nil && err != errStopped {
					reason = "error"
					// 把具体失败原因打到 stderr，方便在提权助手侧排查（GUI 无法读取
					// root 进程的 stderr，这里主要供命令行复现时使用）。
					fmt.Fprintf(os.Stderr, "packetcap daemon: capture failed: %v\n", err)
				}
				_ = enc.Encode(darwinDaemonEvent{Event: "stopped", ID: s.id, Reason: reason, Count: count})
				_ = w.Flush()

				daemonMu.Lock()
				if cur == s {
					cur = nil
				}
				daemonMu.Unlock()
			}(sess)
		case "stop":
			daemonMu.Lock()
			if cur != nil {
				cur.cancel()
			}
			daemonMu.Unlock()
		}
	}
	return sc.Err()
}

// ---------------------------------------------------------------------------
// Parent side — the resident daemon singleton and the capture bridge.
// ---------------------------------------------------------------------------

var darwinDaemonSingleton struct {
	mu sync.Mutex
	d  *darwinDaemon
}

// darwinDaemon is the parent-side handle to the resident elevated daemon.
type darwinDaemon struct {
	cmd  *exec.Cmd
	conn net.Conn
	rd   *bufio.Reader

	active atomic.Pointer[darwinActiveCapture]
}

type darwinActiveCapture struct {
	id       string
	onPacket func(*Packet)
	stopCh   chan struct{} // closed when the daemon reports "stopped" for this session
}

// getDarwinDaemon lazily starts (one-time administrator authentication) and
// returns the resident daemon.
func getDarwinDaemon() (*darwinDaemon, error) {
	darwinDaemonSingleton.mu.Lock()
	defer darwinDaemonSingleton.mu.Unlock()
	if darwinDaemonSingleton.d != nil {
		return darwinDaemonSingleton.d, nil
	}
	d, err := startDarwinDaemon()
	if err != nil {
		return nil, err
	}
	darwinDaemonSingleton.d = d
	return d, nil
}

// startDarwinDaemon spawns the daemon elevated (via osascript with
// administrator privileges, one prompt), waits for it to connect back over a
// unix socket, synchronizes its hello, and installs the reader goroutine.
func startDarwinDaemon() (*darwinDaemon, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locate executable: %w", err)
	}

	// `do shell script` captures the child's stdout and gives it no usable
	// stdin, so the JSON protocol cannot use pipes. Instead the parent listens
	// on a unix socket and the elevated daemon dials back to it.
	sockPath := filepath.Join("/tmp", fmt.Sprintf("uniTerm-pktcap-%d.sock", os.Getpid()))
	_ = os.Remove(sockPath)
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("listen for daemon: %w", err)
	}
	defer os.Remove(sockPath)
	defer ln.Close()

	cmd, err := startDarwinElevated(exe, []string{darwinDaemonArgPrefix + "=" + sockPath})
	if err != nil {
		return nil, err
	}
	// Keep osascript's stderr so a failed elevation reports its real reason
	// ("not authorized", "execution error", ...) instead of a bare timeout.
	var osaErr bytes.Buffer
	cmd.Stderr = io.MultiWriter(os.Stderr, &osaErr)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start elevated daemon: %w", err)
	}

	if ul, ok := ln.(*net.UnixListener); ok {
		_ = ul.SetDeadline(time.Now().Add(60 * time.Second))
	}
	conn, err := ln.Accept()
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		log.Printf("pktcap darwin daemon connect failed: exe=%s osascriptStderr=%q", exe, strings.TrimSpace(osaErr.String()))
		if s := strings.TrimSpace(osaErr.String()); s != "" {
			return nil, fmt.Errorf("daemon connect: %w（osascript: %s）", err, s)
		}
		return nil, fmt.Errorf("daemon connect: %w", err)
	}
	_ = ln.Close()

	rd := bufio.NewReaderSize(conn, 64*1024)
	d := &darwinDaemon{cmd: cmd, conn: conn, rd: rd}

	// Sync on the hello; the connection stays open afterwards.
	if err := darwinAwaitHello(rd, darwinDaemonHello, 15*time.Second); err != nil {
		_ = conn.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("daemon handshake: %w", err)
	}
	go d.readerLoop()

	// If the daemon dies, drop the cached handle (so a later Start can retry)
	// and end any pending capture instead of blocking forever.
	go func() {
		_ = cmd.Wait()
		_ = conn.Close()
		darwinDaemonSingleton.mu.Lock()
		if darwinDaemonSingleton.d == d {
			darwinDaemonSingleton.d = nil
		}
		darwinDaemonSingleton.mu.Unlock()
		if a := d.active.Load(); a != nil && d.active.CompareAndSwap(a, nil) {
			close(a.stopCh)
		}
	}()
	return d, nil
}

// readerLoop drains the daemon's event stream and routes events to the active
// capture.
func (d *darwinDaemon) readerLoop() {
	sc := bufio.NewScanner(d.rd)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line == darwinDaemonHello {
			continue
		}
		var ev darwinDaemonEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		a := d.active.Load()
		switch ev.Event {
		case "packet":
			if a != nil && a.id == ev.ID && ev.Packet != nil {
				a.onPacket(ev.Packet)
			}
		case "stopped":
			if a != nil && a.id == ev.ID {
				if d.active.CompareAndSwap(a, nil) {
					close(a.stopCh)
				}
			}
		}
	}
}

// darwinDaemonCapture is the non-root macOS capture path. It reuses the single
// resident daemon (no re-elevation), requests a capture, streams packets to
// onPacket, and returns when the user stops or the capture ends.
func darwinDaemonCapture(ctx context.Context, cfg CaptureConfig, onPacket func(*Packet)) error {
	d, err := getDarwinDaemon()
	if err != nil {
		return err
	}
	if d.active.Load() != nil {
		return errors.New("已有抓包正在进行，请先停止再开始")
	}
	id := fmt.Sprintf("cap-%d", time.Now().UnixNano())
	a := &darwinActiveCapture{id: id, onPacket: onPacket, stopCh: make(chan struct{})}
	d.active.Store(a)

	enc := json.NewEncoder(d.conn)
	if err := enc.Encode(darwinDaemonCmd{Cmd: "start", ID: id, Iface: cfg.InterfaceIP, Filter: cfg.Filter}); err != nil {
		d.active.CompareAndSwap(a, nil)
		return fmt.Errorf("启动抓包失败: %w", err)
	}

	// User Stop -> ask the daemon to stop the current capture.
	stopCh := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(stopCh)
	}()

	select {
	case <-a.stopCh:
		// capture ended on its own (limit / error / daemon acked an earlier Stop)
	case <-stopCh:
		// user stopped: tell the daemon to release the raw device, then wait
		// for the "stopped" ack so the daemon returns to the idle loop.
		_ = enc.Encode(darwinDaemonCmd{Cmd: "stop"})
		<-a.stopCh
	}
	return errStopped
}

// startDarwinElevated launches the daemon as an administrator using osascript's
// "do shell script ... with administrator privileges". This pops the macOS
// authentication dialog once; because the spawned helper stays resident, the
// privilege is held until the app closes (no per-capture prompts).
func startDarwinElevated(exe string, args []string) (*exec.Cmd, error) {
	// Build ONE AppleScript string literal holding the whole shell command:
	// AppleScript has no implicit concatenation of adjacent literals, so the
	// arguments must be shell-quoted inside a single literal rather than passed
	// as separate quoted strings.
	var cmdline strings.Builder
	cmdline.WriteString(posixQuote(exe))
	for _, a := range args {
		cmdline.WriteString(" ")
		cmdline.WriteString(posixQuote(a))
	}
	script := "do shell script " + escapeAppleScript(cmdline.String()) + " with administrator privileges"
	osascript, err := exec.LookPath("osascript")
	if err != nil {
		return nil, errors.New("未找到 osascript：无法以管理员权限启动抓包助手")
	}
	return exec.Command(osascript, "-e", script), nil
}

// posixQuote single-quotes s for /bin/sh (used by AppleScript's do shell
// script), escaping embedded single quotes.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// escapeAppleScript wraps a string in double quotes, escaping embedded quotes
// and backslashes so arbitrary executable paths / args survive AppleScript.
func escapeAppleScript(s string) string {
	r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"")
	return "\"" + r.Replace(s) + "\""
}

// darwinAwaitHello reads the first line from rd expecting want, bounded by a
// timeout. rd is the shared buffered reader so no bytes are lost afterwards.
func darwinAwaitHello(rd *bufio.Reader, want string, timeout time.Duration) error {
	type res struct {
		line string
		err  error
	}
	result := make(chan res, 1)
	go func() {
		line, err := rd.ReadString('\n')
		result <- res{line: line, err: err}
	}()
	select {
	case r := <-result:
		if strings.TrimSpace(r.line) == want {
			return nil
		}
		if r.err != nil {
			return r.err
		}
		return fmt.Errorf("unexpected hello %q", strings.TrimSpace(r.line))
	case <-time.After(timeout):
		return errors.New("timed out waiting for elevated daemon")
	}
}
