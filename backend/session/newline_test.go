package session

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestTranslateNewlineInput(t *testing.T) {
	cases := []struct {
		name string
		mode string
		in   string
		want string
	}{
		{"cr default passthrough", "cr", "help\r", "help\r"},
		{"empty mode passthrough", "", "help\r", "help\r"},
		{"crlf single cr", "crlf", "help\r", "help\r\n"},
		{"crlf pasted crlf not doubled", "crlf", "a\r\nb\r", "a\r\nb\r\n"},
		{"lf single cr", "lf", "help\r", "help\n"},
		{"lf pasted crlf collapsed", "lf", "a\r\nb\r", "a\nb\n"},
		{"lf no cr unchanged", "lf", "abc", "abc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := string(translateNewlineInput(tc.mode, []byte(tc.in)))
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTranslateLocalEcho(t *testing.T) {
	if got := string(translateLocalEcho("lf", []byte("cmd\r"))); got != "cmd\r\n" {
		t.Fatalf("lf local echo got %q, want %q", got, "cmd\r\n")
	}
	if got := string(translateLocalEcho("cr", []byte("cmd\r"))); got != "cmd\r" {
		t.Fatalf("cr local echo got %q, want %q", got, "cmd\r")
	}
}

func TestLFOutputNormalizer_SplitChunks(t *testing.T) {
	var norm lfOutputNormalizer
	chunks := []struct {
		in   string
		want string
	}{
		{"line1\nline2\n", "line1\r\nline2\r\n"},
		{"already\r\n", "already\r\n"},
		{"split-cr\r", "split-cr\r"},
		{"\nafter-split\n", "\nafter-split\r\n"},
		{"plain", "plain"},
		{"\nnext", "\r\nnext"},
	}
	for i, tc := range chunks {
		got := string(norm.Normalize([]byte(tc.in)))
		if got != tc.want {
			t.Fatalf("chunk %d (%q): got %q, want %q", i, tc.in, got, tc.want)
		}
	}
}

func TestTelnetSession_LFNewlineMode(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	s := NewTelnetSession("telnet-lf")
	s.conn = clientConn
	s.newlineMode = "lf"

	var emitted bytes.Buffer
	s.SetOnDataCallback(func(b []byte) {
		emitted.Write(b)
	})

	// Inbound bare LF (e.g. Segger RTT) renders as CRLF in xterm.
	s.handleRead([]byte("RTT init\nready\n"))
	if got := emitted.String(); got != "RTT init\r\nready\r\n" {
		t.Fatalf("telnet handleRead got %q, want %q", got, "RTT init\r\nready\r\n")
	}

	// Outbound Enter (\r) is translated to LF (\n).
	recvCh := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 64)
		_ = serverConn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _ := serverConn.Read(buf)
		recvCh <- buf[:n]
	}()

	if err := s.Write([]byte("status\r")); err != nil {
		t.Fatalf("telnet Write: %v", err)
	}
	if got := string(<-recvCh); got != "status\n" {
		t.Fatalf("telnet wire bytes got %q, want %q", got, "status\n")
	}
}

func TestTCPSession_LFNewlineMode(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	s := NewTCPSession("tcp-lf")
	s.conn = clientConn
	s.newlineMode = "lf"
	s.localEcho = true

	var echoed bytes.Buffer
	s.SetOnDataCallback(func(b []byte) {
		echoed.Write(b)
	})

	recvCh := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 64)
		_ = serverConn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _ := serverConn.Read(buf)
		recvCh <- buf[:n]
	}()

	if err := s.Write([]byte("ping\r")); err != nil {
		t.Fatalf("tcp Write: %v", err)
	}
	if got := string(<-recvCh); got != "ping\n" {
		t.Fatalf("tcp wire bytes got %q, want %q", got, "ping\n")
	}
	if got := echoed.String(); got != "ping\r\n" {
		t.Fatalf("tcp local echo got %q, want %q", got, "ping\r\n")
	}
}
