package session

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"

	"encoding/binary"
	"encoding/hex"
	"fmt"
	"github.com/gorilla/websocket"
	utls "github.com/refraction-networking/utls"
	"github.com/ys-ll/uniterm/backend/log"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// DefaultRDPPort is used when a connection config omits the RDP port.
const DefaultRDPPort = 3389

// tlsProbeTimeout bounds each TLS handshake attempt against the RDP server.
// A reachable server answers the ClientHello within an RTT, so a silent
// server is detected quickly and the version fallback moves on instead of
// sitting out the full connection deadline.
const tlsProbeTimeout = time.Second

// IronRDPSession runs the local TCP→WebSocket proxy for the IronRDP WASM
// client. The RDP protocol itself runs entirely in the webview (WASM);
// Connect's job is: fail-fast reachability check → start the proxy → report
// connected with the proxy URL, mirroring the VNC/SPICE contract where
// CreateSession returns synchronously with ProxyAddr.
type RDPSession struct {
	baseSession
	proxy      *RDPProxy
	proxyAddr  string
	lastError  string
	onRedirect func(RDPRedirectEvent)
}

func (s *RDPSession) SetOnRedirect(fn func(RDPRedirectEvent)) {
	s.mu.Lock()
	s.onRedirect = fn
	if s.proxy != nil {
		s.proxy.SetOnRedirect(fn)
	}
	s.mu.Unlock()
}

func NewRDPSession(id string) *RDPSession {
	return &RDPSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "rdp",
			status:      StatusDisconnected,
		},
	}
}

func (s *RDPSession) Connect(config ConnectionConfig) error {
	s.setStatus(StatusConnecting)

	port := config.Port
	if port <= 0 {
		port = DefaultRDPPort
	}
	target := net.JoinHostPort(config.Host, strconv.Itoa(port))
	destination := target
	if config.TunnelTargetHost != "" {
		tunnelPort := config.TunnelTargetPort
		if tunnelPort <= 0 {
			tunnelPort = port
		}
		destination = net.JoinHostPort(config.TunnelTargetHost, strconv.Itoa(tunnelPort))
	}

	s.title = fmt.Sprintf("%s (RDP)", config.Host)

	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("rdp token: %w", err)
	}

	proxy := NewRDPProxy(target, config.Proxy, hex.EncodeToString(token), RDPOptions{
		SessionID:     s.id,
		EnableCredSSP: config.SecurityOffersCredSSP(),
		AdminSession:  config.RdpAdminSession,
		Destination:   destination,
	})
	proxy.SetOnError(func(err error) {
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		s.setStatus(StatusError)
	})
	proxy.SetOnUpstreamClosed(func() {
		// The RDP server dropped the tunnel mid-session.
		if s.Status() == StatusConnected {
			s.setStatus(StatusDisconnected)
		}
	})
	s.mu.RLock()
	onRedirect := s.onRedirect
	s.mu.RUnlock()
	if onRedirect != nil {
		proxy.SetOnRedirect(onRedirect)
	}
	url, err := proxy.Start()
	if err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("rdp proxy start: %w", err)
	}
	s.proxy = proxy
	s.proxyAddr = url

	// Proxy is up; the actual RDP handshake happens between the WASM client
	// and the server through it.
	s.setStatus(StatusConnected)
	return nil
}

func (s *RDPSession) Disconnect() error {
	if s.proxy != nil {
		s.proxy.Stop()
		s.proxy = nil
	}
	s.setStatus(StatusDisconnected)
	return nil
}

func (s *RDPSession) IsConnected() bool {
	return s.Status() == StatusConnected
}

// Resize is handled client-side via the display control channel; the backend
// has no terminal-size concept here.
func (s *RDPSession) Resize(cols, rows int) error { return nil }

// Write is a no-op: RDP data flows over the proxy's WebSocket.
func (s *RDPSession) Write(data []byte) error { return nil }

func (s *RDPSession) ProxyAddr() string { return s.proxyAddr }

func (s *RDPSession) LastError() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastError
}

// IronRDPProxy bridges WebSocket (the IronRDP WASM client in the webview) to
// TCP (the RDP server), dialing through the connection's proxy when set.
//
// The WASM client speaks the RDCleanPath handshake (the Devolutions gateway
// protocol used by ironrdp-web): its first WebSocket message is a DER-encoded
// RDCleanPathPdu wrapping the client's X.224 ConnectionRequest. The proxy
// dials the RDP server, forwards the X.224 request, reads the X.224 response,
// terminates TLS to the server and returns its certificate chain in a
// DER-encoded Response PDU. CredSSP runs in WASM, bound to that certificate.
//
// One instance per ironrdp session, bound to 127.0.0.1 on a random port and
// serving a single random path — both are part of the local-only guard: the
// webview's scripts can reach it, but nothing else on the machine can guess
// the endpoint while the session lives. The listener is closed with the
// session.
type RDPProxy struct {
	listener         net.Listener
	target           string // host:port used to dial upstream, post-tunnel rewrite
	destination      string // client-visible host:port before the tunnel rewrite
	upstream         *SocksProxy
	authToken        string
	stopCh           chan struct{}
	stopOnce         sync.Once
	wg               sync.WaitGroup
	mu               sync.Mutex
	wsConn           *websocket.Conn
	tcpConn          net.Conn
	onUpstreamClosed func() // fired when the RDP server drops the tunnel
	onError          func(error)
	onRedirect       func(RDPRedirectEvent)
	redirectCount    int
	pendingRedirect  *rdpPendingRedirect
	ctx              context.Context
	cancel           context.CancelFunc
	options          RDPOptions
}

type rdpPendingRedirect struct {
	target       string
	routingToken []byte
	sessionID    uint32
	hasSessionID bool
	targetCert   []byte
	hop          int
}

type RDPOptions struct {
	SessionID     string // diagnostic correlation with frontend logs; never the proxy token
	EnableCredSSP bool
	AdminSession  bool
	// Destination is the RDP target the WASM client puts in RDCleanPath.
	// It differs from target when an SSH jump-host tunnel rewrote the dial
	// address to 127.0.0.1:localPort.
	Destination string
}

func NewRDPProxy(target string, upstream *SocksProxy, authToken string, options RDPOptions) *RDPProxy {
	destination := options.Destination
	if destination == "" {
		destination = target
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &RDPProxy{
		target:      target,
		destination: destination,
		upstream:    upstream,
		authToken:   authToken,
		stopCh:      make(chan struct{}),
		options:     options,
		ctx:         ctx,
		cancel:      cancel,
	}
}

func (p *RDPProxy) SetOnError(fn func(error)) {
	p.mu.Lock()
	p.onError = fn
	p.mu.Unlock()
}

func (p *RDPProxy) SetOnRedirect(fn func(RDPRedirectEvent)) {
	p.mu.Lock()
	p.onRedirect = fn
	p.mu.Unlock()
}

// SetOnUpstreamClosed registers the callback fired when the RDP server side
// of the tunnel closes, so the session can report StatusDisconnected.
func (p *RDPProxy) SetOnUpstreamClosed(fn func()) {
	p.mu.Lock()
	p.onUpstreamClosed = fn
	p.mu.Unlock()
}

// Start begins listening on a random local port under a random path and
// returns the full WebSocket URL including the token path.
func (p *RDPProxy) Start() (string, error) {
	if p.authToken == "" {
		return "", fmt.Errorf("rdp proxy: empty auth token")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("rdp proxy listen: %w", err)
	}
	p.mu.Lock()
	if p.ctx.Err() != nil {
		p.mu.Unlock()
		ln.Close()
		return "", fmt.Errorf("rdp proxy stopped")
	}
	p.listener = ln
	p.wg.Add(1)
	p.mu.Unlock()

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Only the exact token path upgrades; every other path is a 404.
		if r.URL.Path != "/"+p.authToken {
			http.NotFound(w, r)
			return
		}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Writef("[RDPProxy] WebSocket upgrade failed: %v", err)
			return
		}
		p.handleWebSocket(ws)
	})
	// Also reachable through the server build's /api/web mount: the gateway
	// resolves the internal listener below via the lookup endpoint and
	// relays the upgrade here (the asset server itself cannot upgrade).
	addr := ln.Addr().(*net.TCPAddr)
	registerSessionProxyHandler(p.authToken, mux, addr.String())

	go func() {
		defer p.wg.Done()
		_ = http.Serve(ln, mux)
	}()

	return sessionProxyAddress(p.authToken, fmt.Sprintf("ws://127.0.0.1:%d/%s", addr.Port, p.authToken)), nil
}

func (p *RDPProxy) handleWebSocket(ws *websocket.Conn) {
	p.mu.Lock()
	if p.ctx.Err() != nil {
		p.mu.Unlock()
		ws.Close()
		return
	}
	if p.wsConn != nil {
		p.mu.Unlock()
		log.Writef("[RDPProxy] Rejecting additional WebSocket connection")
		ws.Close()
		return
	}
	p.wsConn = ws
	p.wg.Add(1)
	p.mu.Unlock()
	defer p.wg.Done()
	ctx, cancel := context.WithCancel(p.ctx)
	defer cancel()
	var failed sync.Once
	reportError := func(err error) {
		if ctx.Err() != nil {
			return
		}
		failed.Do(func() {
			p.mu.Lock()
			fn := p.onError
			p.mu.Unlock()
			if fn != nil {
				fn(err)
			}
		})
	}

	defer func() {
		ws.Close()
		p.mu.Lock()
		if p.wsConn == ws {
			p.wsConn = nil
			p.tcpConn = nil
		}
		p.mu.Unlock()
	}()

	select {
	case <-p.stopCh:
		ws.Close()
		return
	default:
	}

	// First WebSocket message: DER-encoded RDCleanPath Request carrying the
	// client's X.224 ConnectionRequest (TPKT-framed, forwarded verbatim).
	_, reqDER, err := ws.ReadMessage()
	if err != nil {
		log.Writef("[RDPProxy] WebSocket read (rdcleanpath request) failed: %v", err)
		ws.Close()
		return
	}
	dest, proxyAuth, x224Req, err := decodeRDCleanPathRequest(reqDER)
	if err != nil {
		log.Writef("[RDPProxy] Invalid RDCleanPath request: %v", err)
		_ = p.writeRDCleanPathErr(ws, "invalid request PDU")
		ws.Close()
		return
	}
	if proxyAuth != p.authToken {
		log.Writef("[RDPProxy] RDCleanPath proxy_auth token mismatch")
		_ = p.writeRDCleanPathErr(ws, "authentication failed")
		ws.Close()
		return
	}
	if !p.acceptsDestination(dest) {
		// The session is pinned to one target; refuse anything else. The
		// client sends its builder destination (bare host), the proxy
		// destination carries the port — both spellings are accepted.
		log.Writef("[RDPProxy] RDCleanPath destination %q does not match session target %q", dest, p.destination)
		_ = p.writeRDCleanPathErr(ws, "destination mismatch")
		ws.Close()
		return
	}
	// Consume any pending server redirection target/routing token prepared by
	// the previous leg so this WebSocket connects to the redirected endpoint.
	p.mu.Lock()
	activeRedirect := p.pendingRedirect
	p.pendingRedirect = nil
	p.mu.Unlock()

	dialTarget := p.target
	cacheKey := p.destination
	if activeRedirect != nil {
		dialTarget = activeRedirect.target
		cacheKey = activeRedirect.target
		if len(activeRedirect.routingToken) > 0 {
			x224Req, err = injectX224RoutingToken(x224Req, activeRedirect.routingToken)
			if err != nil {
				reportError(fmt.Errorf("RDP redirection routing token error: %w", err))
				log.Writef("[RDPProxy] Failed to inject X.224 routing token: %v", err)
				_ = p.writeRDCleanPathErr(ws, "routing token error")
				ws.Close()
				return
			}
		}
	}

	// Honor the connection setting; never silently downgrade an enabled NLA
	// request. Older servers can still be used with CredSSP explicitly off.
	if !p.options.EnableCredSSP {
		rewriteX224SslOnly(x224Req)
	}

	// In the RDCleanPath flow the WASM client never does TLS itself — the
	// gateway role owns the TLS leg to the RDP server (the client's CredSSP
	// TSRequest records travel raw through the tunnel, bound to the server
	// public key delivered out-of-band in the Response). The proxy therefore
	// dials, replays the client's X.224 request, terminates TLS to the server
	// and relays the decrypted plaintext.
	upstreamConn, selected, certChain, x224Resp, err := establishUpstream(ctx, dialTarget, cacheKey, p.upstream, x224Req)
	if err != nil {
		reportError(err)
		log.Writef("[RDPProxy] Upstream establishment failed: %v", err)
		_ = p.writeRDCleanPathErr(ws, err.Error())
		ws.Close()
		return
	}
	defer closeUpstreamImmediate(upstreamConn)
	if selected == x224ProtoFailure {
		_ = p.writeRDCleanPathNegotiationErr(ws, x224Resp)
		if code, ok := parseX224FailureCode(x224Resp); ok {
			log.Writef("[RDPProxy] RDP negotiation failed (server sent NEG_FAILURE, code=%d)", code)
		} else {
			log.Writef("[RDPProxy] RDP negotiation failed (server sent NEG_FAILURE)")
		}
		ws.Close()
		return
	}
	if activeRedirect != nil && len(activeRedirect.targetCert) > 0 {
		if len(certChain) == 0 || !bytes.Equal(certChain[0], activeRedirect.targetCert) {
			reportError(errRDPRedirectCertVerify)
			log.Writef("[RDPProxy] Redirected server certificate mismatch on hop %d for %s", activeRedirect.hop, dialTarget)
			_ = p.writeRDCleanPathErr(ws, "redirected server certificate mismatch")
			ws.Close()
			return
		}
	}

	p.mu.Lock()
	if ctx.Err() != nil {
		p.mu.Unlock()
		closeUpstreamImmediate(upstreamConn)
		return
	}
	p.tcpConn = upstreamConn
	p.mu.Unlock()

	resp, err := encodeRDCleanPathResponse(x224Resp, certChain, p.destination)
	if err != nil {
		log.Writef("[RDPProxy] RDCleanPath response encode failed: %v", err)
		ws.Close()
		closeUpstreamImmediate(upstreamConn)
		return
	}
	if err := ws.WriteMessage(websocket.BinaryMessage, resp); err != nil {
		log.Writef("[RDPProxy] RDCleanPath response write failed: %v", err)
		ws.Close()
		closeUpstreamImmediate(upstreamConn)
		return
	}

	var relayWG sync.WaitGroup
	relayWG.Add(2)
	relayStarted := time.Now()
	var toServerBytes, toClientBytes int64
	var toServerMessages, toClientMessages int64
	var firstClose sync.Once
	logClose := func(operation string, err error) {
		firstClose.Do(func() {
			log.Writef("[RDPProxy] relay first close: session=%s operation=%s stopping=%t elapsed=%s error=%v",
				p.options.SessionID, operation, p.ctx.Err() != nil, time.Since(relayStarted).Round(time.Millisecond), err)
		})
	}
	log.Writef("[RDPProxy] relay started: session=%s selectedProtocol=0x%x", p.options.SessionID, selected)
	trace := func(direction string) *credSSPTrace {
		return &credSSPTrace{log: func(summary string) {
			log.Writef("[RDPProxy] CredSSP %s: session=%s elapsed=%s %s", direction, p.options.SessionID,
				time.Since(relayStarted).Round(time.Millisecond), summary)
		}}
	}
	clientTrace, serverTrace := trace("client -> server"), trace("server -> client")

	handshake := &rdpClientHandshake{
		adminSession:           p.options.AdminSession,
		redirectedSessionID:    func() uint32 { if activeRedirect != nil { return activeRedirect.sessionID }; return 0 }(),
		hasRedirectedSessionID: activeRedirect != nil && activeRedirect.hasSessionID,
	}
	var redirected bool
	var redirectMu sync.Mutex
	setRedirected := func() {
		redirectMu.Lock()
		redirected = true
		redirectMu.Unlock()
	}
	isRedirected := func() bool {
		redirectMu.Lock()
		defer redirectMu.Unlock()
		return redirected
	}

	go func() {
		defer relayWG.Done()
		defer closeUpstreamImmediate(upstreamConn)
		defer cancel()
		for {
			select {
			case <-p.stopCh:
				logClose("local stop (client relay)", nil)
				return
			default:
			}
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				logClose("WebSocket read", err)
				log.Writef("[RDPProxy] WebSocket read error: %v", err)
				return
			}
			if msgType == websocket.BinaryMessage {
				clientTrace.feed(data)
				data, err = handshake.rewrite(data)
				if err != nil {
					logClose("client handshake", err)
					reportError(fmt.Errorf("RDP client handshake failed: %w", err))
					log.Writef("[RDPProxy] Client handshake failed: %v", err)
					return
				}
				if len(data) == 0 {
					continue
				}
				n, err := upstreamConn.Write(data)
				toServerBytes += int64(n)
				toServerMessages++
				if err != nil {
					logClose("TCP write", err)
					reportError(fmt.Errorf("RDP server write failed: %w", err))
					log.Writef("[RDPProxy] TCP write error: %v", err)
					return
				}
			}
		}
	}()

	go func() {
		defer relayWG.Done()
		defer func() {
			ws.Close()
			if isRedirected() {
				return
			}
			// The RDP server dropped the tunnel (or we are stopping). The
			// stop path reports Disconnected itself via Disconnect(); only
			// surface the unexpected close here.
			select {
			case <-p.stopCh:
			default:
				if fn := p.upstreamClosedCallback(); fn != nil {
					fn()
				}
			}
		}()
		buf := make([]byte, 32768)
		redirectFilter := &rdpServerRedirectFilter{standardSecurity: selected == x224ProtoRDP}
		for {
			select {
			case <-p.stopCh:
				logClose("local stop (server relay)", nil)
				return
			default:
			}
			n, err := upstreamConn.Read(buf)
			if n > 0 {
				toClientBytes += int64(n)
				toClientMessages++
				forward, redirInfo, redirErr := redirectFilter.feed(buf[:n])
				if len(forward) > 0 {
					serverTrace.feed(forward)
					if writeErr := ws.WriteMessage(websocket.BinaryMessage, forward); writeErr != nil {
						logClose("WebSocket write", writeErr)
						log.Writef("[RDPProxy] WebSocket write error: %v", writeErr)
						return
					}
				}
				if redirErr != nil {
					logClose("server redirection decode", redirErr)
					reportError(fmt.Errorf("RDP server redirection failed: %w", redirErr))
					log.Writef("[RDPProxy] Server redirection decode failed: session=%s error=%v", p.options.SessionID, redirErr)
					closeUpstreamImmediate(upstreamConn)
					return
				}
				if redirInfo != nil {
					if redirInfo.NoRedirect {
						logClose("server redirection LB_NOREDIRECT", errRDPRedirectNoRedirect)
						reportError(errRDPRedirectNoRedirect)
						log.Writef("[RDPProxy] Server sent LB_NOREDIRECT: session=%s", p.options.SessionID)
						closeUpstreamImmediate(upstreamConn)
						return
					}
					p.mu.Lock()
					p.redirectCount++
					hop := p.redirectCount
					onRedirect := p.onRedirect
					if hop > maxRDPRedirectHops {
						p.mu.Unlock()
						logClose("server redirection hop limit", errRDPRedirectHopLimit)
						reportError(errRDPRedirectHopLimit)
						log.Writef("[RDPProxy] Server redirection hop limit exceeded (%d): session=%s", hop, p.options.SessionID)
						closeUpstreamImmediate(upstreamConn)
						return
					}
					nextTarget := resolveRedirectTarget(dialTarget, redirInfo.TargetHost())
					if p.target != p.destination && (redirInfo.TargetHost() == "" || nextTarget == p.destination) {
						nextTarget = p.target
					}
					p.pendingRedirect = &rdpPendingRedirect{
						target:       nextTarget,
						routingToken: redirInfo.LoadBalanceInfo,
						sessionID:    redirInfo.SessionID,
						hasSessionID: redirInfo.SessionID != 0,
						targetCert:   redirInfo.TargetCertificate,
						hop:          hop,
					}
					// Release the single-WS slot before notifying the frontend so
					// the redirected reconnect is accepted immediately.
					if p.wsConn == ws {
						p.wsConn = nil
					}
					p.mu.Unlock()

					setRedirected()
					logClose("server redirection", nil)
					log.Writef("[RDPProxy] server redirection intercepted: session=%s hop=%d target=%s hasToken=%t hasCreds=%t hasCert=%t",
						p.options.SessionID, hop, nextTarget,
						len(redirInfo.LoadBalanceInfo) > 0,
						redirInfo.HasUsername || redirInfo.HasPassword || redirInfo.HasDomain,
						len(redirInfo.TargetCertificate) > 0)
					if onRedirect != nil {
						onRedirect(RDPRedirectEvent{
							SessionID:   p.options.SessionID,
							Hop:         hop,
							Target:      nextTarget,
							HasUsername: redirInfo.HasUsername,
							Username:    redirInfo.Username,
							HasDomain:   redirInfo.HasDomain,
							Domain:      redirInfo.Domain,
							HasPassword: redirInfo.HasPassword,
							Password:    redirInfo.Password,
						})
					} else {
						reportError(fmt.Errorf("RDP server requested redirection to %s", nextTarget))
					}
					closeUpstreamImmediate(upstreamConn)
					return
				}
			}
			if err != nil {
				logClose("TCP read", err)
				if err != io.EOF && !isRedirected() {
					reportError(fmt.Errorf("RDP server connection failed: %w", err))
				}
				log.Writef("[RDPProxy] TCP read error: %v", err)
				return
			}
		}
	}()
	relayWG.Wait()
	// Each counter has one writer; read only after both relays have stopped.
	// Counts include protocol traffic, not just graphics. No payload is logged.
	log.Writef("[RDPProxy] relay ended: session=%s elapsed=%s stopping=%t clientToServer=%dB/%dMessages serverToClient=%dB/%dReads",
		p.options.SessionID, time.Since(relayStarted).Round(time.Millisecond), p.ctx.Err() != nil,
		toServerBytes, toServerMessages, toClientBytes, toClientMessages)
}

func (p *RDPProxy) upstreamClosedCallback() func() {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.onUpstreamClosed
}

// acceptsDestination pins the RDCleanPath destination to the client-visible
// RDP target. An empty destination is allowed because the client omits it in
// some versions.
func (p *RDPProxy) acceptsDestination(dest string) bool {
	if dest == "" {
		return true
	}
	return dest == p.destination || dest == p.hostOnly()
}

// hostOnly strips the port from the destination for lenient destination checks.
func (p *RDPProxy) hostOnly() string {
	host, _, err := net.SplitHostPort(p.destination)
	if err != nil {
		return p.destination
	}
	return host
}

func (p *RDPProxy) writeRDCleanPathErr(ws *websocket.Conn, msg string) error {
	pdu := encodeRDCleanPathErr(rdcleanErrCodeGeneral)
	log.Writef("[RDPProxy] RDCleanPath error: %s", msg)
	return ws.WriteMessage(websocket.BinaryMessage, pdu)
}

func (p *RDPProxy) writeRDCleanPathNegotiationErr(ws *websocket.Conn, x224Resp []byte) error {
	pdu := encodeRDCleanPathNegotiationErr(x224Resp)
	return ws.WriteMessage(websocket.BinaryMessage, pdu)
}

// closeUpstreamImmediate closes the underlying raw TCP connection before
// calling conn.Close() so TLS wrappers (utls.UConn / tls.Conn) cannot stall
// inside closeNotify() (5s write deadline) when the remote RDP host is slow
// or half-open.
func closeUpstreamImmediate(conn net.Conn) {
	if conn == nil {
		return
	}
	if wrapped, ok := conn.(interface{ NetConn() net.Conn }); ok {
		if raw := wrapped.NetConn(); raw != nil {
			_ = raw.Close()
		}
	}
	_ = conn.Close()
}

// Stop closes all connections and waits for goroutines to exit (same close
// order as VNCProxy.Stop: connections first, then the listener before
// wg.Wait so a late accept cannot add waiters that never finish).
func (p *RDPProxy) Stop() {
	p.stopOnce.Do(func() {
		close(p.stopCh)
		p.cancel()
	})
	unregisterSessionProxyHandler(p.authToken)
	p.mu.Lock()
	ws := p.wsConn
	tcp := p.tcpConn
	ln := p.listener
	p.mu.Unlock()
	if ws != nil {
		_ = ws.Close()
	}
	closeUpstreamImmediate(tcp)
	if ln != nil {
		_ = ln.Close()
	}
	p.wg.Wait()
}

// rewriteX224SslOnly clears the HYBRID/HYBRID_EX bits in the negotiation
// request's NEG_REQ (always the last 8 bytes of the X.224 variable part),
// making the server select plain SSL so the client skips CredSSP entirely.
func rewriteX224SslOnly(pdu []byte) {
	if len(pdu) < 20 {
		return
	}
	li := int(pdu[4])
	if li < 7 {
		return
	}
	end := 5 + li // TPKT + LI + LI-counted bytes
	if end > len(pdu) || end < 8 {
		return
	}
	off := end - 8 // NEG_REQ: type(1) flags(1) len(2) protocols(4)
	if pdu[off] != 0x01 {
		return
	}
	proto := binary.LittleEndian.Uint32(pdu[off+4 : off+8])
	proto &^= x224ProtoHybrid | x224ProtoHybridEx
	binary.LittleEndian.PutUint32(pdu[off+4:], proto)
}

// TLS leg strategies, tried in order on a fresh connection each. The utls
// strategies mimic mstsc's ClientHello — see mstscClientHelloSpec — because
// Windows Server 2008-era Schannel both (a) requires TLS 1.2 for CredSSP and
// (b) RSTs Go's standard TLS 1.2 ClientHello (its signature_algorithms carry
// ed25519 and it offers encrypt-then-MAC, neither of which mstsc sends). The
// TLS 1.0-only variant is for middleboxes that RST a TLS 1.2 hello outright
// but accept a 1.0-only one; TLS 1.0-only servers need no separate strategy
// here, they simply pick TLS 1.0 from the full hello. The Go strategy stays
// as a last-ditch fallback for stacks that reject even the mstsc-shaped
// hello; a stack that did would also refuse real mstsc, so it is expected to
// stay unused.
const (
	tlsStrategyUtls12 = "utls-mstsc-tls12"
	tlsStrategyUtls10 = "utls-mstsc-tls10"
	tlsStrategyGo10   = "go-tls10"
)

var tlsStrategyOrder = []string{tlsStrategyUtls12, tlsStrategyUtls10, tlsStrategyGo10}

// tlsStrategyCache remembers, per real RDP target (host:port before any
// tunnel rewrite), the TLS strategy that last completed a handshake.
// Servers that reject a strategy would otherwise be re-probed (and re-stall)
// on every reconnect; with the cache the working strategy is tried first.
// Self-healing: a cached strategy that fails is dropped and probing resumes.
var (
	tlsStrategyCacheMu sync.Mutex
	tlsStrategyCache   = map[string]string{}
)

func cachedTLSStrategy(key string) (string, bool) {
	if key == "" {
		return "", false
	}
	tlsStrategyCacheMu.Lock()
	defer tlsStrategyCacheMu.Unlock()
	v, ok := tlsStrategyCache[key]
	return v, ok
}

func rememberTLSStrategy(key, strategy string) {
	if key == "" {
		return
	}
	tlsStrategyCacheMu.Lock()
	defer tlsStrategyCacheMu.Unlock()
	tlsStrategyCache[key] = strategy
}

func forgetTLSStrategy(key, strategy string) {
	if key == "" {
		return
	}
	tlsStrategyCacheMu.Lock()
	defer tlsStrategyCacheMu.Unlock()
	if tlsStrategyCache[key] == strategy {
		delete(tlsStrategyCache, key)
	}
}

// establishUpstream dials the RDP server, replays the client's X.224
// request (TPKT included), reads the Connection Confirm, and — when TLS was
// selected — terminates TLS to the server with the first strategy in
// tlsStrategyOrder that completes a handshake (mstsc-shaped TLS 1.2 first —
// see the strategy consts — then Go TLS 1.2, then Go TLS 1.0).
// cacheKey is the pre-tunnel target used for the strategy cache.
// Returns the plaintext-side stream to relay, the selected protocol, the
// server cert chain (nil for standard RDP security) and the x.224 confirm.
func establishUpstream(ctx context.Context, target, cacheKey string, upstream *SocksProxy, x224Req []byte) (net.Conn, uint32, [][]byte, []byte, error) {
	strategies := tlsStrategyOrder
	if known, ok := cachedTLSStrategy(cacheKey); ok {
		strategies = append([]string{known}, others(tlsStrategyOrder, known)...)
	}
	for i, strategy := range strategies {
		dialStart := time.Now()
		conn, err := dialFirstHopContext(ctx, target, upstream)
		dialDur := time.Since(dialStart).Round(time.Millisecond)
		if err != nil {
			log.Writef("[RDPProxy] dial %s failed after %s: %v", target, dialDur, err)
			return nil, 0, nil, nil, fmt.Errorf("cannot reach RDP server: %w", err)
		}
		stopClose := context.AfterFunc(ctx, func() { conn.Close() })
		defer stopClose()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write(x224Req); err != nil {
			conn.Close()
			return nil, 0, nil, nil, fmt.Errorf("RDP server write failed: %w", err)
		}
		resp, err := readTPKTPDU(conn, 5*time.Second)
		if err != nil {
			conn.Close()
			return nil, 0, nil, nil, fmt.Errorf("RDP server read failed: %w", err)
		}
		selected := parseX224SelectedProtocol(resp)
		if selected == x224ProtoFailure || selected == x224ProtoRDP {
			// Hand the confirm back verbatim: the caller relays a
			// NegotiationErr / plain tunnel respectively.
			_ = conn.SetDeadline(time.Time{})
			return conn, selected, nil, resp, nil
		}

		_ = conn.SetDeadline(time.Now().Add(tlsProbeTimeout))
		tlsStart := time.Now()
		tlsConn, chain, err := handshakeTLSLeg(strategy, conn, targetHostOf(target))
		if err != nil {
			forgetTLSStrategy(cacheKey, strategy)
			log.Writef("[RDPProxy] TLS handshake to %s failed after %s (strategy=%s): %v",
				target, time.Since(tlsStart).Round(time.Millisecond), strategy, err)
			conn.Close()
			if i == len(strategies)-1 {
				return nil, 0, nil, nil, fmt.Errorf("TLS to RDP server failed: %w", err)
			}
			continue
		}
		rememberTLSStrategy(cacheKey, strategy)
		_ = conn.SetDeadline(time.Time{})
		if len(chain) == 0 {
			conn.Close()
			tlsConn.Close()
			return nil, 0, nil, nil, fmt.Errorf("no server certificate presented")
		}
		return tlsConn, selected, chain, resp, nil
	}
	return nil, 0, nil, nil, fmt.Errorf("TLS to RDP server failed: exhausted retry attempts")
}

// others returns every element of order except except, preserving order.
func others(order []string, except string) []string {
	out := make([]string, 0, len(order))
	for _, s := range order {
		if s != except {
			out = append(out, s)
		}
	}
	return out
}

// targetHostOf strips the port from a host:port target for SNI purposes,
// falling back to the raw target when it carries no port.
func targetHostOf(target string) string {
	if h, _, err := net.SplitHostPort(target); err == nil && h != "" {
		return h
	}
	return target
}

// handshakeTLSLeg runs one TLS strategy against conn and returns the ready
// connection plus the server certificate chain as raw DER. Successes are
// logged with the negotiated version and cipher — the version is the server's
// choice, and a CredSSP leg landing on TLS 1.0/1.1 is the first thing to
// check when a hardened server tears the session down mid-authentication.
func handshakeTLSLeg(strategy string, conn net.Conn, host string) (net.Conn, [][]byte, error) {
	switch strategy {
	case tlsStrategyUtls12, tlsStrategyUtls10:
		maxVersion := uint16(tls.VersionTLS12)
		if strategy == tlsStrategyUtls10 {
			maxVersion = uint16(tls.VersionTLS10)
		}
		u := utls.UClient(conn, &utls.Config{
			InsecureSkipVerify: true, //nolint:gosec // the proxy is local-only; the WASM client validates nothing here, CredSSP binds to the delivered public key
			ServerName:         host,
		}, utls.HelloCustom)
		if err := u.ApplyPreset(mstscClientHelloSpec(host, maxVersion)); err != nil {
			return nil, nil, err
		}
		if err := u.Handshake(); err != nil {
			return nil, nil, err
		}
		state := u.ConnectionState()
		chain := make([][]byte, 0, len(state.PeerCertificates))
		for _, c := range state.PeerCertificates {
			chain = append(chain, c.Raw)
		}
		logTLSLegOK(strategy, state.Version, state.CipherSuite, chain)
		return u, chain, nil
	case tlsStrategyGo10:
		maxVersion := uint16(tls.VersionTLS12)
		if strategy == tlsStrategyGo10 {
			maxVersion = uint16(tls.VersionTLS10)
		}
		tlsConn := tls.Client(conn, &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // the proxy is local-only; the WASM client validates nothing here, CredSSP binds to the delivered public key
			MinVersion:         tls.VersionTLS10,
			MaxVersion:         maxVersion,
		})
		if err := tlsConn.Handshake(); err != nil {
			return nil, nil, err
		}
		state := tlsConn.ConnectionState()
		chain := make([][]byte, 0, len(state.PeerCertificates))
		for _, c := range state.PeerCertificates {
			chain = append(chain, c.Raw)
		}
		logTLSLegOK(strategy, state.Version, state.CipherSuite, chain)
		return tlsConn, chain, nil
	}
	return nil, nil, fmt.Errorf("unknown TLS strategy %q", strategy)
}

// logTLSLegOK logs a completed server-side TLS leg with the negotiated
// version, cipher and the DER sizes of the delivered certificate chain — the
// version is the server's choice, and a CredSSP leg landing on TLS 1.0/1.1 is
// the first thing to check when a hardened server tears the session down
// mid-authentication. Chain sizes help distinguish which certificate the peer
// actually presented without shipping its bytes into the log.
func logTLSLegOK(strategy string, version uint16, cipher uint16, chain [][]byte) {
	sizes := make([]int, 0, len(chain))
	for _, c := range chain {
		sizes = append(sizes, len(c))
	}
	log.Writef("[RDPProxy] TLS leg OK: strategy=%s version=%s cipher=0x%04x certs=%d chainSizes=%v",
		strategy, tlsVersionName(version), cipher, len(chain), sizes)
}

// tlsVersionName renders a TLS version constant as a compact name.
func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionSSL30:
		return "SSL3.0"
	case tls.VersionTLS10:
		return "TLS1.0"
	case tls.VersionTLS11:
		return "TLS1.1"
	case tls.VersionTLS12:
		return "TLS1.2"
	case tls.VersionTLS13:
		return "TLS1.3"
	}
	return fmt.Sprintf("0x%04x", v)
}

// mstscClientHelloSpec builds a ClientHello that mirrors what mstsc sends:
// Schannel's TLS 1.2 cipher list (minus the SHA-384 suites, which utls
// cannot negotiate), supported_versions capped at maxVersion (1.2 normally,
// 1.0 for the TLS 1.0-only middlebox strategy), and no ed25519 or
// encrypt-then-MAC — the two things old Schannel servers RST on.
func mstscClientHelloSpec(host string, maxVersion uint16) *utls.ClientHelloSpec {
	var versions []uint16
	for _, v := range []uint16{utls.VersionTLS12, utls.VersionTLS11, utls.VersionTLS10} {
		if v <= maxVersion {
			versions = append(versions, v)
		}
	}
	suites := []uint16{
		0xC02C, 0xC02B, 0xC030, 0xC02F, 0xC023,
		0xC027, 0xC00A, 0xC009, 0xC014, 0xC013,
		0x009C, 0x003C, 0x0035, 0x002F,
	}
	// server_name_list: [u16 list length][name_type=0][u16 name length][name].
	// Built raw because mstsc sends the dialed address (even a literal IP) as
	// SNI, which utls' SNIExtension filters out.
	name := []byte(host)
	entry := append([]byte{0x00, byte(len(name) >> 8), byte(len(name))}, name...)
	sniRaw := append([]byte{byte(len(entry) >> 8), byte(len(entry))}, entry...)
	return &utls.ClientHelloSpec{
		CipherSuites: suites,
		Extensions: []utls.TLSExtension{
			&utls.GenericExtension{Id: 0x0000, Data: sniRaw},
			&utls.StatusRequestExtension{},
			&utls.SupportedVersionsExtension{Versions: versions},
			&utls.SignatureAlgorithmsExtension{SupportedSignatureAlgorithms: []utls.SignatureScheme{
				0x0804, 0x0805, 0x0806, 0x0401, 0x0501, 0x0201,
				0x0403, 0x0503, 0x0203, 0x0202, 0x0601, 0x0603,
			}},
			&utls.SupportedCurvesExtension{Curves: []utls.CurveID{
				utls.CurveX25519, utls.CurveP256, utls.CurveP384,
			}},
			&utls.SupportedPointsExtension{SupportedPoints: []byte{0}},
			&utls.ExtendedMasterSecretExtension{},
			&utls.RenegotiationInfoExtension{Renegotiation: utls.RenegotiateOnceAsClient},
		},
	}
}

// --- X.224 helpers -----------------------------------------------------------

const (
	x224ProtoRDP      uint32 = 0x00
	x224ProtoSSL      uint32 = 0x01
	x224ProtoHybrid   uint32 = 0x02
	x224ProtoHybridEx uint32 = 0x08
	x224ProtoFailure  uint32 = 0xFFFFFFFF // marker: NEG_FAILURE seen
)

// readTPKTPDU reads one TPKT-framed PDU from conn (4-byte TPKT header, then
// the payload of the length the header declares).
func readTPKTPDU(conn net.Conn, timeout time.Duration) ([]byte, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	var hdr [4]byte
	if _, err := readFull(conn, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[0] != 3 {
		return nil, fmt.Errorf("bad TPKT version %d", hdr[0])
	}
	length := int(hdr[2])<<8 | int(hdr[3])
	if length < 7 || length > 65535 {
		return nil, fmt.Errorf("bad TPKT length %d", length)
	}
	pdu := make([]byte, length)
	copy(pdu, hdr[:])
	if _, err := readFull(conn, pdu[4:]); err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Time{})
	return pdu, nil
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// parseX224SelectedProtocol extracts selectedProtocol from an RDP negotiation
// response embedded in a TPKT-framed X.224 Connection Confirm. Returns
// x224ProtoRDP when no negotiation structure is present (classic X.224
// confirm = standard RDP security) and x224ProtoFailure on NEG_FAILURE.
func parseX224SelectedProtocol(tpktPDU []byte) uint32 {
	// [TPKT 4][LI 1][type 1][dst 2][src 2][class 1] then variable part.
	if len(tpktPDU) < 12 {
		return x224ProtoRDP
	}
	li := int(tpktPDU[4])
	if li < 7 {
		return x224ProtoRDP
	}
	end := 4 + 1 + li // TPKT + LI byte + LI-counted bytes
	if end > len(tpktPDU) {
		end = len(tpktPDU)
	}
	off := 11 // start of the variable part
	for off+2 <= end {
		vtype := tpktPDU[off]
		if vtype == 0x02 || vtype == 0x03 { // RDP_NEG_RSP / RDP_NEG_FAILURE
			if off+8 > end {
				return x224ProtoRDP
			}
			if vtype == 0x03 {
				return x224ProtoFailure
			}
			return binary.LittleEndian.Uint32(tpktPDU[off+4 : off+8])
		}
		off++
	}
	return x224ProtoRDP
}

// parseX224FailureCode extracts the failureCode field from a NEG_FAILURE
// Connection Confirm (TPKT-framed), for diagnostics logging.
func parseX224FailureCode(tpktPDU []byte) (uint32, bool) {
	// Same layout as parseX224SelectedProtocol: [TPKT 4][LI 1][type 1]
	// [dst 2][src 2][class 1], variable part holds RDP_NEG_FAILURE.
	if len(tpktPDU) < 12 {
		return 0, false
	}
	li := int(tpktPDU[4])
	if li < 7 {
		return 0, false
	}
	end := 4 + 1 + li
	if end > len(tpktPDU) {
		end = len(tpktPDU)
	}
	off := 11
	for off+8 <= end {
		if tpktPDU[off] == 0x03 { // RDP_NEG_FAILURE
			return binary.LittleEndian.Uint32(tpktPDU[off+4 : off+8]), true
		}
		off++
	}
	return 0, false
}

// --- RDCleanPath DER codec ---------------------------------------------------
//
// Schema (der crate, tag_mode EXPLICIT, all definite lengths):
//
//	RDCleanPathPdu ::= SEQUENCE {
//	  version             [0] INTEGER,
//	  error               [1] SEQUENCE {      -- RDCleanPathErr
//	                        error_code        [0] INTEGER,
//	                        http_status_code  [1] INTEGER OPTIONAL,
//	                        wsa_last_error    [2] INTEGER OPTIONAL,
//	                        tls_alert_code    [3] INTEGER OPTIONAL } OPTIONAL,
//	  destination         [2] UTF8String OPTIONAL,
//	  proxy_auth          [3] UTF8String OPTIONAL,
//	  server_auth         [4] UTF8String OPTIONAL,
//	  preconnection_blob  [5] UTF8String OPTIONAL,
//	  x224_connection_pdu [6] OCTET STRING OPTIONAL,
//	  server_cert_chain   [7] SEQUENCE OF OCTET STRING OPTIONAL,
//	  server_addr         [9] UTF8String OPTIONAL }
//
// Only the fields this proxy consumes are modeled; other tags are skipped on
// decode.

const rdcleanErrCodeGeneral uint16 = 1

// Mirrors ironrdp-rdcleanpath's NEGOTIATION_ERROR_CODE: the client only
// decodes a NegotiationErr (and surfaces the X.224 failure code) when the
// error field carries this code.
const rdcleanErrCodeNegotiation uint16 = 2

// rdcleanPathVersion mirrors ironrdp-rdcleanpath's VERSION_1 = BASE_VERSION+1
// (3389 + 1). detect() rejects any other value — this burned us once as a
// hardcoded 1, which the client reported as "detection failed (invalid PDU)".
const rdcleanPathVersion uint64 = 3389 + 1

// derTLV returns the tag byte and total length of the TLV starting at off.
func derTLV(buf []byte, off int) (byte, int, error) {
	if off+2 > len(buf) {
		return 0, 0, fmt.Errorf("der: truncated tag/length")
	}
	tag := buf[off]
	l := int(buf[off+1])
	hdr := 2
	if l&0x80 != 0 {
		n := l & 0x7f
		if n == 0 || n > 4 || off+2+n > len(buf) {
			return 0, 0, fmt.Errorf("der: unsupported length")
		}
		l = 0
		for i := 0; i < n; i++ {
			l = l<<8 | int(buf[off+2+i])
		}
		hdr = 2 + n
	}
	if off+hdr+l > len(buf) {
		return 0, 0, fmt.Errorf("der: truncated value")
	}
	return tag, hdr + l, nil
}

// derTLVBody returns the value bytes of the TLV starting at off.
func derTLVBody(buf []byte, off int) []byte {
	hdr := 2
	if int(buf[off+1])&0x80 != 0 {
		hdr = 2 + int(buf[off+1])&0x7f
	}
	_, n, err := derTLV(buf, off)
	if err != nil {
		return nil
	}
	return buf[off+hdr : off+n]
}

func derEncodeTLV(tag byte, body []byte) []byte {
	if len(body) < 0x80 {
		return append([]byte{tag, byte(len(body))}, body...)
	}
	lenBytes := make([]byte, 0, 4)
	for v := len(body); v > 0; v >>= 8 {
		lenBytes = append([]byte{byte(v)}, lenBytes...)
	}
	out := []byte{tag, 0x80 | byte(len(lenBytes))}
	out = append(out, lenBytes...)
	return append(out, body...)
}

func derExplicit(tagNum int, innerTag byte, body []byte) []byte {
	return derEncodeTLV(byte(0xA0|tagNum), derEncodeTLV(innerTag, body))
}

func derIntegerBytes(v uint64) []byte {
	if v == 0 {
		return []byte{0}
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte(v)}, b...)
		v >>= 8
	}
	return b
}

// tsRequestStage names the CredSSP stage a TSRequest record represents, from
// the optional fields it carries: negoTokens [1] (NEGOTIATE / server
// CHALLENGE), pubKeyAuth [3] (AUTHENTICATE), authInfo [2] (credentials) or
// errorCode [4] (in-band error). Non-TSRequest or truncated input returns "".
func tsRequestStage(rec []byte) string {
	if len(rec) < 2 || rec[0] != 0x30 {
		return ""
	}
	if _, n, err := derTLV(rec, 0); err != nil || n != len(rec) {
		return ""
	}
	body := derTLVBody(rec, 0)
	if len(body) == 0 || body[0] != 0xA0 {
		// version [0] is mandatory; without it this is not a TSRequest
		return ""
	}
	var nego, authInfo, pubKey, errCode bool
	for off := 0; off < len(body); {
		tag, n, err := derTLV(body, off)
		if err != nil {
			return ""
		}
		switch tag {
		case 0xA1:
			nego = true
		case 0xA2:
			authInfo = true
		case 0xA3:
			pubKey = true
		case 0xA4:
			errCode = true
		}
		off += n
	}
	switch {
	case errCode:
		return "ERROR_CODE"
	case authInfo:
		return "AUTH_INFO"
	case pubKey:
		return "AUTHENTICATE"
	case nego:
		return "NEGOTIATE"
	}
	// A TSRequest carrying only the mandatory version [0] is the initial
	// handshake message; the server's reply to it is the first thing to
	// compare between a working and a failing CredSSP session.
	return "VERSION_ONLY"
}

// credSSPHexDump renders a CredSSP record as full lowercase hex so failing
// and working sessions can be compared byte for byte from the log alone.
// No truncation: the diagnostic snapshot must not hide any bytes.
func credSSPHexDump(rec []byte) string {
	return hex.EncodeToString(rec)
}

// decodeRDCleanPathRequest parses a DER RDCleanPathPdu and returns the
// Request fields the proxy consumes.
func decodeRDCleanPathRequest(der []byte) (destination, proxyAuth string, x224 []byte, err error) {
	tag, _, err := derTLV(der, 0)
	if err != nil {
		return "", "", nil, fmt.Errorf("outer: %w", err)
	}
	if tag != 0x30 {
		return "", "", nil, fmt.Errorf("outer tag 0x%x, want SEQUENCE", tag)
	}
	body := derTLVBody(der, 0)
	off := 0
	for off < len(body) {
		fieldTag, n, err := derTLV(body, off)
		if err != nil {
			return "", "", nil, err
		}
		if fieldTag&0xA0 == 0xA0 {
			// Unwrap the explicit context tag, then take the inner
			// element's value (skip its tag/length header).
			wrapped := derTLVBody(body, off)
			if len(wrapped) == 0 {
				off += n
				continue
			}
			inner := derTLVBody(wrapped, 0)
			switch fieldTag & 0x1f {
			case 2: // destination
				destination = string(inner)
			case 3: // proxy_auth
				proxyAuth = string(inner)
			case 6: // x224_connection_pdu
				x224 = inner
			}
		}
		off += n
	}
	if x224 == nil {
		return "", "", nil, fmt.Errorf("missing x224_connection_pdu")
	}
	return destination, proxyAuth, x224, nil
}

// encodeRDCleanPathResponse builds the Response PDU: version 1, the x.224
// confirm (TPKT included, forwarded verbatim), the server cert chain as DER
// certificates (empty for standard RDP security — the client ignores it in
// that mode) and the server address string.
func encodeRDCleanPathResponse(x224 []byte, certChain [][]byte, serverAddr string) ([]byte, error) {
	var fields []byte
	fields = append(fields, derExplicit(0, 0x02, derIntegerBytes(rdcleanPathVersion))...)
	fields = append(fields, derExplicit(6, 0x04, x224)...)

	chainBody := make([]byte, 0, 64)
	for _, cert := range certChain {
		chainBody = append(chainBody, derEncodeTLV(0x04, cert)...)
	}
	// [7] EXPLICIT wrapping the SEQUENCE OF OCTET STRING itself.
	fields = append(fields, derExplicit(7, 0x30, chainBody)...)
	fields = append(fields, derExplicit(9, 0x0C, []byte(serverAddr))...)
	return derEncodeTLV(0x30, fields), nil
}

// encodeRDCleanPathErr builds the GeneralErr PDU (error_code only; the
// human-readable reason stays in the proxy log).
func encodeRDCleanPathErr(code uint16) []byte {
	errSeq := derExplicit(0, 0x02, derIntegerBytes(uint64(code)))
	pdu := derEncodeTLV(0x30, append(
		derExplicit(0, 0x02, derIntegerBytes(rdcleanPathVersion)),
		derExplicit(1, 0x30, errSeq)...,
	))
	return pdu
}

// encodeRDCleanPathNegotiationErr builds a negotiation-error PDU carrying the
// server's raw X.224 confirm (a NEG_FAILURE), TPKT header included. The wasm
// client decodes it with X224::decode, which reads the TPKT framing first, so
// stripping it makes the client fail into the generic "RDCleanPath
// negotiation error" branch and lose the server's failure code (code=2 then
// no longer matches the frontend's standard-RDP-security fallback). The
// mandatory error field keeps the client in the NegotiationErr branch instead
// of "RDCleanPath is missing error field".
func encodeRDCleanPathNegotiationErr(x224Resp []byte) []byte {
	errSeq := derExplicit(0, 0x02, derIntegerBytes(uint64(rdcleanErrCodeNegotiation)))
	pdu := derEncodeTLV(0x30, append(append(
		derExplicit(0, 0x02, derIntegerBytes(rdcleanPathVersion)),
		derExplicit(1, 0x30, errSeq)...,
	), derExplicit(6, 0x04, x224Resp)...))
	return pdu
}

const channelOptionInitialized uint32 = 0x80000000

// clientGCCData points into a validated MCS Connect Initial envelope.
type clientGCCData struct {
	fieldsPrefix []byte
	blocks       []byte
	legacyLength bool
}

func parseClientGCC(packet []byte) *clientGCCData {
	if len(packet) < 11 || packet[0] != 3 || packet[1] != 0 ||
		int(binary.BigEndian.Uint16(packet[2:4])) != len(packet) ||
		!bytes.Equal(packet[4:9], []byte{2, 0xf0, 0x80, 0x7f, 0x65}) {
		return nil
	}
	// Connect Initial has a two-byte BER tag (7f 65). derTLV can parse the
	// remainder starting at the second tag byte, including the BER length.
	_, n, err := derTLV(packet, 8)
	if err != nil || 8+n != len(packet) {
		return nil
	}
	fields := derTLVBody(packet, 8)
	originalFields := fields
	for _, expected := range []byte{4, 4, 1, 0x30, 0x30, 0x30} {
		tag, n, err := derTLV(fields, 0)
		if err != nil || tag != expected {
			return nil
		}
		fields = fields[n:]
	}
	tag, n, err := derTLV(fields, 0)
	if err != nil || tag != 4 || n != len(fields) {
		return nil
	}
	gcc := derTLVBody(fields, 0)
	// T.124 object identifier followed by a PER-length ConferenceCreateRequest.
	if len(gcc) < 8 || !bytes.Equal(gcc[:7], []byte{0, 5, 0, 20, 124, 0, 1}) {
		return nil
	}
	conferenceLength, header := perLength(gcc[7:])
	if header == 0 {
		return nil
	}
	conference := gcc[7+header:]
	// Conference name "1", one H.221 non-standard user data block ("Duca").
	// This is the GCC envelope emitted by ironrdp-web. Unknown envelopes are
	// passed through instead of searching arbitrary packet bytes for CS_NET.
	prefix := []byte{0, 8, 0, 16, 0, 1, 0xc0, 0, 'D', 'u', 'c', 'a'}
	if len(conference) < len(prefix) || !bytes.Equal(conference[:len(prefix)], prefix) {
		return nil
	}
	blocks := perLengthBody(conference[len(prefix):])
	// IronRDP's connectPDU length excludes the nested user-data length
	// determinant. Validate both that encoding and the full-envelope length.
	if blocks == nil || (conferenceLength != len(conference) && conferenceLength != len(prefix)+len(blocks)) {
		return nil
	}
	return &clientGCCData{fieldsPrefix: originalFields[:len(originalFields)-len(fields)], blocks: blocks, legacyLength: conferenceLength != len(conference)}
}

// Return the CHANNEL_DEF array inside GCC CS_NET, aliasing the input packet.
func clientStaticChannelDefinitions(packet []byte) []byte {
	gcc := parseClientGCC(packet)
	if gcc == nil {
		return nil
	}
	blocks := gcc.blocks
	var definitions []byte
	for len(blocks) > 0 {
		if len(blocks) < 4 {
			return nil
		}
		kind := binary.LittleEndian.Uint16(blocks)
		length := int(binary.LittleEndian.Uint16(blocks[2:]))
		if length < 4 || length > len(blocks) {
			return nil
		}
		if kind == 0xc003 { // TS_UD_CS_NET
			if length < 8 || definitions != nil {
				return nil
			}
			count := binary.LittleEndian.Uint32(blocks[4:])
			if count > 31 || length != 8+int(count)*12 {
				return nil
			}
			definitions = blocks[8:length]
		}
		blocks = blocks[length:]
	}
	return definitions
}

// perLengthBody reads the one/two-byte aligned-PER length used by GCC.
func perLengthBody(data []byte) []byte {
	length, header := perLength(data)
	if header == 0 || header+length != len(data) {
		return nil
	}
	return data[header:]
}

func perLength(data []byte) (length, header int) {
	if len(data) == 0 {
		return 0, 0
	}
	header, length = 1, int(data[0])
	if length&0x80 != 0 {
		if len(data) < 2 {
			return 0, 0
		}
		header, length = 2, (length&0x7f)<<8|int(data[1])
	}
	return length, header
}

// initializeLegacyStaticChannels restores the flag Windows 2008 R2 and other
// older servers require to create a static channel. ironrdp-svc currently
// advertises compression options alone. Newer servers ignore INITIALIZED;
// older servers treat a channel without it as an uninitialized placeholder.
func initializeLegacyStaticChannels(packet []byte) int {
	definitions := clientStaticChannelDefinitions(packet)
	changed := 0
	for len(definitions) >= 12 {
		options := binary.LittleEndian.Uint32(definitions[8:12])
		if options&channelOptionInitialized == 0 {
			binary.LittleEndian.PutUint32(definitions[8:12], options|channelOptionInitialized)
			changed++
		}
		definitions = definitions[12:]
	}
	return changed
}

// The published WASM build has no administrator-session extension. Apply the
// standard TS_UD_CS_CLUSTER request in the proxy before sending MCS to the
// server. Session ID zero with REDIRECTED_SESSIONID_FIELD_VALID requests the
// administrative/console session, as mstsc /admin does.
func requestRDPAdminSession(packet []byte) ([]byte, error) {
	return applyRDPClusterSessionID(packet, 0)
}

// applyRDPClusterSessionID sets REDIRECTED_SESSIONID_FIELD_VALID and
// RedirectedSessionID in GCC TS_UD_CS_CLUSTER (used both for mstsc /admin
// with sessionID=0 and for MS-RDPBCGR §2.2.13 server redirection).
func applyRDPClusterSessionID(packet []byte, sessionID uint32) ([]byte, error) {
	gcc := parseClientGCC(packet)
	if gcc == nil {
		return nil, fmt.Errorf("invalid RDP MCS Connect Initial")
	}
	var cluster []byte
	for blocks := gcc.blocks; len(blocks) > 0; {
		if len(blocks) < 4 {
			return nil, fmt.Errorf("truncated RDP GCC header")
		}
		length := int(binary.LittleEndian.Uint16(blocks[2:]))
		if length < 4 || length > len(blocks) {
			return nil, fmt.Errorf("invalid RDP GCC block length")
		}
		if binary.LittleEndian.Uint16(blocks) == 0xc004 {
			if length != 12 || cluster != nil {
				return nil, fmt.Errorf("invalid RDP client cluster data")
			}
			cluster = blocks[:length]
		}
		blocks = blocks[length:]
	}
	if cluster != nil {
		binary.LittleEndian.PutUint32(cluster[4:], binary.LittleEndian.Uint32(cluster[4:])|lbRedirectionSupported|2)
		binary.LittleEndian.PutUint32(cluster[8:], sessionID)
		return packet, nil
	}
	newCluster := make([]byte, 12)
	binary.LittleEndian.PutUint16(newCluster[0:2], 0xc004)
	binary.LittleEndian.PutUint16(newCluster[2:4], 12)
	binary.LittleEndian.PutUint32(newCluster[4:8], lbRedirectionSupported|2)
	binary.LittleEndian.PutUint32(newCluster[8:12], sessionID)
	blocks := append(append([]byte{}, gcc.blocks...), newCluster...)
	// Both GCC PER length determinants are limited to fifteen bits.
	if len(blocks)+14 > 0x7fff {
		return nil, fmt.Errorf("RDP GCC data too large")
	}
	prefix := []byte{0, 8, 0, 16, 0, 1, 0xc0, 0, 'D', 'u', 'c', 'a'}
	conference := append(prefix, encodeRDPPERLength(len(blocks))...)
	conference = append(conference, blocks...)
	conferenceLength := len(conference)
	if gcc.legacyLength {
		conferenceLength = len(prefix) + len(blocks)
	}
	userData := []byte{0, 5, 0, 20, 124, 0, 1}
	userData = append(userData, encodeRDPPERLength(conferenceLength)...)
	userData = append(userData, conference...)
	fields := append(append([]byte{}, gcc.fieldsPrefix...), derEncodeTLV(4, userData)...)
	mcs := append([]byte{0x7f}, derEncodeTLV(0x65, fields)...)
	result := append([]byte{3, 0, 0, 0, 2, 0xf0, 0x80}, mcs...)
	if len(result) > 0xffff {
		return nil, fmt.Errorf("RDP MCS packet too large")
	}
	binary.BigEndian.PutUint16(result[2:], uint16(len(result)))
	return result, nil
}

func encodeRDPPERLength(length int) []byte {
	if length < 128 {
		return []byte{byte(length)}
	}
	return []byte{byte(length>>8) | 0x80, byte(length)}
}

// CredSSP TSRequest records precede MCS when NLA is negotiated. Leave them
// untouched, then buffer the first TPKT so fragmented WebSocket messages and
// later/coalesced RDP packets cannot interfere with GCC changes.
type rdpClientHandshake struct {
	adminSession           bool
	redirectedSessionID    uint32
	hasRedirectedSessionID bool
	done                   bool
	pending                []byte
}

func (h *rdpClientHandshake) rewrite(data []byte) ([]byte, error) {
	if h.done || len(data) == 0 {
		return data, nil
	}
	h.pending = append(h.pending, data...)
	var output []byte
	for len(h.pending) > 0 && h.pending[0] == 0x30 {
		// TSRequest is a DER SEQUENCE. Track its complete length so a token
		// fragment starting with 0x03 cannot be mistaken for an RDP TPKT.
		if len(h.pending) < 2 {
			return output, nil
		}
		length, header := int(h.pending[1]), 2
		if length&0x80 != 0 {
			count := length & 0x7f
			if count == 0 || count > 4 {
				return nil, fmt.Errorf("invalid CredSSP record length")
			}
			if len(h.pending) < 2+count {
				return output, nil
			}
			length, header = 0, 2+count
			for _, b := range h.pending[2:header] {
				length = length<<8 | int(b)
			}
		}
		if length < 0 || length > 8*1024*1024 {
			return nil, fmt.Errorf("CredSSP record too large")
		}
		if len(h.pending) < header+length {
			return output, nil
		}
		record := h.pending[:header+length]
		output = append(output, record...)
		h.pending = h.pending[header+length:]
	}
	if len(h.pending) == 0 {
		h.pending = nil
		return output, nil
	}
	if h.pending[0] != 3 {
		output = append(output, h.pending...)
		h.pending = nil
		return output, nil
	}
	if len(h.pending) < 4 {
		return output, nil
	}
	length := int(binary.BigEndian.Uint16(h.pending[2:4]))
	if h.pending[1] != 0 || length < 11 {
		return nil, fmt.Errorf("invalid RDP TPKT header")
	}
	if len(h.pending) < length {
		return output, nil
	}
	packet := h.pending[:length]
	initializeLegacyStaticChannels(packet)
	if h.hasRedirectedSessionID {
		var err error
		packet, err = applyRDPClusterSessionID(packet, h.redirectedSessionID)
		if err != nil {
			return nil, err
		}
	} else if h.adminSession {
		var err error
		packet, err = requestRDPAdminSession(packet)
		if err != nil {
			return nil, err
		}
	}
	output = append(output, packet...)
	output = append(output, h.pending[length:]...)
	h.pending = nil
	h.done = true
	return output, nil
}
