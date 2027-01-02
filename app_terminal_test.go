package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"golang.org/x/crypto/ssh"
)

func TestCreateSPICESessionThroughSSHTunnel(t *testing.T) {
	testDesktopSessionThroughSSHTunnel(t, "spice", 3, 5903, []string{"main", "display", "inputs", "cursor"})
}

func TestCreateVNCSessionThroughSSHTunnel(t *testing.T) {
	testDesktopSessionThroughSSHTunnel(t, "vnc", 5900, 5900, []string{"rfb"})
}

func testDesktopSessionThroughSSHTunnel(t *testing.T, protocol string, port, targetPort int, channels []string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	serverConfig := &ssh.ServerConfig{
		PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if meta.User() != "jump" || string(password) != "jump-pw" {
				return nil, fmt.Errorf("unexpected jump-host credentials")
			}
			return nil, nil
		},
	}
	serverConfig.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	targets := make(chan string, 8)
	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		conn, channels, requests, err := ssh.NewServerConn(raw, serverConfig)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		for request := range channels {
			var target struct {
				Host       string
				Port       uint32
				OriginHost string
				OriginPort uint32
			}
			if request.ChannelType() != "direct-tcpip" || ssh.Unmarshal(request.ExtraData(), &target) != nil {
				request.Reject(ssh.UnknownChannelType, "unsupported")
				continue
			}
			channel, requests, err := request.Accept()
			if err != nil {
				continue
			}
			targets <- net.JoinHostPort(target.Host, fmt.Sprint(target.Port))
			go ssh.DiscardRequests(requests)
			go func() {
				defer channel.Close()
				if protocol == "vnc" {
					// VNCProxy performs the RFB handshake with the upstream server
					// before relaying post-handshake traffic.
					_, _ = channel.Write([]byte("RFB 003.008\n"))
					buf := make([]byte, 12)
					if _, err := io.ReadFull(channel, buf); err != nil {
						return
					}
					_, _ = channel.Write([]byte{1, 1}) // 1 type: None (1)
					choice := make([]byte, 1)
					if _, err := io.ReadFull(channel, choice); err != nil {
						return
					}
					_, _ = channel.Write([]byte{0, 0, 0, 0}) // SecurityResult OK
				}
				_, _ = io.Copy(channel, channel)
			}()
		}
	}()
	connections, err := store.NewConnectionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	connections.SetPasswordStore(stubPasswordStore{})
	if err := connections.Save(session.ConnectionStoreData{Connections: []session.ConnectionConfig{{
		ID: "jump", Type: "ssh", Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		User: "jump", AuthType: "password",
	}}}); err != nil {
		t.Fatal(err)
	}
	a := &App{sessionManager: session.NewSessionManager(), tunnelService: session.NewTunnelService(), connectionStore: connections}
	t.Cleanup(a.tunnelService.Shutdown)
	info, err := a.CreateSession(protocol, session.ConnectionConfig{
		Type: protocol, Host: protocol + ".internal.invalid", Port: port,
		TunnelSSHConnID: "jump", TunnelSSHPassword: "jump-pw",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.CloseSession(info.ID) })
	endpoint, err := url.Parse(info.ProxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	if endpoint.Hostname() != "127.0.0.1" || info.Status != session.StatusConnected || info.Type != protocol {
		t.Fatalf("%s did not return a connected local proxy: %+v", protocol, info)
	}
	dialer := websocket.Dialer{Subprotocols: []string{"binary"}, HandshakeTimeout: 3 * time.Second}
	var sockets []*websocket.Conn
	for _, channel := range channels {
		ws, _, err := dialer.Dial(info.ProxyAddr, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		if protocol == "vnc" {
			// Complete the local RFB 3.8 + None (1) handshake with VNCProxy.
			if _, banner, err := ws.ReadMessage(); err != nil || string(banner) != "RFB 003.008\n" {
				t.Fatalf("vnc local banner failed: %q, %v", banner, err)
			}
			if err := ws.WriteMessage(websocket.BinaryMessage, []byte("RFB 003.008\n")); err != nil {
				t.Fatal(err)
			}
			if _, types, err := ws.ReadMessage(); err != nil || len(types) != 2 || types[0] != 1 || types[1] != 1 {
				t.Fatalf("vnc local security types failed: %v, %v", types, err)
			}
			if err := ws.WriteMessage(websocket.BinaryMessage, []byte{1}); err != nil {
				t.Fatal(err)
			}
			if _, secRes, err := ws.ReadMessage(); err != nil || len(secRes) != 4 || secRes[0]|secRes[1]|secRes[2]|secRes[3] != 0 {
				t.Fatalf("vnc local security result failed: %v, %v", secRes, err)
			}
		}
		payload := "REDQ:" + channel
		if err := ws.WriteMessage(websocket.BinaryMessage, []byte(payload)); err != nil {
			t.Fatal(err)
		}
		kind, echoed, err := ws.ReadMessage()
		if err != nil || kind != websocket.BinaryMessage || string(echoed) != payload {
			t.Fatalf("%s %s channel did not travel through SSH: %q, %v", protocol, channel, echoed, err)
		}
		select {
		case target := <-targets:
			if target != net.JoinHostPort(protocol+".internal.invalid", fmt.Sprint(targetPort)) {
				t.Fatalf("SSH channel reached %q", target)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s channel bypassed the SSH tunnel", protocol)
		}
		sockets = append(sockets, ws)
	}
	if err := a.CloseSession(info.ID); err != nil {
		t.Fatal(err)
	}
	for _, ws := range sockets {
		if _, _, err := ws.ReadMessage(); err == nil {
			t.Fatalf("%s channel survived session/tunnel shutdown", protocol)
		}
	}
}

func TestAppendFileBase64RejectsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks may require Windows developer mode")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "download")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	err := (&App{}).AppendFileBase64(link, base64.StdEncoding.EncodeToString([]byte("overwrite")), 0)
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("AppendFileBase64 symlink error = %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "safe" {
		t.Fatalf("symlink target changed to %q", got)
	}
}

// Only the entry hop can resolve the exit alias. Only the exit hop can
// resolve the destination alias. Direct or single-hop dialing cannot pass.
func sessionChainTestHop(t *testing.T, name, expectedHost, forwardAddr string) int {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if meta.User() != name || string(password) != name+"-password" {
			return nil, fmt.Errorf("wrong credentials")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer raw.Close()
				conn, channels, reqs, err := ssh.NewServerConn(raw, cfg)
				if err != nil {
					return
				}
				defer conn.Close()
				go ssh.DiscardRequests(reqs)
				for request := range channels {
					var dest struct {
						Host       string
						Port       uint32
						OriginHost string
						OriginPort uint32
					}
					if request.ChannelType() != "direct-tcpip" || ssh.Unmarshal(request.ExtraData(), &dest) != nil || dest.Host != expectedHost {
						request.Reject(ssh.ConnectionFailed, "unexpected destination")
						continue
					}
					ch, reqs, err := request.Accept()
					if err != nil {
						continue
					}
					go ssh.DiscardRequests(reqs)
					go func() {
						defer ch.Close()
						if forwardAddr == "" {
							io.Copy(ch, ch)
							return
						}
						target, err := net.DialTimeout("tcp", forwardAddr, time.Second)
						if err != nil {
							return
						}
						defer target.Close()
						go func() { io.Copy(ch, target); ch.Close() }()
						io.Copy(target, ch)
					}()
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestJumpChainArchiveAndSync(t *testing.T) {
	h := newRekeyHarness(t, credentials.ModeKeychain, "")
	source := h.app()
	dest := newRekeyHarness(t, credentials.ModeKeychain, "").app()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	chain := session.JumpChain{ID: "jumpchain-prod", Name: "prod", Hops: []session.ConnectionConfig{
		{Type: "ssh", Host: "entry", Port: 8322, AuthType: "identity", IdentityId: "i1"},
		{Type: "ssh", Host: "exit", Port: 22, AuthType: "keyText", KeyContent: "private-hop-key", Password: "hop-secret"},
	}}
	check(source.SaveJumpChains([]session.JumpChain{chain}))
	check(source.SaveConnections(session.ConnectionStoreData{Connections: []session.ConnectionConfig{{ID: "target", Type: "ssh", TunnelSSHConnID: chain.ID, ProxyId: "px1"}}}))
	if source.SaveJumpChains(nil) == nil {
		t.Fatal("deleted referenced chain")
	}
	options := ExportOptions{ConnectionIDs: []string{"target"}}
	if _, err := source.exportArchive("pass", options); err == nil {
		t.Fatal("missing chain accepted")
	}
	options.JumpChainIDs = []string{chain.ID}
	if _, err := source.exportArchive("pass", options); err == nil {
		t.Fatal("missing proxy accepted")
	}
	options.ProxyIDs = []string{"px1"}
	options.IdentityIDs = []string{"i1"}
	path := filepath.Join(t.TempDir(), "network.utm")
	check(source.ExportConnections(path, "pass", options))
	for _, file := range []string{path, filepath.Join(h.dir, "jumpChains.json")} {
		raw, err := os.ReadFile(file)
		check(err)
		for _, secret := range []string{"private-hop-key", "hop-secret", "pw-proxy", "pw-ident"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("plaintext secret in %s", file)
			}
		}
	}
	result, err := dest.ParseImportFile("uniterm", path, "pass")
	check(err)
	check(dest.ApplyImport(*result))
	data, err := dest.LoadConnections()
	check(err)
	proxies, err := dest.LoadProxies()
	check(err)
	if len(data.JumpChains) != 2 || len(data.Connections) != 2 || len(proxies.Proxies) != 2 {
		t.Fatal("lost network data")
	}
	c, p := data.Connections[1], proxies.Proxies[1]
	if c.ProxyId != p.ID || p.ID == "px1" || p.Pass != "pw-proxy" || c.TunnelSSHConnID != data.JumpChains[1].ID || c.TunnelSSHConnID == chain.ID {
		t.Fatal("network reference not remapped")
	}
	hops, err := dest.sessionJumpHostChain(c)
	check(err)
	if len(hops) != 2 || hops[0].Port != 8322 || hops[0].Password != "pw-ident" || hops[1].KeyContent != "private-hop-key" {
		t.Fatal("hop credentials lost")
	}
	for _, st := range source.syncableStores() {
		if st.BlobName() == "connections.json" {
			raw, err := st.ExportPlain()
			check(err)
			if strings.Contains(string(raw), "hop-secret") {
				t.Fatal("chain secrets in connection scope")
			}
		}
		if st.BlobName() == "jumpChains.json" {
			raw, err := st.ExportPlain()
			check(err)
			check(dest.connectionStore.JumpChains.ImportPlain(raw))
			synced, err := dest.connectionStore.JumpChains.Load()
			check(err)
			if len(synced.JumpChains) != 1 || synced.JumpChains[0].Hops[1].Password != "hop-secret" {
				t.Fatal("sync lost hops")
			}
			return
		}
	}
	t.Fatal("missing sync store")
}

func TestSessionJumpHostChainTraffic(t *testing.T) {
	t.Run("connections", func(t *testing.T) { testJumpTraffic(t, false) })
	t.Run("custom", func(t *testing.T) { testJumpTraffic(t, true) })
}
func testJumpTraffic(t *testing.T, custom bool) {
	exitPort := sessionChainTestHop(t, "exit", "target.internal.invalid", "")
	entryPort := sessionChainTestHop(t, "entry", "exit.internal.invalid", net.JoinHostPort("127.0.0.1", strconv.Itoa(exitPort)))
	connections, err := store.NewConnectionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	connections.SetPasswordStore(stubPasswordStore{})
	hops := []session.ConnectionConfig{
		{ID: "entry", Type: "ssh", Host: "127.0.0.1", Port: entryPort, User: "entry", AuthType: "password", Password: "entry-password"},
		{ID: "exit", Type: "ssh", Host: "exit.internal.invalid", Port: exitPort, User: "exit", AuthType: "password", Password: "exit-password", TunnelSSHConnID: "entry"},
	}
	exitID := "exit"
	if custom {
		exitID = "jumpchain-local"
		hops[1].TunnelSSHConnID = ""
		err = connections.JumpChains.Save(store.JumpChainData{JumpChains: []session.JumpChain{{ID: exitID, Name: "local", Hops: hops}}})
	} else {
		err = connections.Save(session.ConnectionStoreData{Connections: hops})
	}
	if err != nil {
		t.Fatal(err)
	}
	a := &App{connectionStore: connections, tunnelService: session.NewTunnelService()}
	t.Cleanup(a.tunnelService.Shutdown)
	config := session.ConnectionConfig{Type: "tcp", Host: "target.internal.invalid", Port: 2222, TunnelSSHConnID: exitID}
	if err := a.setupJumpHostTunnel("test-chain", "tcp", &config); err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(config.Host, strconv.Itoa(config.Port)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, "through-both-hops"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len("through-both-hops"))
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "through-both-hops" {
		t.Fatalf("forwarded data = %q, %v", buf, err)
	}
	if config.TunnelTargetHost != "target.internal.invalid" || config.TunnelTargetPort != 2222 {
		t.Fatal("lost original target")
	}
	if _, err := a.TestConnection(session.ConnectionConfig{Type: "tcp", Host: "target.internal.invalid", Port: 2222, TunnelSSHConnID: exitID}); err != nil {
		t.Fatalf("test connection uses a different route: %v", err)
	}
}

func TestSessionJumpHostChainCredentials(t *testing.T) {
	connections, err := store.NewConnectionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	connections.SetPasswordStore(stubPasswordStore{})
	identities, err := store.NewIdentityStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	identities.SetPasswordStore(stubPasswordStore{})
	if err := identities.Save(session.IdentityStoreData{Identities: []session.Identity{{ID: "identity", Username: "identity-user", AuthType: "password", Password: "identity-password"}}}); err != nil {
		t.Fatal(err)
	}
	a := &App{connectionStore: connections, identityStore: identities}
	for _, identity := range []bool{false, true} {
		t.Run(fmt.Sprintf("identity=%v", identity), func(t *testing.T) {
			authType := "password"
			if identity {
				authType = "identity"
			}
			if err := connections.Save(session.ConnectionStoreData{Connections: []session.ConnectionConfig{
				{ID: "entry", Type: "ssh", AuthType: authType, IdentityId: "identity"},
				{ID: "exit", Type: "ssh", User: "saved-user", Password: "saved-password", AuthType: "password", TunnelSSHConnID: "entry", TunnelSSHUser: "entry-user", TunnelSSHPassword: "entry-password"},
			}}); err != nil {
				t.Fatal(err)
			}
			chain, err := a.sessionJumpHostChain(session.ConnectionConfig{TunnelSSHConnID: "exit", TunnelSSHUser: "temporary", TunnelSSHPassword: "temporary"})
			if err != nil {
				t.Fatal(err)
			}
			wantUser, wantPassword := "entry-user", "entry-password"
			if identity {
				wantUser, wantPassword = "identity-user", "identity-password"
			}
			if chain[0].User != wantUser || chain[0].Password != wantPassword {
				t.Fatal("parent credentials resolved incorrectly")
			}
			if chain[1].User != "saved-user" || chain[1].Password != "saved-password" {
				t.Fatal("temporary credentials replaced saved credentials")
			}
		})
	}
}

func TestParseShellHistoryPlainZsh(t *testing.T) {
	// The macOS default: EXTENDED_HISTORY off, one command per line.
	raw := "ls\ncd ~/dev\ngit status\n"
	got := parseShellHistory(raw, 10)
	want := []string{"git status", "cd ~/dev", "ls"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistoryExtendedZsh(t *testing.T) {
	// oh-my-zsh and friends turn EXTENDED_HISTORY on.
	raw := ": 1730000000:0;claude\n: 1730000005:12;git push\n"
	got := parseShellHistory(raw, 10)
	want := []string{"git push", "claude"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistoryTrailingNewlineContinuation(t *testing.T) {
	// Seen in the wild: a pasted command keeps its trailing newline, which zsh
	// stores as a backslash plus an empty line. The command is still usable.
	raw := "ssh app@10.0.0.1\\\n\nls\n"
	got := parseShellHistory(raw, 10)
	want := []string{"ls", "ssh app@10.0.0.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistorySkipsMultiLineCommands(t *testing.T) {
	// A loop cannot be offered as a single-line completion.
	raw := "for i in 1 2 3; do\\\necho $i\\\ndone\nls\n"
	got := parseShellHistory(raw, 10)
	want := []string{"ls"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistorySkipsBashTimestamps(t *testing.T) {
	raw := "#1730000000\nls\n#1730000005\ngit status\n"
	got := parseShellHistory(raw, 10)
	want := []string{"git status", "ls"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistoryDedupesKeepingNewest(t *testing.T) {
	raw := "ls\ngit status\nls\n"
	got := parseShellHistory(raw, 10)
	want := []string{"ls", "git status"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistoryRespectsLimit(t *testing.T) {
	raw := "a\nb\nc\nd\n"
	got := parseShellHistory(raw, 2)
	want := []string{"d", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseShellHistoryDropsInvalidUTF8(t *testing.T) {
	raw := "ls\n\xff\xfe bad\ngit status\n"
	got := parseShellHistory(raw, 10)
	want := []string{"git status", "bad", "ls"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestShellHistoryPathPrefersHistfile(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom_history")
	t.Setenv("HISTFILE", want)
	if got := shellHistoryPath(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestShellHistoryPathFollowsShell(t *testing.T) {
	t.Setenv("HISTFILE", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	// os.UserHomeDir reads USERPROFILE on Windows; set both so the override
	// works on every platform.
	t.Setenv("USERPROFILE", home)

	t.Setenv("SHELL", "/bin/zsh")
	if got, want := shellHistoryPath(), filepath.Join(home, ".zsh_history"); got != want {
		t.Fatalf("zsh: got %q, want %q", got, want)
	}
	t.Setenv("SHELL", "/bin/bash")
	if got, want := shellHistoryPath(), filepath.Join(home, ".bash_history"); got != want {
		t.Fatalf("bash: got %q, want %q", got, want)
	}
}

func TestReadShellHistoryTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")

	// Small file: returned whole, no truncation.
	if err := os.WriteFile(path, []byte("first\nsecond\n"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, truncated, err := readShellHistoryTail(path, 1024)
	if err != nil || truncated || string(raw) != "first\nsecond\n" {
		t.Fatalf("small file: %q truncated=%v err=%v", raw, truncated, err)
	}

	// File larger than the cap: only the tail survives and the partial first
	// line ("ld" — the cut middle of "old-command") is dropped.
	big := "old-command\n" + strings.Repeat("x", 100) + "\nnewer\nnewest\n"
	if err := os.WriteFile(path, []byte(big), 0600); err != nil {
		t.Fatal(err)
	}
	raw, truncated, err = readShellHistoryTail(path, 20)
	if err != nil || !truncated {
		t.Fatalf("big file: truncated=%v err=%v", truncated, err)
	}
	commands := parseShellHistory(string(raw), 10)
	if len(commands) == 0 || commands[0] != "newest" {
		t.Fatalf("tail lost newest entries: %q", commands)
	}
	for _, command := range commands {
		if command == "old-command" || strings.HasPrefix(command, "x") {
			t.Fatalf("head entry survived the tail read: %q", commands)
		}
	}
}

func TestIsMachineReport(t *testing.T) {
	machine := []string{
		"\x1b[I",         // focus in
		"\x1b[O",         // focus out — clicking the AI panel fires this
		"\x1b[<0;33;12M", // SGR mouse press
		"\x1b[<0;33;12m", // SGR mouse release
		"\x1b[<64;10;5M", // SGR wheel up (tmux mouse-mode scroll)
		"\x1b[M !\"",     // X10 mouse: ESC [ M + 3 bytes
	}
	for _, s := range machine {
		if !isMachineReport(s) {
			t.Errorf("expected %q classified as machine report", s)
		}
	}
	typed := []string{
		"ls\r",
		"\x03",   // Ctrl+C
		"\x1b[A", // arrow up — real keyboard key
		"exit\n",
		"\x1b[200~paste\x1b[201~", // bracketed paste is user input
		"\x1b[<0;33;12Mls\r",      // mixed chunk still counts as user input
		"\x1b[<",                  // truncated garbage — not a report
	}
	for _, s := range typed {
		if isMachineReport(s) {
			t.Errorf("expected %q classified as typed input", s)
		}
	}
}

func TestClipboardImagePathConversion(t *testing.T) {
	cases := []struct {
		in   string
		wsl  string
		msys string
		cyg  string
	}{
		{`C:\Users\Alice\AppData\Local\Temp\uniterm-paste-a\shot.png`, `/mnt/c/Users/Alice/AppData/Local/Temp/uniterm-paste-a/shot.png`, `/c/Users/Alice/AppData/Local/Temp/uniterm-paste-a/shot.png`, `/cygdrive/c/Users/Alice/AppData/Local/Temp/uniterm-paste-a/shot.png`},
		{`D:\file.png`, `/mnt/d/file.png`, `/d/file.png`, `/cygdrive/d/file.png`},
		{`\\wsl.localhost\Ubuntu\tmp\shot.png`, `/tmp/shot.png`, `//wsl.localhost/Ubuntu/tmp/shot.png`, `//wsl.localhost/Ubuntu/tmp/shot.png`},
	}
	for _, tc := range cases {
		if got := windowsPathToWSL(tc.in); got != tc.wsl {
			t.Errorf("windowsPathToWSL(%q) = %q, want %q", tc.in, got, tc.wsl)
		}
		if got := windowsPathToMSYS(tc.in); got != tc.msys {
			t.Errorf("windowsPathToMSYS(%q) = %q, want %q", tc.in, got, tc.msys)
		}
		if got := windowsPathToCygdrive(tc.in); got != tc.cyg {
			t.Errorf("windowsPathToCygdrive(%q) = %q, want %q", tc.in, got, tc.cyg)
		}
	}
}

func TestClipboardImageQuoting(t *testing.T) {
	if got := quotePosix("/tmp/it's here/a.png"); got != `'/tmp/it'\''s here/a.png'` {
		t.Errorf("quotePosix = %q", got)
	}
	if got := quotePowerShell(`C:\it's here\a.png`); got != `'C:\it''s here\a.png'` {
		t.Errorf("quotePowerShell = %q", got)
	}
	if got := quoteCmdArg(`C:\Program Files\a.png`); got != `"C:\Program Files\a.png"` {
		t.Errorf("quoteCmdArg = %q", got)
	}
}

func TestSanitizeClipboardImageName(t *testing.T) {
	if got := sanitizeClipboardImageName(`..\..\evil.png`, "image/png"); got != "evil.png" {
		t.Errorf("path traversal name = %q", got)
	}
	if got := sanitizeClipboardImageName(`a<b>c:"d|e?f*.png`, "image/png"); got != "a_b_c__d_e_f_.png" {
		t.Errorf("illegal chars name = %q", got)
	}
	if got := sanitizeClipboardImageName("", "image/jpeg"); got != "" {
		t.Errorf("empty name should stay empty, got %q", got)
	}
	if got := sanitizeClipboardImageName("screenshot", "image/jpeg"); got != "screenshot.jpg" {
		t.Errorf("missing extension got %q", got)
	}
	if got := sanitizeClipboardImageName("con.png", "image/png"); got != "_con.png" {
		t.Errorf("reserved Windows name got %q", got)
	}
	long := strings.Repeat("a", 200) + ".png"
	got := sanitizeClipboardImageName(long, "image/png")
	if !strings.HasSuffix(got, ".png") || len([]rune(got)) != 120 {
		t.Errorf("long name not truncated with extension: len=%d suffix=%q", len([]rune(got)), got[len(got)-4:])
	}
}

func TestPrepareClipboardImages(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 11, 12, 0, time.UTC)
	images := prepareClipboardImages([]clipboardImage{
		{Name: "", MIME: "image/png", Data: []byte("png")},
		{Name: "shot.png", MIME: "image/png", Data: []byte("a")},
		{Name: "shot.png", MIME: "image/png", Data: []byte("b")},
		{Name: "shot.png", MIME: "image/png", Data: []byte("c")},
		{Name: "", MIME: "image/png", Data: nil},
	}, now)
	if len(images) != 4 {
		t.Fatalf("got %d images, want 4", len(images))
	}
	if !strings.HasPrefix(images[0].Name, "image-20261223-101112-") || !strings.HasSuffix(images[0].Name, ".png") {
		t.Errorf("generated name = %q", images[0].Name)
	}
	if images[1].Name != "shot.png" || images[2].Name != "shot-2.png" || images[3].Name != "shot-3.png" {
		t.Errorf("deduped names = %q, %q, %q", images[1].Name, images[2].Name, images[3].Name)
	}
}

func TestWriteLocalPastedImage(t *testing.T) {
	dir := t.TempDir()
	p1, err := writeLocalPastedImage(dir, "shot.png", []byte("first"))
	if err != nil {
		t.Fatalf("first write: %v", err)
	}
	if filepath.Base(p1) != "shot.png" {
		t.Errorf("first path = %q", p1)
	}
	p2, err := writeLocalPastedImage(dir, "shot.png", []byte("second"))
	if err != nil {
		t.Fatalf("second write: %v", err)
	}
	if filepath.Base(p2) != "shot-2.png" {
		t.Errorf("second path = %q", p2)
	}
	assertFileContent(t, p1, "first")
	assertFileContent(t, p2, "second")
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(data) != want {
		t.Errorf("%s content = %q, want %q", path, data, want)
	}
}
