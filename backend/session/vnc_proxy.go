package session

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/ys-ll/uniterm/backend/log"
)

const vncHandshakeTimeout = 15 * time.Second

// VNCProxy bridges WebSocket (frontend noVNC) to TCP/TLS (VNC server).
// One instance per VNC session, bound to a random local port. When upstream
// is set the server-side dial goes through the configured SOCKS5/HTTP proxy.
//
// The proxy intercepts the RFB handshake to terminate VeNCrypt/TLS (which
// browser-side noVNC cannot do), enforce security/auth preferences, and
// report actionable diagnostics on dial/handshake failure.
type VNCProxy struct {
	listener      net.Listener
	target        string
	upstream      *SocksProxy
	handshakeOpts VNCHandshakeOptions
	// authToken scopes the proxy's path in server mode; also the registry
	// key for the /api/web dispatch.
	authToken string
	stopCh    chan struct{}
	stopOnce  sync.Once
	wg        sync.WaitGroup
	mu        sync.Mutex
	wsConn    *websocket.Conn
	tcpConn   net.Conn
	onError   func(string)
}

func NewVNCProxy(target string, upstream *SocksProxy, opts ...VNCHandshakeOptions) *VNCProxy {
	var hOpts VNCHandshakeOptions
	if len(opts) > 0 {
		hOpts = opts[0]
	} else {
		hOpts = VNCHandshakeOptions{AllowPassthrough: true}
	}
	return &VNCProxy{
		target:        target,
		upstream:      upstream,
		handshakeOpts: hOpts,
		stopCh:        make(chan struct{}),
	}
}

// SetOnError registers a callback invoked when TCP dialing or RFB security
// negotiation fails so the session layer can surface the exact reason to the UI.
func (p *VNCProxy) SetOnError(cb func(string)) {
	p.mu.Lock()
	p.onError = cb
	p.mu.Unlock()
}

func (p *VNCProxy) reportError(msg string) {
	select {
	case <-p.stopCh:
		return
	default:
	}
	p.mu.Lock()
	cb := p.onError
	p.mu.Unlock()
	if cb != nil {
		cb(msg)
	}
}

// closeWSWithReason sends a WebSocket close control frame with a UTF-8 safe
// reason (RFC 6455 limits close reasons to 123 bytes) and closes the socket.
func closeWSWithReason(ws *websocket.Conn, reason string) {
	const maxCloseReason = 120
	if len(reason) > maxCloseReason {
		// Trim at a valid UTF-8 rune boundary.
		cut := maxCloseReason
		for cut > 0 && !utf8.RuneStart(reason[cut]) {
			cut--
		}
		reason = reason[:cut]
	}
	_ = ws.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(4000, reason),
		time.Now().Add(time.Second),
	)
	_ = ws.Close()
}

// wsBinaryStream adapts a *websocket.Conn to io.ReadWriter for the short
// local RFB handshake with noVNC, preserving any extra bytes read from a
// coalesced binary frame via Remaining().
type wsBinaryStream struct {
	ws  *websocket.Conn
	buf []byte
}

func (s *wsBinaryStream) Read(p []byte) (int, error) {
	for len(s.buf) == 0 {
		msgType, data, err := s.ws.ReadMessage()
		if err != nil {
			return 0, err
		}
		if msgType != websocket.BinaryMessage {
			continue
		}
		s.buf = data
	}
	n := copy(p, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

func (s *wsBinaryStream) Write(p []byte) (int, error) {
	if err := s.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *wsBinaryStream) Remaining() []byte {
	rem := s.buf
	s.buf = nil
	return rem
}

// Start begins listening on a random local port and returns the WebSocket URL.
func (p *VNCProxy) Start() (string, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", fmt.Errorf("vnc proxy token: %w", err)
	}
	p.authToken = hex.EncodeToString(token[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("vnc proxy listen: %w", err)
	}
	p.listener = ln

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Writef("[VNCProxy] WebSocket upgrade failed: %v", err)
			return
		}
		p.handleWebSocket(ws)
	})
	// Also reachable through the server build's /api/web mount: the gateway
	// resolves the internal listener via the lookup endpoint and relays the
	// upgrade here (the asset server itself cannot upgrade).
	addr := ln.Addr().(*net.TCPAddr)
	registerSessionProxyHandler(p.authToken, mux, addr.String())

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		_ = http.Serve(ln, mux)
	}()

	log.Writef("[VNCProxy] Listening on ws://127.0.0.1:%d, target: %s", addr.Port, p.target)
	return sessionProxyAddress(p.authToken, fmt.Sprintf("ws://127.0.0.1:%d", addr.Port)), nil
}

func (p *VNCProxy) handleWebSocket(ws *websocket.Conn) {
	p.mu.Lock()
	if p.wsConn != nil {
		p.mu.Unlock()
		log.Writef("[VNCProxy] Rejecting additional WebSocket connection")
		ws.Close()
		return
	}
	p.wsConn = ws
	p.mu.Unlock()
	log.Writef("[VNCProxy] WebSocket client connected")

	// Clean up wsConn when this client disconnects so new clients can connect.
	defer func() {
		p.mu.Lock()
		if p.wsConn == ws {
			p.wsConn = nil
		}
		p.mu.Unlock()
	}()

	tcp, err := dialFirstHop(p.target, p.upstream)
	if err != nil {
		errMsg := fmt.Sprintf("TCP connect to %s failed: %v", p.target, err)
		log.Writef("[VNCProxy] %s", errMsg)
		p.reportError(errMsg)
		closeWSWithReason(ws, errMsg)
		return
	}
	log.Writef("[VNCProxy] TCP connection to %s established", p.target)

	p.mu.Lock()
	p.tcpConn = tcp
	p.mu.Unlock()

	// Perform upstream RFB handshake (with timeout) to handle VeNCrypt/TLS,
	// security policy enforcement, and structured diagnostics.
	_ = tcp.SetDeadline(time.Now().Add(vncHandshakeTimeout))
	hsRes, err := performVNCHandshake(tcp, p.handshakeOpts)
	if err != nil {
		errMsg := fmt.Sprintf("VNC handshake with %s failed: %v", p.target, err)
		log.Writef("[VNCProxy] %s", errMsg)
		_ = tcp.Close()
		p.reportError(errMsg)
		closeWSWithReason(ws, errMsg)
		return
	}
	remoteConn := hsRes.Conn
	_ = remoteConn.SetDeadline(time.Time{})

	p.mu.Lock()
	p.tcpConn = remoteConn
	p.mu.Unlock()

	log.Writef("[VNCProxy] Upstream handshake OK: %s (tls=%v, passthrough=%v)", hsRes.Summary, hsRes.TLS, hsRes.Passthrough)

	// Complete the local RFB handshake with noVNC over WebSocket.
	_ = ws.SetReadDeadline(time.Now().Add(vncHandshakeTimeout))
	stream := &wsBinaryStream{ws: ws}
	if err := runLocalNoVNCHandshake(stream, hsRes); err != nil {
		errMsg := fmt.Sprintf("Local VNC client handshake failed: %v", err)
		log.Writef("[VNCProxy] %s", errMsg)
		_ = remoteConn.Close()
		p.reportError(errMsg)
		closeWSWithReason(ws, errMsg)
		return
	}
	_ = ws.SetReadDeadline(time.Time{})

	if rem := stream.Remaining(); len(rem) > 0 {
		if _, err := remoteConn.Write(rem); err != nil {
			log.Writef("[VNCProxy] TCP write (pipelined) error: %v", err)
			_ = remoteConn.Close()
			_ = ws.Close()
			return
		}
	}

	// Check stopCh before adding to wg so Stop() cannot race wg.Wait() with wg.Add(2).
	select {
	case <-p.stopCh:
		_ = remoteConn.Close()
		_ = ws.Close()
		return
	default:
	}

	p.wg.Add(2)

	go func() {
		defer p.wg.Done()
		defer remoteConn.Close()
		for {
			select {
			case <-p.stopCh:
				return
			default:
			}
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				log.Writef("[VNCProxy] WebSocket read error: %v", err)
				return
			}
			if msgType == websocket.BinaryMessage {
				if _, err := remoteConn.Write(data); err != nil {
					log.Writef("[VNCProxy] Remote write error: %v", err)
					return
				}
			}
		}
	}()

	go func() {
		defer p.wg.Done()
		defer ws.Close()
		buf := make([]byte, 32768)
		for {
			select {
			case <-p.stopCh:
				return
			default:
			}
			n, err := remoteConn.Read(buf)
			if err != nil {
				log.Writef("[VNCProxy] Remote read error: %v", err)
				return
			}
			if err := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
				log.Writef("[VNCProxy] WebSocket write error: %v", err)
				return
			}
		}
	}()
}

// Stop closes all connections and waits for goroutines to exit.
func (p *VNCProxy) Stop() {
	p.stopOnce.Do(func() { close(p.stopCh) })
	unregisterSessionProxyHandler(p.authToken)
	p.mu.Lock()
	if p.wsConn != nil {
		p.wsConn.Close()
	}
	if p.tcpConn != nil {
		p.tcpConn.Close()
	}
	p.mu.Unlock()
	// Close the listener BEFORE wg.Wait() so handleWebSocket can exit
	// and add to the wait group cleanly — otherwise a new connection
	// accepted in the window between listener.Close() and wg.Wait()
	// adds goroutines that never reach Done (SESSION-04).
	if p.listener != nil {
		p.listener.Close()
	}
	p.wg.Wait()
}
