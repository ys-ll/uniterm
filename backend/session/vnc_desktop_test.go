package session

import (
	"github.com/gorilla/websocket"
	"io"
	"net"
	"net/url"
	"testing"
	"time"
)

func TestVNCDesktopGreeting(t *testing.T) {
	withServeSessionProxiesOverHTTP(t, false)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	p := NewVNCProxy(ln.Addr().String(), nil)
	addr, err := p.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	u, err := url.Parse(addr)
	if err != nil || u.Path == "" || u.Path == "/" {
		t.Fatal("missing private path")
	}
	dial := websocket.Dialer{HandshakeTimeout: time.Second}
	if invalid, response, _ := dial.Dial("ws://"+u.Host+"/", nil); invalid != nil {
		invalid.Close()
		t.Fatal("public path accepted")
	} else if response == nil || response.StatusCode != 404 {
		t.Fatal("expected 404")
	} else {
		response.Body.Close()
	}
	const banner = "RFB 003.008\n"
	done := make(chan bool, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- false
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		io.WriteString(conn, banner)
		data := make([]byte, len(banner))
		_, err = io.ReadFull(conn, data)
		done <- err == nil && string(data) == banner
	}()
	ws, _, err := dial.Dial(addr, nil)
	if err != nil {
		t.Fatal("failed upgrade")
	}
	defer ws.Close()
	ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	typ, data, err := ws.ReadMessage()
	if err != nil || typ != websocket.BinaryMessage || string(data) != banner {
		t.Fatal("missing RFB greeting")
	}
	if ws.WriteMessage(typ, data) != nil {
		t.Fatal("reply failed")
	}
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("invalid reply")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("reply timeout")
	}
}
