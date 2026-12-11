package jdbcbridge

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// forward.go: proxy routing for JDBC connections. When a proxy is configured
// (no SSH tunnel), a local listener accepts connections and dials the real
// target through the proxy dial hook, so the JVM connects to 127.0.0.1 and
// needs no proxy code of its own.

// routeThroughForward starts the per-connection forward listener and rewrites
// the first host:port occurrence in the JDBC URL to the local listener. The
// rewrite works for placeholder-substituted URLs and for URLs that carry the
// host:port literally.
func routeThroughForward(cfg *Config, dial DialFunc) (string, func(), error) {
	target := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	local := ln.Addr().String()
	rewritten, ok := rewriteHostPort(cfg.URL, target, local)
	if !ok {
		ln.Close()
		return "", nil, fmt.Errorf(
			"JDBC URL does not contain %s: use {host}/{port} placeholders in the URL so tunnel/proxy can route it", target)
	}
	go acceptLoop(ln, target, dial)
	return rewritten, func() { _ = ln.Close() }, nil
}

// rewriteHostPort replaces the first literal host:port occurrence. The first
// occurrence is the connect target in virtually every JDBC URL shape
// (jdbc:mysql://host:port/db, jdbc:dm://host:port, ...).
func rewriteHostPort(u, target, local string) (string, bool) {
	if !strings.Contains(u, target) {
		return u, false
	}
	return strings.Replace(u, target, local, 1), true
}

// acceptLoop accepts JVM connections on the forward listener and tunnels each
// one through the proxy. Listener close ends the loop.
func acceptLoop(ln net.Listener, target string, dial DialFunc) {
	for {
		localConn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleForwardConn(localConn, target, dial)
	}
}

// handleForwardConn dials the target through the proxy (30s connect budget)
// and pipes bytes both ways until either side closes.
func handleForwardConn(localConn net.Conn, target string, dial DialFunc) {
	defer localConn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	remote, err := dial(ctx, "tcp", target)
	if err != nil {
		return
	}
	defer remote.Close()
	pipeBoth(remote, localConn)
}

// pipeBoth copies in both directions until either side errors/closes.
func pipeBoth(a, b net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(a, b)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(b, a)
		done <- struct{}{}
	}()
	<-done
	// A past deadline on one side breaks the other io.Copy promptly.
	past := time.Now().Add(-time.Hour)
	_ = a.SetDeadline(past)
	_ = b.SetDeadline(past)
}
