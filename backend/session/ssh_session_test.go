package session

// Regression tests for issue #983 (Xshell-style "duplicate channel"):
// NewSSHChannelSession must open a new session channel on the source
// session's authenticated client — no second TCP connection, no re-auth —
// and must keep the shared client alive after the source disconnects.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"golang.org/x/crypto/ssh"
)

// testHostKeyPEM is re-exported from ssh_dial_test.go in this package.
// startChannelTestServer accepts session channels and runs a trivial echo
// shell: whatever the client types is written back. Returns the listener's
// address plus counters for accepted TCP connections and opened channels.
func startChannelTestServer(t *testing.T) (addr string, tcpConns *int32, channels *int32) {
	t.Helper()
	signer, err := ssh.ParsePrivateKey([]byte(testHostKeyPEM))
	if err != nil {
		t.Fatalf("parse test host key: %v", err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			return &ssh.Permissions{}, nil // accept any password
		},
	}
	config.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	var connCount, chCount int32
	tcpConns, channels = &connCount, &chCount

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			connCount++
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "session" {
						newCh.Reject(ssh.UnknownChannelType, "only session channels")
						continue
					}
					ch, chReqs, err := newCh.Accept()
					if err != nil {
						continue
					}
					chCount++
					go func(ch ssh.Channel, chReqs <-chan *ssh.Request) {
						defer ch.Close()
						for req := range chReqs {
							switch req.Type {
							case "shell", "pty-req":
								if req.WantReply {
									req.Reply(true, nil)
								}
							case "exec":
								if req.WantReply {
									req.Reply(true, nil)
								}
								// One-shot exec (cwd-hook shell detection): report
								// success and close the channel so the client's
								// Output returns immediately (Output waits for
								// the channel to close, not just exit-status)
								// instead of stalling until the client's
								// command timeout.
								_, _ = ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
								ch.CloseWrite()
								ch.Close()
							default:
								if req.WantReply {
									req.Reply(false, nil)
								}
							}
						}
					}(ch, chReqs)
					// Echo loop: send back whatever arrives.
					go func(ch ssh.Channel) {
						buf := make([]byte, 4096)
						for {
							n, err := ch.Read(buf)
							if n > 0 {
								if _, werr := ch.Write(buf[:n]); werr != nil {
									return
								}
							}
							if err != nil {
								return
							}
						}
					}(ch)
				}
			}()
		}
	}()
	return ln.Addr().String(), tcpConns, channels
}

func dialTestSSHClient(t *testing.T, addr string) *ssh.Client {
	t.Helper()
	config := &ssh.ClientConfig{
		User:            "tester",
		Auth:            []ssh.AuthMethod{ssh.Password("pw")},
		Timeout:         5 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		t.Fatalf("dial test server: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// plainConfig returns a minimal connection config for attach. Each attach
// opens ONE session channel on the test server — the shell itself. The
// cwd-hook shell detection no longer runs on the session connection: the
// startup probe rides a separate short-lived TCP connection in Connect
// (issues #1031/#1057) and channel clones inherit the probe result.
func plainConfig() ConnectionConfig {
	return ConnectionConfig{User: "tester", Host: "testhost", AuthType: "password", Password: "pw"}
}

// connectTestSSHSession builds an SSHSession wired to a fresh client on the
// test server, completing Connect's channel attach (the dial step is
// bypassed by assigning the clientRef directly).
func connectTestSSHSession(t *testing.T, addr string) *SSHSession {
	t.Helper()
	client := dialTestSSHClient(t, addr)
	s := NewSSHSession("test-" + t.Name())
	s.mu.Lock()
	s.clientRef = newSSHClientRef(client)
	s.mu.Unlock()
	if err := s.attach(client, plainConfig()); err != nil {
		t.Fatalf("attach: %v", err)
	}
	return s
}

func TestSSHChannelCloneSharesConnection(t *testing.T) {
	addr, tcpConns, channels := startChannelTestServer(t)

	parent := connectTestSSHSession(t, addr)
	if parent.Status() != StatusConnected {
		t.Fatalf("parent status = %s, want connected", parent.Status())
	}

	clone := NewSSHChannelSession("clone-1", parent)
	if !clone.IsChannelClone() {
		t.Fatal("clone reports IsChannelClone() = false")
	}
	if clone.RemoteOS() != parent.RemoteOS() {
		t.Fatalf("clone remoteOS %q != parent %q", clone.RemoteOS(), parent.RemoteOS())
	}
	if err := clone.Connect(plainConfig()); err != nil {
		t.Fatalf("clone connect: %v", err)
	}
	defer clone.Disconnect()

	if clone.Status() != StatusConnected {
		t.Fatalf("clone status = %s, want connected", clone.Status())
	}

	// Core assertion (issue #983): one TCP connection, no re-auth. Each
	// attach opens one session channel (the shell); the shell probe runs on
	// its own connection, so parent and clone never add exec channels here.
	if got := *tcpConns; got != 1 {
		t.Fatalf("server accepted %d TCP connections, want 1 (clone must not re-dial)", got)
	}
	if got := *channels; got != 2 {
		t.Fatalf("server opened %d channels, want 2 (one shell per attach)", got)
	}
}

func TestSSHChannelCloneEcho(t *testing.T) {
	addr, _, _ := startChannelTestServer(t)
	parent := connectTestSSHSession(t, addr)
	defer parent.Disconnect()

	clone := NewSSHChannelSession("clone-2", parent)
	if err := clone.Connect(plainConfig()); err != nil {
		t.Fatalf("clone connect: %v", err)
	}

	var got bytes.Buffer
	clone.SetOnDataCallback(func(data []byte) { got.Write(data) })

	if err := clone.Write([]byte("ping")); err != nil {
		t.Fatalf("clone write: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(got.String(), "ping") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(got.String(), "ping") {
		t.Fatalf("clone did not echo input; got %q", got.String())
	}
	clone.Disconnect()
}

func TestSSHChannelCloneOutlivesParent(t *testing.T) {
	addr, _, _ := startChannelTestServer(t)
	parent := connectTestSSHSession(t, addr)

	clone := NewSSHChannelSession("clone-3", parent)
	if err := clone.Connect(plainConfig()); err != nil {
		t.Fatalf("clone connect: %v", err)
	}

	// Closing the source tab must not tear down the shared client.
	parent.Disconnect()
	if parent.Status() != StatusDisconnected {
		t.Fatalf("parent status = %s, want disconnected", parent.Status())
	}
	if clone.Status() != StatusConnected {
		t.Fatalf("clone status = %s after parent disconnect, want connected", clone.Status())
	}

	var got bytes.Buffer
	clone.SetOnDataCallback(func(data []byte) { got.Write(data) })
	if err := clone.Write([]byte("still-alive")); err != nil {
		t.Fatalf("clone write after parent disconnect: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(got.String(), "still-alive") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(got.String(), "still-alive") {
		t.Fatalf("clone not usable after parent disconnect; got %q", got.String())
	}

	// The last holder's disconnect closes the shared client.
	clone.Disconnect()
	if clone.Status() != StatusDisconnected {
		t.Fatalf("clone status = %s, want disconnected", clone.Status())
	}
}

func TestSSHChannelCloneWithoutSourceClient(t *testing.T) {
	parent := NewSSHSession("orphan-parent")
	clone := NewSSHChannelSession("clone-4", parent)
	err := clone.Connect(plainConfig())
	if err == nil {
		clone.Disconnect()
		t.Fatal("expected error when source session never connected")
	}
	if !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("error %q does not mention the missing source connection", err.Error())
	}
}

// A rejected keyboard-interactive answer must print "Permission denied, please
// try again." before the next prompt (matching the OpenSSH client), so the
// user knows the previous answer failed instead of staring at a silent
// re-prompt while the server's fail delay runs (issue #949).
func TestKeyboardInteractiveChallengeDenialFeedback(t *testing.T) {
	s := NewSSHSession("auth-test")
	var out []byte
	s.SetOnDataCallback(func(d []byte) { out = append(out, d...) })
	s.mu.Lock()
	s.authAnswerCh = make(chan []byte, 4)
	s.mu.Unlock()

	var autoAnswered int32
	cb := s.keyboardInteractiveChallenge(ConnectionConfig{AuthType: "password", Password: "saved"}, &autoAnswered)

	// First challenge: the saved password is auto-submitted silently.
	answers, err := cb("", "", []string{"Password: "}, []bool{false})
	if err != nil {
		t.Fatalf("auto-answer challenge failed: %v", err)
	}
	if len(answers) != 1 || answers[0] != "saved" {
		t.Fatalf("auto-answer = %v, want [saved]", answers)
	}
	if len(out) != 0 {
		t.Fatalf("auto-answer must not print anything, got %q", out)
	}

	// Second challenge: the saved password was rejected — the denial line
	// precedes the new prompt, and the typed answer is collected.
	go func() { s.authAnswerCh <- []byte("typed\r\n") }()
	answers, err = cb("", "", []string{"Password: "}, []bool{false})
	if err != nil {
		t.Fatalf("interactive challenge failed: %v", err)
	}
	if len(answers) != 1 || answers[0] != "typed" {
		t.Fatalf("interactive answer = %v, want [typed]", answers)
	}
	if !strings.Contains(string(out), "Permission denied, please try again.") {
		t.Fatalf("re-challenge must print the denial line, got %q", out)
	}
	if !strings.Contains(string(out), "Password: ") {
		t.Fatalf("re-challenge must print the prompt, got %q", out)
	}

	// Advancing to a different round, even one with multiple prompts,
	// does not indicate the previous answer was rejected.
	out = nil
	s.authAnswerCh <- []byte("a\r\n")
	s.authAnswerCh <- []byte("b\r\n")
	answers, err = cb("", "", []string{"OTP: ", "Password: "}, []bool{false, false})
	if err != nil {
		t.Fatalf("multi-prompt challenge failed: %v", err)
	}
	if len(answers) != 2 || answers[0] != "a" || answers[1] != "b" {
		t.Fatalf("multi-prompt answers = %v, want [a b]", answers)
	}
	if strings.Contains(string(out), "Permission denied") {
		t.Fatalf("multi-prompt challenge must not print a denial, got %q", out)
	}
}

func TestKeyboardInteractiveChallengeMFA(t *testing.T) {
	s := NewSSHSession("mfa-test")
	var out strings.Builder
	s.SetOnDataCallback(func(d []byte) { out.Write(d) })
	s.authAnswerCh = make(chan []byte, 1)
	var autoAnswered int32
	cb := s.keyboardInteractiveChallenge(ConnectionConfig{}, &autoAnswered)

	// RFC 4256 allows instructions in a challenge that has no questions.
	answers, err := cb("Login", "Choose your verification method", nil, nil)
	if err != nil || len(answers) != 0 || out.String() != "\r\nLogin\r\nChoose your verification method" {
		t.Fatalf("informational challenge: answers=%v err=%v output=%q", answers, err, out.String())
	}
	out.Reset()

	s.authAnswerCh <- []byte("1\r")
	answers, err = cb("", "Please Select MFA Option", []string{"\n1. sms\r\n2. email\nOption> "}, []bool{true})
	if err != nil || len(answers) != 1 || answers[0] != "1" {
		t.Fatalf("MFA selection: answers=%v err=%v", answers, err)
	}
	if !strings.Contains(out.String(), "Please Select MFA Option\r\n\r\n1. sms\r\n2. email\r\nOption> ") {
		t.Fatalf("MFA menu must be shown with terminal line endings, got %q", out.String())
	}
	out.Reset()

	s.authAnswerCh <- []byte("123456\r")
	answers, err = cb("", "Please Enter MFA Code.", []string{"[SMS Code]: "}, []bool{false})
	if err != nil || len(answers) != 1 || answers[0] != "123456" {
		t.Fatalf("MFA code: answers=%v err=%v", answers, err)
	}
	if out.String() != "\r\nPlease Enter MFA Code.\r\n[SMS Code]:  \r\n" {
		t.Fatalf("verification round should display the prompt without a denial or echo, got %q", out.String())
	}
}

// probeConnActivity records the channel requests seen on one TCP connection.
type probeConnActivity struct {
	exec   int32
	shell  int32
	killed int32
}

// startProbeTrackingServer accepts SSH connections with password auth. When
// killOnExec is set it simulates a CLI-only appliance: an exec request tears
// down the whole transport (not just the channel). Otherwise exec is served
// one-shot like the channel test server. Every connection gets an activity
// record appended before the handshake.
func startProbeTrackingServer(t *testing.T, killOnExec bool) (addr string, conns chan *probeConnActivity) {
	t.Helper()
	signer, err := ssh.ParsePrivateKey([]byte(testHostKeyPEM))
	if err != nil {
		t.Fatalf("parse test host key: %v", err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			return &ssh.Permissions{}, nil
		},
	}
	config.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	conns = make(chan *probeConnActivity, 16)

	go func() {
		for {
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			act := &probeConnActivity{}
			conns <- act
			go func(raw net.Conn, act *probeConnActivity) {
				_, chans, reqs, err := ssh.NewServerConn(raw, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "session" {
						newCh.Reject(ssh.UnknownChannelType, "only session channels")
						continue
					}
					ch, chReqs, err := newCh.Accept()
					if err != nil {
						continue
					}
					go func(ch ssh.Channel, chReqs <-chan *ssh.Request) {
						defer ch.Close()
						for req := range chReqs {
							switch req.Type {
							case "shell", "pty-req":
								atomic.AddInt32(&act.shell, 1)
								if req.WantReply {
									req.Reply(true, nil)
								}
							case "exec":
								atomic.AddInt32(&act.exec, 1)
								if killOnExec {
									// Appliance behavior: the exec request kills
									// the whole transport, not just the channel.
									atomic.AddInt32(&act.killed, 1)
									raw.Close()
									return
								}
								if req.WantReply {
									req.Reply(true, nil)
								}
								_, _ = ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
								ch.CloseWrite()
								ch.Close()
							default:
								if req.WantReply {
									req.Reply(false, nil)
								}
							}
						}
					}(ch, chReqs)
				}
			}(raw, act)
		}
	}()
	return ln.Addr().String(), conns
}

func terminalTestConfig(addr string) ConnectionConfig {
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	return ConnectionConfig{
		User:     "admin",
		Host:     host,
		Port:     port,
		AuthType: "password",
		Password: "pw",
		Name:     "probe-test",
	}
}

// collectProbeConns drains the connection channel non-blockingly into a slice.
func collectProbeConns(conns chan *probeConnActivity) []*probeConnActivity {
	var out []*probeConnActivity
	for {
		select {
		case act := <-conns:
			out = append(out, act)
		default:
			return out
		}
	}
}

// waitForProbeConns polls until the server has recorded at least n
// connections or the deadline passes, accumulating whatever has arrived.
func waitForProbeConns(t *testing.T, conns chan *probeConnActivity, n int) []*probeConnActivity {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var got []*probeConnActivity
	for time.Now().Before(deadline) {
		got = append(got, collectProbeConns(conns)...)
		if len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server accepted %d connections, want >= %d", len(got), n)
	return nil
}

func probeTestConfig(addr string) ConnectionConfig {
	cfg := terminalTestConfig(addr)
	enabled := true
	cfg.SSHDiscoveryEnabled = &enabled
	return cfg
}

func TestSSHTerminalModesBackspace(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want uint32
		set  bool
	}{
		{"", 0x7f, true},
		{"del", 0x7f, true},
		{"bs", 0x08, true},
		{"vt220", 0, false},
		{"unknown", 0, false},
	} {
		got, set := sshTerminalModes(tc.mode)[ssh.VERASE]
		if got != tc.want || set != tc.set {
			t.Errorf("backspace %q: VERASE = (%#x, %t), want (%#x, %t)", tc.mode, got, set, tc.want, tc.set)
		}
	}
}

func TestSSHConnectPreservesCLIOnlySession(t *testing.T) {
	addr, conns := startProbeTrackingServer(t, true)
	s := NewSSHSession(t.Name())
	if err := s.Connect(probeTestConfig(addr)); err != nil {
		t.Fatal(err)
	}
	defer s.Disconnect()
	act := <-conns
	// Connect returns before async OS detection. An immediate status check
	// misses the disconnect caused by the first exec on a CLI-only server.
	select {
	case <-s.quit:
		t.Fatalf("transport closed after login: execs=%d killed=%d", atomic.LoadInt32(&act.exec), atomic.LoadInt32(&act.killed))
	case <-time.After(500 * time.Millisecond):
	}
	if err := s.Write([]byte("\r")); err != nil {
		t.Fatalf("terminal unusable after login: %v", err)
	}
}

func TestSSHConnectNeverExecutesCwdProbe(t *testing.T) {
	for _, killOnExec := range []bool{false, true} {
		t.Run(strconv.FormatBool(killOnExec), func(t *testing.T) {
			addr, conns := startProbeTrackingServer(t, killOnExec)
			s := NewSSHSession("no-cwd-exec-" + t.Name())
			if err := s.Connect(probeTestConfig(addr)); err != nil {
				t.Fatal(err)
			}
			defer s.Disconnect()
			if s.Status() != StatusConnected {
				t.Fatalf("status = %s", s.Status())
			}
			acts := waitForProbeConns(t, conns, 1)
			if len(acts) != 1 {
				t.Fatalf("got %d transports, want one", len(acts))
			}
			if atomic.LoadInt32(&acts[0].shell) != 2 || atomic.LoadInt32(&acts[0].exec) != 0 {
				t.Fatal("expected pty-req + shell without exec")
			}
		})
	}
}

// Require an interactive password and OTP. A companion cannot authenticate
// again from the source config, which deliberately contains no credentials.
func fileTestSSHSource(t *testing.T, rejectSFTP bool) (*SSHSession, *atomic.Int32) {
	t.Helper()
	var authentications atomic.Int32
	config := &ssh.ServerConfig{KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
		authentications.Add(1)
		answers, err := challenge("", "", []string{"Password:", "OTP:"}, []bool{false, false})
		if err != nil {
			return nil, err
		}
		if len(answers) != 2 || answers[0] != "password" || answers[1] != "123456" {
			return nil, fmt.Errorf("invalid answers")
		}
		return nil, nil
	}}
	signer, err := ssh.ParsePrivateKey([]byte(testHostKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, channels, requests, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for incoming := range channels {
					channel, requests, err := incoming.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer channel.Close()
						for request := range requests {
							switch request.Type {
							case "subsystem":
								if rejectSFTP {
									request.Reply(false, nil)
									continue
								}
								request.Reply(true, nil)
								server, err := sftp.NewServer(channel)
								if err != nil {
									return
								}
								defer server.Close()
								_ = server.Serve()
								return
							case "exec":
								request.Reply(true, nil)
								_, _ = io.WriteString(channel, "/\n")
								_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
								return
							default:
								request.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	client, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{
		User: "tester", Timeout: 5 * time.Second, HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Auth: []ssh.AuthMethod{ssh.KeyboardInteractive(func(string, string, []string, []bool) ([]string, error) {
			return []string{"password", "123456"}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	source := NewSSHSession("interactive-source")
	source.clientRef = newSSHClientRef(client)
	source.setStatus(StatusConnected)
	t.Cleanup(func() { source.Disconnect() })
	return source, &authentications
}

func TestSFTPConnectSSHInteractiveTransfer(t *testing.T) {
	source, authentications := fileTestSSHSource(t, false)
	files := NewSFTPSession("files")
	if err := files.ConnectSSH(source); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { files.Disconnect() })
	remote := filepath.Join(t.TempDir(), "transfer.txt")
	if err := files.PutContent(remote, []byte("uploaded over authenticated SSH")); err != nil {
		t.Fatal(err)
	}
	content, err := files.GetContent(remote)
	if err != nil || string(content) != "uploaded over authenticated SSH" {
		t.Fatalf("download = %q, %v", content, err)
	}
	if authentications.Load() != 1 {
		t.Fatalf("authenticated %d times", authentications.Load())
	}
	files.Disconnect()
	files.Disconnect()
	if refs := source.clientRef.refs.Load(); refs != 1 {
		t.Fatalf("remaining refs = %d, want 1", refs)
	}
	assertFileTestSSHAlive(t, source)
	source.Disconnect()
	if refs := source.clientRef.refs.Load(); refs != 0 {
		t.Fatalf("remaining refs after final disconnect = %d, want 0", refs)
	}
	if channel, err := source.clientRef.client.NewSession(); err == nil {
		channel.Close()
		t.Fatal("transport survived final disconnect")
	}
}

func TestSFTPConnectSSHFailurePreservesTerminal(t *testing.T) {
	source, _ := fileTestSSHSource(t, true)
	files := NewSFTPSession("unsupported-sftp")
	if err := files.ConnectSSH(source); err == nil {
		t.Fatal("expected subsystem failure")
	}
	files.Disconnect()
	if refs := source.clientRef.refs.Load(); refs != 1 {
		t.Fatalf("remaining refs = %d, want 1", refs)
	}
	assertFileTestSSHAlive(t, source)
}

func TestSCPConnectSSHInteractive(t *testing.T) {
	source, authentications := fileTestSSHSource(t, false)
	files := NewSCPSession("scp-files")
	if err := files.ConnectSSH(source); err != nil {
		t.Fatal(err)
	}
	if _, err := files.runCommand("pwd", time.Second); err != nil {
		t.Fatal(err)
	}
	if authentications.Load() != 1 {
		t.Fatalf("authenticated %d times", authentications.Load())
	}
	files.Disconnect()
	files.Disconnect()
	if refs := source.clientRef.refs.Load(); refs != 1 {
		t.Fatalf("remaining refs = %d, want 1", refs)
	}
	assertFileTestSSHAlive(t, source)
}

func TestFileConnectSSHRequiresConnectedSource(t *testing.T) {
	source := NewSSHSession("disconnected")
	if err := NewSFTPSession("sftp").ConnectSSH(source); err == nil {
		t.Fatal("SFTP accepted disconnected source")
	}
	if err := NewSCPSession("scp").ConnectSSH(source); err == nil {
		t.Fatal("SCP accepted disconnected source")
	}
}

func assertFileTestSSHAlive(t *testing.T, source *SSHSession) {
	t.Helper()
	channel, err := source.clientRef.client.NewSession()
	if err != nil {
		t.Fatalf("terminal transport closed: %v", err)
	}
	defer channel.Close()
	if _, err := channel.Output("pwd"); err != nil {
		t.Fatalf("terminal exec: %v", err)
	}
}

func TestZmodemModeTimesOut(t *testing.T) {
	oldTimeout := zmodemModeTimeout
	zmodemModeTimeout = 10 * time.Millisecond
	t.Cleanup(func() { zmodemModeTimeout = oldTimeout })

	s := &baseSession{}
	s.SetZmodemMode(true)
	if !s.IsZmodemMode() {
		t.Fatal("zmodem mode was not enabled")
	}
	time.Sleep(30 * time.Millisecond)
	if s.IsZmodemMode() {
		t.Fatal("zmodem mode did not time out")
	}
}

func TestZmodemBinaryActivityExtendsTimeout(t *testing.T) {
	oldTimeout := zmodemModeTimeout
	zmodemModeTimeout = 30 * time.Millisecond
	t.Cleanup(func() { zmodemModeTimeout = oldTimeout })

	s := &baseSession{}
	s.SetZmodemMode(true)
	time.Sleep(20 * time.Millisecond)
	s.emitBinary([]byte{1})
	time.Sleep(20 * time.Millisecond)
	if !s.IsZmodemMode() {
		t.Fatal("binary activity did not extend zmodem timeout")
	}
	time.Sleep(20 * time.Millisecond)
	if s.IsZmodemMode() {
		t.Fatal("zmodem mode remained enabled after activity stopped")
	}
}

func TestEndingZmodemModeStopsTimeout(t *testing.T) {
	oldTimeout := zmodemModeTimeout
	zmodemModeTimeout = 10 * time.Millisecond
	t.Cleanup(func() { zmodemModeTimeout = oldTimeout })

	s := &baseSession{}
	s.SetZmodemMode(true)
	s.SetZmodemMode(false)
	time.Sleep(20 * time.Millisecond)
	if s.IsZmodemMode() {
		t.Fatal("zmodem mode was re-enabled by a stale timer")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.zmodemTimer != nil {
		t.Fatal("zmodem timer was not cleared")
	}
}

func TestOldZmodemTimerCannotDisableNewGeneration(t *testing.T) {
	oldTimeout := zmodemModeTimeout
	zmodemModeTimeout = 20 * time.Millisecond
	t.Cleanup(func() { zmodemModeTimeout = oldTimeout })

	s := &baseSession{}
	s.SetZmodemMode(true)
	time.Sleep(15 * time.Millisecond)
	s.SetZmodemMode(false)
	s.SetZmodemMode(true)
	time.Sleep(10 * time.Millisecond)
	if !s.IsZmodemMode() {
		t.Fatal("stale timer disabled a newer zmodem generation")
	}
	s.SetZmodemMode(false)
}

func TestEndZmodemRestoresAndLogsTrailingOutput(t *testing.T) {
	var logged []byte
	var emitted []byte
	s := &baseSession{outputLogWriter: func(data []byte) {
		logged = append(logged, data...)
	}, onDataCallback: func(data []byte) { emitted = append(emitted, data...) }}
	s.SetZmodemMode(true)

	trailing := []byte("root@host:~# ")
	s.EndZmodem(trailing)

	if s.IsZmodemMode() {
		t.Fatal("EndZmodem did not leave binary mode")
	}
	if !bytes.Equal(logged, trailing) {
		t.Fatalf("logged output = %q, want %q", logged, trailing)
	}
	if !bytes.Equal(emitted, trailing) {
		t.Fatalf("emitted output = %q, want %q", emitted, trailing)
	}
}

func TestSSHEndZmodemDecodesTrailingOutput(t *testing.T) {
	s := NewSSHSession("test")
	s.SetEncoding("gbk")
	s.SetZmodemMode(true)

	// GBK for "你好# ". This verifies trailing prompt bytes return through
	// the same configured decoder rather than being written raw to xterm.
	var got []byte
	s.SetOnDataCallback(func(data []byte) { got = append(got, data...) })
	s.EndZmodem([]byte{0xc4, 0xe3, 0xba, 0xc3, '#', ' '})
	if string(got) != "你好# " {
		t.Fatalf("emitted output = %q, want %q", got, "你好# ")
	}
	if s.IsZmodemMode() {
		t.Fatal("EndZmodem did not leave binary mode")
	}
}

// Integration test against a MikroTik RouterOS CHR VM (issue #1696).
//
// rosssh tears the whole transport down on any SSH_MSG_GLOBAL_REQUEST, so the
// application-level keepalive must honor the per-connection switch:
//   - enabled  → the first keepalive kill the session (documents the server
//     behavior the switch exists for),
//   - disabled → the session stays up on TCP keepalive alone.
//
// Gated on UNITERM_CHR_ADDR (e.g. "127.0.0.1:2222", admin/uniterm123) so CI
// without the QEMU VM skips it.
func chrConfig(t *testing.T, kaEnabled bool, kaInterval int) ConnectionConfig {
	t.Helper()
	addr := os.Getenv("UNITERM_CHR_ADDR")
	if addr == "" {
		t.Skip("UNITERM_CHR_ADDR not set; MikroTik CHR VM not available")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("bad UNITERM_CHR_ADDR %q: %v", addr, err)
	}
	port, _ := strconv.Atoi(portStr)
	cfg := ConnectionConfig{
		Host:                 host,
		Port:                 port,
		User:                 "admin",
		AuthType:             "password",
		Password:             os.Getenv("UNITERM_CHR_PASSWORD"),
		TermType:             "xterm-256color",
		SSHKeepAliveEnabled:  &kaEnabled,
		SSHKeepAliveInterval: kaInterval,
	}
	if cfg.Password == "" {
		cfg.Password = "uniterm123"
	}
	return cfg
}

func TestCHRKeepAliveDisabledStaysConnected(t *testing.T) {
	s := NewSSHSession("chr-ka-off-" + t.Name())
	if err := s.Connect(chrConfig(t, false, 0)); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer s.Disconnect()
	// Long enough for two default-interval keepalives to have fired if the
	// switch were ignored; rosssh would have killed the session both times.
	time.Sleep(5 * time.Second)
	if s.Status() != StatusConnected {
		t.Fatalf("session dropped with keepalive disabled: status=%v", s.Status())
	}
}

func TestCHRKeepAliveEnabledKillsSession(t *testing.T) {
	s := NewSSHSession("chr-ka-on-" + t.Name())
	if err := s.Connect(chrConfig(t, true, 10)); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer s.Disconnect()
	// The 10s keepalive fires; rosssh drops the transport on the global
	// request and the session must surface the disconnect.
	deadline := time.Now().Add(30 * time.Second)
	for s.Status() == StatusConnected && time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
	}
	if s.Status() == StatusConnected {
		t.Fatalf("session still connected after the keepalive fired; rosssh kill not observed")
	}
}
func TestSSHSoftwareVersion(t *testing.T) {
	cases := map[string]string{
		"SSH-2.0-OpenSSH_9.5":             "OpenSSH_9.5",
		"SSH-1.99-OpenSSH_7.4":            "OpenSSH_7.4",
		"SSH-2.0-OpenSSH_for_Windows_9.5": "OpenSSH_for_Windows_9.5",
		"  SSH-2.0-Dropbear_2020  ":       "Dropbear_2020",
		"":                                "",
	}
	for in, want := range cases {
		if got := sshSoftwareVersion([]byte(in)); got != want {
			t.Errorf("sshSoftwareVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifySSHVendor(t *testing.T) {
	cases := map[string]string{
		"Cisco_IOS_15.4":        "cisco",
		"CiscoIOS_15.2":         "cisco",
		"CISCO_WLC_8.5":         "cisco",
		"NetScreen-6.3":         "juniper",
		"-":                     "huawei",
		"HUAWEI_VRP_8":          "huawei",
		"VRP-8.150":             "huawei",
		"H3C_Comware_7":         "h3c",
		"Comware-7.10":          "h3c",
		"3Com OS":               "h3c",
		"mpSSH_2.0":             "hpe",
		"ROSSSSH_6.42":          "mikrotik",
		"FortiSSH_7.0":          "fortinet",
		"PaloAltoNetworks_9.1":  "paloalto",
		"Zyxel SSH 2":           "zyxel",
		"RGOS_SSH_10.4":         "ruijie",
		"OpenSSH_9.5":           "",
		"OpenSSH_for_Windows_9": "",
		"Dropbear_2020.81":      "",
		"":                      "",
	}
	for in, want := range cases {
		if got := classifySSHVendor(in); got != want {
			t.Errorf("classifySSHVendor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeDistroID(t *testing.T) {
	cases := map[string]string{
		// os-release IDs
		"ubuntu":           "ubuntu",
		"debian":           "debian",
		"centos":           "centos",
		"rocky":            "rocky",
		"almalinux":        "almalinux",
		"fedora":           "fedora",
		"arch":             "arch",
		"manjaro":          "manjaro",
		"alpine":           "alpine",
		"amzn":             "amazon",
		"opensuse-leap":    "opensuse",
		"sles":             "opensuse",
		"rhel":             "redhat",
		"ol":               "oracle",
		"kali":             "kali",
		"openeuler":        "openeuler",
		"euleros":          "euleros",
		"hce":              "hce",
		"alinux":           "alinux",
		"aliyun":           "alinux",
		"deepin":           "deepin",
		"uos":              "uos",
		"uniontech":        "uos",
		"openkylin":        "kylin",
		"kylin":            "kylin",
		"neokylin":         "neokylin",
		"neokylin-desktop": "neokylin",
		"kylinsec":         "kylinsec",
		"anolis":           "anolis",
		"nfsdesktop":       "nfsdesktop",
		"nfschina":         "nfsdesktop",
		"opencloudos":      "opencloudos",
		"tencentos":        "tencentos",
		"tlinux":           "tencentos",
		"ctyunos":          "ctyunos",
		"clear-linux-os":   "clearlinux",
		"clearlinux":       "clearlinux",
		"redflag":          "redflag",
		"asianux":          "redflag",
		"newstart":         "newstart",
		"cgsl":             "newstart",
		"linx":             "linxos",
		"linxos":           "linxos",
		"keyarchos":        "keyarchos",
		"kos":              "keyarchos",
		"loongnix":         "loongnix",
		"linuxmint":        "linuxmint",
		"pop":              "popos",
		"pop!_os":          "popos",
		"elementary":       "elementary",
		"gentoo":           "gentoo",
		"nixos":            "nixos",
		"void":             "voidlinux",
		"voidlinux":        "voidlinux",
		"slackware":        "slackware",
		"photon":           "photon",
		"linux":            "linux",
		"deepin-23":        "deepin",
		// prefixed probe lines (legacy "ID=<id>" format normalizes too)
		"ID=ubuntu": "ubuntu",
		"ID=ol":     "oracle",
		"ID=pop":    "popos",
		"ID=linx":   "linxos",
		// uname outputs
		"Darwin":    "macos",
		"FreeBSD":   "freebsd",
		"OpenBSD":   "openbsd",
		"NetBSD":    "netbsd",
		"DragonFly": "dragonflybsd",
		"SunOS":     "solaris",
		"Linux":     "linux",
		// vendor passthrough
		"cisco":  "cisco",
		"huawei": "huawei",
		"ruijie": "ruijie",
		// unknown
		"":      "",
		"junos": "",
	}
	for in, want := range cases {
		if got := normalizeDistroID(in); got != want {
			t.Errorf("normalizeDistroID(%q) = %q, want %q", in, got, want)
		}
	}
}

// The test server exposes Linux-shaped proc files over real SSH/SFTP even
// when these tests run on Windows. No shell executes commands on the host.
type testCwdFS struct {
	mu        sync.Mutex
	files     map[string]string
	links     map[string]string
	children  []int
	fallback  bool
	afterLink func()
}

func procStat(pid, parent, sid int, tty int64, start uint64) string {
	f := make([]string, 20)
	for i := range f {
		f[i] = "0"
	}
	f[0], f[1], f[3], f[4], f[19] = "S", strconv.Itoa(parent), strconv.Itoa(sid), strconv.FormatInt(tty, 10), strconv.FormatUint(start, 10)
	return fmt.Sprintf("%d (a shell (name)) %s\n", pid, strings.Join(f, " "))
}

func newTestCwdFS() *testCwdFS {
	return &testCwdFS{
		files: map[string]string{"/proc/self/stat": procStat(900, 42, 900, 0, 100)},
		links: make(map[string]string),
	}
}

func (f *testCwdFS) addTerminal(pid int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.children = append(f.children, pid)
	f.files[fmt.Sprintf("/proc/%d/stat", pid)] = procStat(pid, 42, pid, int64(pid), uint64(pid+1000))
	f.links[fmt.Sprintf("/proc/%d/cwd", pid)] = fmt.Sprintf("/home/terminal-%d", pid)
	exe := fmt.Sprintf("/proc/%d/exe", pid)
	if _, exists := f.links[exe]; !exists {
		f.links[exe] = "/usr/bin/bash"
	}
}

func (f *testCwdFS) setLink(name, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links[name] = value
}

func (f *testCwdFS) ReadFile(name string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "/proc/42/task/42/children" && !f.fallback {
		pids := []string{"900"}
		for _, pid := range f.children {
			pids = append(pids, strconv.Itoa(pid))
		}
		return []byte(strings.Join(pids, " ")), nil
	}
	if data, ok := f.files[name]; ok {
		return []byte(data), nil
	}
	return nil, os.ErrNotExist
}

type cwdTestInfo string

func (f cwdTestInfo) Name() string       { return string(f) }
func (f cwdTestInfo) Size() int64        { return 0 } // proc files have zero size
func (f cwdTestInfo) Mode() os.FileMode  { return 0444 }
func (f cwdTestInfo) ModTime() time.Time { return time.Time{} }
func (f cwdTestInfo) IsDir() bool        { return false }
func (f cwdTestInfo) Sys() any           { return nil }

func (f *testCwdFS) ReadDir(name string) ([]os.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name != "/proc" {
		return nil, os.ErrNotExist
	}
	entries := []os.FileInfo{cwdTestInfo("self"), cwdTestInfo("900")}
	for _, pid := range f.children {
		entries = append(entries, cwdTestInfo(strconv.Itoa(pid)))
	}
	return entries, nil
}

func (f *testCwdFS) ReadLink(name string) (string, error) {
	f.mu.Lock()
	v, ok := f.links[name]
	after := f.afterLink
	f.mu.Unlock()
	if after != nil {
		after()
	}
	if !ok {
		return "", os.ErrNotExist
	}
	return v, nil
}

func TestCwdProcessIdentityAndDiscovery(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(strconv.FormatBool(fallback), func(t *testing.T) {
			fs := newTestCwdFS()
			fs.fallback = fallback
			fs.addTerminal(101)
			assigned := make(map[cwdProcessID]bool)
			p, err := findCwdTerminal(fs, assigned)
			if err != nil || p.pid != 101 || p.start != 1101 {
				t.Fatalf("identity = %+v, %v", p, err)
			}
			assigned[p.cwdProcessID] = true
			fs.addTerminal(102)
			clone, err := findCwdTerminal(fs, assigned)
			if err != nil || clone.pid != 102 {
				t.Fatalf("clone = %+v, %v", clone, err)
			}
			// Two new PTYs must never be guessed by PID order.
			fs.addTerminal(103)
			if _, err := findCwdTerminal(fs, assigned); err == nil {
				t.Fatal("accepted ambiguous PTYs")
			}
		})
	}
	for _, data := range []string{"", "12 (broken)", "-1 (x) S 1 2", "12 x S"} {
		if _, err := parseCwdProcess([]byte(data)); err == nil {
			t.Fatalf("accepted malformed stat %q", data)
		}
	}
}

func TestCwdRejectsPIDReuseDuringReadlink(t *testing.T) {
	fs := newTestCwdFS()
	fs.addTerminal(101)
	p, err := findCwdTerminal(fs, nil)
	if err != nil {
		t.Fatal(err)
	}
	fs.setLink("/proc/101/cwd", "/tmp/space dir/中文")
	if cwd, err := readTerminalCwd(fs, p); err != nil || cwd != "/tmp/space dir/中文" {
		t.Fatalf("cwd=%q err=%v", cwd, err)
	}
	fs.afterLink = func() {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		fs.files["/proc/101/stat"] = procStat(101, 42, 101, 101, 99999)
	}
	if _, err := readTerminalCwd(fs, p); err == nil {
		t.Fatal("accepted reused PID")
	}
}

func (f *testCwdFS) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	data, err := f.ReadFile(r.Filepath)
	return strings.NewReader(string(data)), err
}

type cwdTestList []os.FileInfo

func (l cwdTestList) ListAt(dst []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(dst, l[offset:])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
func (f *testCwdFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "List" {
		entries, err := f.ReadDir(r.Filepath)
		return cwdTestList(entries), err
	}
	return cwdTestList{cwdTestInfo(r.Filepath)}, nil
}
func (f *testCwdFS) Readlink(name string) (string, error) { return f.ReadLink(name) }

type cwdServerCounters struct {
	connections atomic.Int32
	shells      atomic.Int32
	subsystems  atomic.Int32
	execs       atomic.Int32
	input       atomic.Int32
}

func startCwdSSHServer(t *testing.T, fs *testCwdFS, subsystemMode string, execHandlers ...func(string) ([]byte, error)) (string, *cwdServerCounters) {
	t.Helper()
	signer, err := ssh.ParsePrivateKey([]byte(testHostKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{ServerVersion: "SSH-2.0-OpenSSH_9.9", PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil }}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	counters := &cwdServerCounters{}
	go func() {
		for {
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			counters.connections.Add(1)
			go func() {
				defer raw.Close()
				_, channels, requests, err := ssh.NewServerConn(raw, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for incoming := range channels {
					if incoming.ChannelType() != "session" {
						incoming.Reject(ssh.UnknownChannelType, "session only")
						continue
					}
					ch, reqs, err := incoming.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer ch.Close()
						for req := range reqs {
							switch req.Type {
							case "pty-req", "window-change":
								req.Reply(true, nil)
							case "shell":
								pid := 100 + int(counters.shells.Add(1))
								fs.addTerminal(pid)
								req.Reply(true, nil)
								_, _ = ch.Write([]byte("Native MOTD\r\n$ "))
								go func() {
									buf := make([]byte, 1024)
									// The mock shell only echoes input back, but it
									// simulates the one universal shell builtin the
									// echo fallback relies on: a line "echo __UT_x__"
									// prints the marker, which acknowledges completion.
									// Like a real shell, the marker is emitted after
									// the input echo, never before it.
									var line []byte
									var marker string
									for {
										n, err := ch.Read(buf)
										if n > 0 {
											counters.input.Add(int32(n))
											_, _ = ch.Write(buf[:n])
											for _, b := range buf[:n] {
												if b == '\n' || b == '\r' {
													if marker == "" {
														if tok, ok := echoMarkerToken(line); ok {
															marker = "\r\n__UT_" + tok + "__\r\n"
														}
													}
													line = line[:0]
												} else {
													line = append(line, b)
												}
											}
											if marker != "" {
												_, _ = ch.Write([]byte(marker))
												marker = ""
											}
										}
										if err != nil {
											return
										}
									}
								}()
							case "subsystem":
								attempt := counters.subsystems.Add(1)
								if subsystemMode == "close-without-reply" {
									return
								}
								if subsystemMode == "deny-then-drop" {
									req.Reply(false, nil)
									if attempt > 1 {
										raw.Close()
									}
									return
								}
								if subsystemMode == "hang" {
									continue
								}
								if subsystemMode == "deny" {
									req.Reply(false, nil)
									return
								}
								req.Reply(true, nil)
								server := sftp.NewRequestServer(ch, sftp.Handlers{FileGet: fs, FileList: fs})
								go func() { defer server.Close(); _ = server.Serve() }()
							case "exec":
								counters.execs.Add(1)
								if len(execHandlers) == 0 {
									req.Reply(false, nil)
									continue
								}
								var request struct{ Command string }
								if err := ssh.Unmarshal(req.Payload, &request); err != nil {
									req.Reply(false, nil)
									continue
								}
								req.Reply(true, nil)
								data, err := execHandlers[0](request.Command)
								_, _ = ch.Write(data)
								var status uint32
								if err != nil {
									status = 1
								}
								_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
								return
							default:
								req.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	return ln.Addr().String(), counters
}

// echoMarkerToken extracts the nonce from a typed "echo __UT_x__" line — the
// one builtin the mock shell "executes" to simulate any shell that can echo.
func echoMarkerToken(line []byte) (string, bool) {
	s := strings.TrimSpace(string(line))
	rest, ok := strings.CutPrefix(s, "echo __UT_")
	if !ok || !strings.HasSuffix(rest, "__") {
		return "", false
	}
	return rest[:len(rest)-2], true
}

func awaitCwd(t *testing.T, s *SSHSession, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if GetSessionCwd(s.id) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("cwd=%q, want %q", GetSessionCwd(s.id), want)
}

// waitForDistroProbe synchronizes with the async os-release probe
// (ssh_distro.go) that runs one exec after Connect. The exec counter must be
// stable before the cwd-discovery exec assertions below, so the distro
// probe's single exec is not misattributed to cwd tracking.
func waitForDistroProbe(t *testing.T, execs *atomic.Int32) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if execs.Load() >= 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("distro probe did not run within 3s (execs=%d)", execs.Load())
}

func TestSSHDiscoveryExplicitOffSurvivesSave(t *testing.T) {
	for _, proto := range []string{"sftp", "scp"} {
		t.Run(proto, func(t *testing.T) {
			addr, counts := startCwdSSHServer(t, newTestCwdFS(), "")
			cfg := terminalTestConfig(addr)
			if err := json.Unmarshal([]byte(`{"sshDiscoveryEnabled":false}`), &cfg); err != nil {
				t.Fatal(err)
			}
			saved, err := json.Marshal(cfg)
			if err != nil || !bytes.Contains(saved, []byte(`"sshDiscoveryEnabled":false`)) {
				t.Fatalf("explicit opt-out not saved: %v", err)
			}
			cfg.FileTransferProto = proto
			for _, id := range []string{"login", "reconnect"} {
				s := NewSSHSession(t.Name() + id)
				if err := s.Connect(cfg); err != nil {
					t.Fatal(err)
				}
				s.Disconnect()
				if counts.subsystems.Load() != 0 || counts.execs.Load() != 0 {
					t.Fatalf("%s: unexpected automatic probes: sftp=%d exec=%d", id, counts.subsystems.Load(), counts.execs.Load())
				}
			}
		})
	}
}

func TestSSHUnknownLoginProgramSkipsAutomaticExec(t *testing.T) {
	fs := newTestCwdFS()
	fs.setLink("/proc/101/exe", "/usr/bin/ap-cli")
	addr, counts := startCwdSSHServer(t, fs, "")
	s := NewSSHSession(t.Name())
	if err := s.Connect(probeTestConfig(addr)); err != nil {
		t.Fatal(err)
	}
	defer s.Disconnect()
	if s.ForegroundShell() != "ap-cli" {
		t.Fatalf("unexpected login program %q", s.ForegroundShell())
	}
	s.detectRemoteDistro()
	if counts.execs.Load() != 0 {
		t.Fatal("a bound PTY alone does not confirm a compatible shell")
	}
}

func TestSSHCwdOverSFTPAndClones(t *testing.T) {
	fs := newTestCwdFS()
	addr, counts := startCwdSSHServer(t, fs, "")
	source := NewSSHSession("cwd-source-" + t.Name())
	if err := source.Connect(terminalTestConfig(addr)); err != nil {
		t.Fatal(err)
	}
	defer source.Disconnect()
	waitForDistroProbe(t, &counts.execs)
	awaitCwd(t, source, "/home/terminal-101")
	if source.ForegroundShell() != "bash" {
		t.Fatalf("shell=%q", source.ForegroundShell())
	}
	// Discovery must not type even a single byte, nor open another transport.
	// (The distro probe's single exec is drained by waitForDistroProbe; cwd
	// discovery itself must not add any.)
	if counts.input.Load() != 0 || counts.execs.Load() != 1 || counts.connections.Load() != 1 {
		t.Fatal("cwd discovery used shell input, exec, or another transport")
	}
	source.SetCwdTracking(true)
	fs.setLink("/proc/101/cwd", "/tmp/中文 space")
	awaitCwd(t, source, "/tmp/中文 space")
	source.SetCwdTracking(false)
	fs.setLink("/proc/101/cwd", "/etc")
	time.Sleep(1100 * time.Millisecond)
	if GetSessionCwd(source.id) != "/tmp/中文 space" {
		t.Fatal("disabled tracker published cwd")
	}
	// Opening an SFTP tab with follow disabled still needs the current cwd.
	if cwd, err := source.CurrentCwd(); err != nil || cwd != "/etc" {
		t.Fatalf("on-demand cwd=%q err=%v", cwd, err)
	}
	if source.cwdTracking.Load() {
		t.Fatal("on-demand query enabled background polling")
	}

	clone := NewSSHChannelSession("cwd-clone-"+t.Name(), source)
	fs.setLink("/proc/102/exe", "/usr/bin/ap-cli")
	if err := clone.Connect(probeTestConfig(addr)); err != nil {
		t.Fatal(err)
	}
	defer clone.Disconnect()
	awaitCwd(t, clone, "/home/terminal-102")
	if !source.HasConfirmedShell() || clone.HasConfirmedShell() {
		t.Fatal("shell confirmation must reflect each channel's own login program")
	}
	if counts.connections.Load() != 1 || counts.subsystems.Load() != 1 {
		t.Fatal("clone did not reuse the transport and probe channel")
	}
	source.Disconnect()
	clone.SetCwdTracking(true)
	fs.setLink("/proc/102/cwd", "/var")
	awaitCwd(t, clone, "/var")
	if err := clone.Write([]byte("still alive\r")); err != nil {
		t.Fatal(err)
	}
	if counts.execs.Load() != 1 {
		t.Fatal("exec request used for cwd tracking")
	}
}

func TestSSHReconnectSkipsRejectedSFTPProbe(t *testing.T) {
	addr, counts := startCwdSSHServer(t, newTestCwdFS(), "deny-then-drop")
	config := probeTestConfig(addr)
	for _, id := range []string{"initial", "reconnect", "new-tab"} {
		s := NewSSHSession(t.Name() + id)
		if err := s.Connect(config); err != nil {
			t.Fatal(err)
		}
		if got := counts.subsystems.Load(); got != 1 {
			s.Disconnect()
			t.Fatalf("%s: got %d SFTP requests, want only the initial probe", id, got)
		}
		if err := s.Write([]byte("\r")); err != nil {
			t.Fatalf("%s: terminal unusable: %v", id, err)
		}
		s.Disconnect()
	}
	if counts.execs.Load() != 0 {
		t.Fatal("SFTP rejection must not trigger an exec fallback")
	}
}

func TestSSHReconnectRetriesInterruptedSFTPProbe(t *testing.T) {
	addr, counts := startCwdSSHServer(t, newTestCwdFS(), "close-without-reply")
	for _, id := range []string{"initial", "reconnect"} {
		s := NewSSHSession(t.Name() + id)
		if err := s.Connect(probeTestConfig(addr)); err != nil {
			t.Fatal(err)
		}
		s.Disconnect()
	}
	if got := counts.subsystems.Load(); got != 2 {
		t.Fatalf("got %d SFTP requests, a channel close is not an explicit refusal", got)
	}
}

func TestSSHCwdRejectionIsAccountSpecific(t *testing.T) {
	addr, counts := startCwdSSHServer(t, newTestCwdFS(), "deny")
	for _, user := range []string{"first", "second", "first"} {
		cfg := probeTestConfig(addr)
		cfg.User = user
		s := NewSSHSession(t.Name() + user)
		if err := s.Connect(cfg); err != nil {
			t.Fatal(err)
		}
		s.Disconnect()
	}
	if got := counts.subsystems.Load(); got != 2 {
		t.Fatalf("got %d SFTP requests, want one per account", got)
	}
}

func TestSSHCwdUnavailablePreservesTerminal(t *testing.T) {
	for _, mode := range []string{"deny", "hang", "no-proc"} {
		t.Run(mode, func(t *testing.T) {
			fs := newTestCwdFS()
			if mode == "no-proc" {
				delete(fs.files, "/proc/self/stat")
			}
			addr, counts := startCwdSSHServer(t, fs, mode)
			s := NewSSHSession("cwd-unavailable-" + mode)
			started := time.Now()
			if err := s.Connect(probeTestConfig(addr)); err != nil {
				t.Fatal(err)
			}
			defer s.Disconnect()
			if time.Since(started) > sshCwdTimeout+2*time.Second {
				t.Fatal("unbounded cwd probe")
			}
			if s.Status() != StatusConnected || counts.input.Load() != 0 || counts.execs.Load() != 0 {
				t.Fatal("unavailable probe affected terminal")
			}
			if err := s.Write([]byte("echo remains usable\r")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// ptyTestAdapter mirrors app_mcp.go's ptyAdapter: it narrows a session to the
// mcp.Pty surface, including the ForegroundShell() delegation that decides
// whether the completion acknowledgement is injected.
type ptyTestAdapter struct{ s *SSHSession }

func (p ptyTestAdapter) Write(data []byte) error { return p.s.Write(data) }
func (p ptyTestAdapter) OnData(cb func([]byte)) func() {
	return p.s.AddDataTap(cb)
}
func (p ptyTestAdapter) OnStatusChange(cb func(string)) func() {
	return p.s.AddStatusTap(func(st SessionStatus) { cb(string(st)) })
}
func (p ptyTestAdapter) Alive() bool { return p.s.Status() == StatusConnected }
func (p ptyTestAdapter) ForegroundShell() string {
	if shell, ok := any(p.s).(interface{ ForegroundShell() string }); ok {
		return shell.ForegroundShell()
	}
	return ""
}

// waitJobState polls a job until it leaves the running state.
func waitJobState(t *testing.T, j *mcp.Job, timeout time.Duration) (string, string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, _, _, state, _ := j.Snapshot()
		if state != mcp.StateRunning {
			return state, string(out)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("job never left running state")
	return "", ""
}
