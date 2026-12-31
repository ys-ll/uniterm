package packetcap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestRemoteTcpdumpCommand_ShellExpansion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX sh test")
	}

	tmpDir := t.TempDir()
	fakeTcpdump := filepath.Join(tmpDir, "tcpdump")
	if err := os.WriteFile(fakeTcpdump, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0o755); err != nil {
		t.Fatalf("write fake tcpdump: %v", err)
	}

	runCmd := func(iface string, port int, sshConn string, filterBPF ...string) []string {
		t.Helper()
		script := remoteTcpdumpCommand(iface, port, filterBPF...)
		cmd := exec.Command("/bin/sh", "-c", script)
		env := []string{"PATH=" + tmpDir + ":" + os.Getenv("PATH")}
		if sshConn != "" {
			env = append(env, "SSH_CONNECTION="+sshConn)
		}
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("sh failed: %v\noutput: %s\nscript: %s", err, out, script)
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}

	t.Run("with SSH_CONNECTION IPv4", func(t *testing.T) {
		args := runCmd("eth0", 2222, "10.0.0.5 51234 10.0.0.10 2222")
		want := []string{"-i", "eth0", "-s", "0", "-U", "-w", "-", "not (host 10.0.0.5 and port 51234 and host 10.0.0.10 and port 2222)"}
		if strings.Join(args, "|") != strings.Join(want, "|") {
			t.Fatalf("got args %v, want %v", args, want)
		}
	})

	t.Run("with SSH_CONNECTION IPv6 zone stripped", func(t *testing.T) {
		args := runCmd("", 0, "fe80::1%eth0 54321 fe80::2%eth0 22")
		want := []string{"-i", "any", "-s", "0", "-U", "-w", "-", "not (host fe80::1 and port 54321 and host fe80::2 and port 22)"}
		if strings.Join(args, "|") != strings.Join(want, "|") {
			t.Fatalf("got args %v, want %v", args, want)
		}
	})

	t.Run("fallback without SSH_CONNECTION", func(t *testing.T) {
		args := runCmd("ens33", 2200, "")
		want := []string{"-i", "ens33", "-s", "0", "-U", "-w", "-", "not port 2200"}
		if strings.Join(args, "|") != strings.Join(want, "|") {
			t.Fatalf("got args %v, want %v", args, want)
		}
	})

	t.Run("fallback default port 22", func(t *testing.T) {
		args := runCmd("", 0, "")
		want := []string{"-i", "any", "-s", "0", "-U", "-w", "-", "not port 22"}
		if strings.Join(args, "|") != strings.Join(want, "|") {
			t.Fatalf("got args %v, want %v", args, want)
		}
	})

	t.Run("with UI filter", func(t *testing.T) {
		args := runCmd("eth0", 2222, "10.0.0.5 51234 10.0.0.10 2222", "(tcp and port 80)")
		want := []string{"-i", "eth0", "-s", "0", "-U", "-w", "-", "(tcp and port 80) and not (host 10.0.0.5 and port 51234 and host 10.0.0.10 and port 2222)"}
		if strings.Join(args, "|") != strings.Join(want, "|") {
			t.Fatalf("got args %v, want %v", args, want)
		}
	})

	t.Run("with UI filter fallback port", func(t *testing.T) {
		args := runCmd("", 0, "", "(udp and port 53)")
		want := []string{"-i", "any", "-s", "0", "-U", "-w", "-", "(udp and port 53) and not port 22"}
		if strings.Join(args, "|") != strings.Join(want, "|") {
			t.Fatalf("got args %v, want %v", args, want)
		}
	})
}

// buildIPv4TCP constructs a minimal valid IPv4+TCP datagram (40 bytes).
func buildIPv4TCP(srcIP, dstIP [4]byte, srcPort, dstPort uint16) []byte {
	ip := make([]byte, 40)
	ip[0] = 0x45 // IPv4, IHL=5 (20 bytes)
	binary.BigEndian.PutUint16(ip[2:4], 40)
	ip[8] = 64 // TTL
	ip[9] = 6  // TCP
	copy(ip[12:16], srcIP[:])
	copy(ip[16:20], dstIP[:])
	binary.BigEndian.PutUint16(ip[20:22], srcPort)
	binary.BigEndian.PutUint16(ip[22:24], dstPort)
	ip[32] = 0x50 // TCP data offset = 5 (20 bytes)
	ip[33] = 0x02 // SYN
	return ip
}

func buildPcapStream(linktype uint32, frames ...[]byte) []byte {
	var buf bytes.Buffer
	gh := make([]byte, 24)
	// Little-endian pcap magic 0xa1b2c3d4
	binary.LittleEndian.PutUint32(gh[0:4], 0xa1b2c3d4)
	binary.LittleEndian.PutUint16(gh[4:6], 2)
	binary.LittleEndian.PutUint16(gh[6:8], 4)
	binary.LittleEndian.PutUint32(gh[16:20], 65535)
	binary.LittleEndian.PutUint32(gh[20:24], linktype)
	buf.Write(gh)

	for _, f := range frames {
		ph := make([]byte, 16)
		binary.LittleEndian.PutUint32(ph[0:4], 1700000000)
		binary.LittleEndian.PutUint32(ph[4:8], 123456)
		binary.LittleEndian.PutUint32(ph[8:12], uint32(len(f)))
		binary.LittleEndian.PutUint32(ph[12:16], uint32(len(f)))
		buf.Write(ph)
		buf.Write(f)
	}
	return buf.Bytes()
}

func TestStreamPcap_LinkTypes(t *testing.T) {
	ip := buildIPv4TCP([4]byte{192, 168, 1, 10}, [4]byte{10, 0, 0, 1}, 12345, 443)

	eth := make([]byte, 14+len(ip))
	eth[12], eth[13] = 0x08, 0x00
	copy(eth[14:], ip)

	sll := make([]byte, 16+len(ip))
	sll[14], sll[15] = 0x08, 0x00
	copy(sll[16:], ip)

	sll2 := make([]byte, 20+len(ip))
	sll2[0], sll2[1] = 0x08, 0x00
	copy(sll2[20:], ip)

	nullLoop := make([]byte, 4+len(ip))
	nullLoop[0] = 2 // AF_INET
	copy(nullLoop[4:], ip)

	cases := []struct {
		name     string
		linktype uint32
		frame    []byte
	}{
		{"ethernet", 1, eth},
		{"linux_sll", 113, sll},
		{"linux_sll2", 276, sll2},
		{"bsd_null", 0, nullLoop},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := buildPcapStream(tc.linktype, tc.frame)
			var got []*Packet
			if err := streamPcap(context.Background(), bytes.NewReader(raw), func(p *Packet) {
				got = append(got, p)
			}); err != nil {
				t.Fatalf("streamPcap error: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("got %d packets, want 1", len(got))
			}
			if got[0].Protocol != "TCP" || got[0].SourceIP != "192.168.1.10" || got[0].DestPort != 443 {
				t.Fatalf("unexpected parsed packet: %+v", got[0])
			}
		})
	}
}

// startMockSSHServer starts a minimal local SSH server on 127.0.0.1:0 that
// accepts password auth and delegates each "exec" channel to handler.
func startMockSSHServer(t *testing.T, handler func(ch ssh.Channel, reqs <-chan *ssh.Request)) (string, int) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			return &ssh.Permissions{}, nil
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sconn, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				defer sconn.Close()
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					if nc.ChannelType() != "session" {
						_ = nc.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, chReqs, err := nc.Accept()
					if err != nil {
						continue
					}
					go handler(ch, chReqs)
				}
			}(conn)
		}
	}()

	addr := ln.Addr().(*net.TCPAddr)
	return addr.IP.String(), addr.Port
}

func TestRemoteCapture_StopUnblocksWhenSilentAndIgnoresSignal(t *testing.T) {
	origGrace := remoteStopGrace
	remoteStopGrace = 80 * time.Millisecond
	t.Cleanup(func() { remoteStopGrace = origGrace })

	started := make(chan struct{})
	host, port := startMockSSHServer(t, func(ch ssh.Channel, reqs <-chan *ssh.Request) {
		defer ch.Close()
		for req := range reqs {
			switch req.Type {
			case "exec":
				_ = req.Reply(true, nil)
				// Write pcap global header, then stay completely silent and
				// ignore any subsequent signal requests.
				_, _ = ch.Write(buildPcapStream(1))
				close(started)
			case "signal":
				_ = req.Reply(false, nil)
			default:
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := CaptureConfig{
		Remote:       true,
		RemoteConnID: "test-conn",
		RemoteIface:  "eth0",
		SSHConfig: &ResolvedSSH{
			Host:     host,
			Port:     port,
			User:     "root",
			Password: "secret",
			AuthType: "password",
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- remoteCapture(ctx, cfg, func(*Packet) {})
	}()

	select {
	case <-started:
	case err := <-done:
		t.Fatalf("remoteCapture exited before exec started: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("mock ssh exec did not start")
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, errStopped) {
			t.Fatalf("expected errStopped, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("remoteCapture hung after ctx cancel")
	}
}

func TestRemoteCapture_SendsSIGINTOnCancel(t *testing.T) {
	origGrace := remoteStopGrace
	remoteStopGrace = 500 * time.Millisecond
	t.Cleanup(func() { remoteStopGrace = origGrace })

	started := make(chan struct{})
	sigCh := make(chan string, 1)
	host, port := startMockSSHServer(t, func(ch ssh.Channel, reqs <-chan *ssh.Request) {
		defer ch.Close()
		for req := range reqs {
			switch req.Type {
			case "exec":
				_ = req.Reply(true, nil)
				_, _ = ch.Write(buildPcapStream(1))
				close(started)
			case "signal":
				var payload struct{ Signal string }
				_ = ssh.Unmarshal(req.Payload, &payload)
				select {
				case sigCh <- payload.Signal:
				default:
				}
				_ = req.Reply(true, nil)
				// Simulate clean tcpdump exit upon receiving SIGINT.
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				return
			default:
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := CaptureConfig{
		Remote:       true,
		RemoteConnID: "test-conn",
		RemoteIface:  "eth0",
		SSHConfig: &ResolvedSSH{
			Host:     host,
			Port:     port,
			User:     "root",
			Password: "secret",
			AuthType: "password",
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- remoteCapture(ctx, cfg, func(*Packet) {})
	}()

	select {
	case <-started:
	case err := <-done:
		t.Fatalf("remoteCapture exited before exec started: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("mock ssh exec did not start")
	}
	cancel()

	select {
	case sig := <-sigCh:
		if sig != string(ssh.SIGINT) {
			t.Fatalf("got signal %q, want %q", sig, ssh.SIGINT)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected SIGINT to be sent on cancel")
	}

	select {
	case err := <-done:
		if !errors.Is(err, errStopped) {
			t.Fatalf("expected errStopped, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("remoteCapture did not exit after SIGINT")
	}
}

func TestRemoteCapture_SurfacesStderrError(t *testing.T) {
	host, port := startMockSSHServer(t, func(ch ssh.Channel, reqs <-chan *ssh.Request) {
		defer ch.Close()
		for req := range reqs {
			if req.Type == "exec" {
				_ = req.Reply(true, nil)
				_, _ = ch.Stderr().Write([]byte("tcpdump: eth0: Operation not permitted\n"))
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{1}))
				return
			}
		}
	})

	cfg := CaptureConfig{
		Remote:       true,
		RemoteConnID: "test-conn",
		RemoteIface:  "eth0",
		SSHConfig: &ResolvedSSH{
			Host:     host,
			Port:     port,
			User:     "root",
			Password: "secret",
			AuthType: "password",
		},
	}

	err := remoteCapture(context.Background(), cfg, func(*Packet) {})
	if err == nil || !strings.Contains(err.Error(), "Operation not permitted") {
		t.Fatalf("expected stderr error, got %v", err)
	}
}

func TestManager_RemoteBatchingAndErrorEmission(t *testing.T) {
	origInterval := emitBatchInterval
	emitBatchInterval = 15 * time.Millisecond
	t.Cleanup(func() { emitBatchInterval = origInterval })

	ip := buildIPv4TCP([4]byte{10, 1, 1, 1}, [4]byte{10, 1, 1, 2}, 40000, 80)
	eth := make([]byte, 14+len(ip))
	eth[12], eth[13] = 0x08, 0x00
	copy(eth[14:], ip)

	host, port := startMockSSHServer(t, func(ch ssh.Channel, reqs <-chan *ssh.Request) {
		defer ch.Close()
		for req := range reqs {
			if req.Type == "exec" {
				_ = req.Reply(true, nil)
				_, _ = ch.Write(buildPcapStream(1, eth, eth, eth))
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				return
			}
		}
	})

	mgr := NewManager()
	var (
		mu       sync.Mutex
		batched  int
		stopped  = make(chan map[string]any, 1)
	)
	mgr.SetEventEmitter(func(name string, payload any) {
		m, _ := payload.(map[string]any)
		switch name {
		case EventPackets:
			if pkts, ok := m["packets"].([]*Packet); ok {
				mu.Lock()
				batched += len(pkts)
				mu.Unlock()
			}
		case EventStopped:
			select {
			case stopped <- m:
			default:
			}
		}
	})

	_, err := mgr.Start(CaptureConfig{
		Remote:       true,
		RemoteConnID: "c1",
		RemoteIface:  "eth0",
		SSHConfig: &ResolvedSSH{
			Host:     host,
			Port:     port,
			User:     "root",
			Password: "secret",
			AuthType: "password",
		},
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	select {
	case ev := <-stopped:
		if ev["reason"] != "manual" {
			t.Fatalf("unexpected stop reason: %v", ev["reason"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for stopped event")
	}

	mu.Lock()
	gotBatched := batched
	mu.Unlock()
	if gotBatched != 3 {
		t.Fatalf("got %d batched packets, want 3", gotBatched)
	}
}
