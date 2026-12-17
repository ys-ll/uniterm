// Package webproxy implements the loopback reverse proxy behind the embedded
// browser tabs (the "web" connection type). Each browser tab owns one Proxy:
// a reverse HTTP proxy bound to 127.0.0.1 on a random port that maps every
// path 1:1 onto the target origin, so relative URLs inside the page keep
// working while the page renders inside an iframe in the app UI.
//
// Why a proxy instead of pointing the iframe straight at the target? Most
// management interfaces send X-Frame-Options / CSP frame-ancestors and refuse
// to be framed; the proxy strips those headers (and rewrites the bits that
// would otherwise break under a different origin: cookies, redirects,
// Origin/Referer) so a plain iframe can render them. Outbound connections can
// egress through an SSH hop chain (see session.TunnelService.ExitDialer),
// which is what makes "SSH tunnel into the LAN, open the appliance's web UI"
// work end to end.
//
// Known phase-1 limitations (accepted, surfaced in the UI):
//   - One origin per proxy: absolute URLs pointing at a *different* host
//     (SSO redirects, CDNs) are not followed; those flows need "open in
//     system browser".
//   - Absolute same-origin URLs in HTML are rewritten to relative paths by
//     buffering text/html bodies up to maxRewriteBytes; larger pages and
//     URLs baked into compressed or non-HTML responses pass through
//     unrewritten.
package webproxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	applog "github.com/ys-ll/uniterm/backend/log"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxRewriteBytes caps how much of a text/html response is buffered for
// absolute-URL rewriting. Larger bodies stream through untouched.
const maxRewriteBytes = 8 << 20

// legacyTLSCipherSuites keeps the default TLS 1.2 suites and adds the static
// RSA key exchange suites that Go disables by default since 1.22. Explicitly
// listing them re-enables them without relying on GODEBUG=tlsrsakex=1.
var legacyTLSCipherSuites = []uint16{
	tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
	tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
	tls.TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA,
	tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA,
	tls.TLS_ECDHE_ECDSA_WITH_AES_256_CBC_SHA,
	tls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA,
	tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_RSA_WITH_AES_128_CBC_SHA,
	tls.TLS_RSA_WITH_AES_256_CBC_SHA,
}

// strippedHeaders are the anti-framing and isolation headers that would stop
// the page from rendering in the app's iframe, or that describe cross-origin
// relationships the proxy has rewritten away.
var strippedHeaders = []string{
	"X-Frame-Options",
	"Frame-Options",
	"Content-Security-Policy",
	"Content-Security-Policy-Report-Only",
	"Cross-Origin-Opener-Policy",
	"Cross-Origin-Embedder-Policy",
	"Cross-Origin-Resource-Policy",
	"Permissions-Policy",
	// Strict-Transport-Security must not reach the loopback origin: Chromium
	// stores it for 127.0.0.1 and then upgrades every later http://127.0.0.1:<port>
	// navigation to https, which our plain-HTTP listener cannot answer — the
	// frame ends in ERR_SSL_PROTOCOL_ERROR (observed with a BMC appliance that
	// sends a 1-year max-age).
	"Strict-Transport-Security",
}

// Options configures one Proxy.
type Options struct {
	// Target is the initial origin to proxy, e.g. "https://192.168.1.1".
	// A missing scheme defaults to https. The path (if any) is only the
	// entry point the caller should open first; all paths are proxied 1:1.
	Target string
	// InsecureTLS skips TLS verification of the target certificate.
	InsecureTLS bool
	// Dial, when set, replaces direct TCP dialing (SSH chain egress).
	Dial func(network, addr string) (net.Conn, error)
	// Cleanup releases the resources behind Dial (the SSH clients). Called
	// exactly once on Close.
	Cleanup func()
	// StorageJSON, when set, is a one-shot storage-handoff payload (JSON
	// {"local":{},"session":{}}) written into the popup's
	// localStorage/sessionStorage by a script injected into the FIRST HTML
	// response — synchronously in <head>, before any site script runs. Popup
	// tabs start on a fresh origin and appliance apps read their session from
	// localStorage, so the session keys captured from the source page must
	// land before viewer.min.js executes (a postMessage handoff loses that
	// race).
	StorageJSON string
}

// Proxy is one loopback reverse proxy instance. Create via Manager.
type Proxy struct {
	ID       string
	LocalURL string // https://127.0.0.1:<port>

	// dial is written once in newProxy before Serve starts and never
	// mutated afterwards, so no lock is needed to read it.
	dial func(network, addr string) (net.Conn, error)

	mu     sync.Mutex
	target *url.URL

	// Document-navigation history for the toolbar's back/forward buttons.
	// The iframe is cross-origin, so the frontend cannot observe in-frame
	// navigations — but the proxy sees every request, and page loads are
	// identifiable via Sec-Fetch-Dest. hist holds path?query entries with
	// histPos pointing at the current entry; redirects are not recorded so
	// "back" never lands on a bouncing intermediate URL.
	histMu  sync.Mutex
	hist    []string
	histPos int

	// One-shot storage handoff payload (JSON {local:{},session:{}}) injected
	// into the next HTML response. Popup tabs start on a fresh loopback
	// origin; the site's session keys must be in its localStorage BEFORE the
	// site's own scripts run — a postMessage handoff loses the race against
	// late body scripts (viewer.min.js captures sessionStorage at init).
	storageMu      sync.Mutex
	storagePayload string

	// pageSink receives each loaded document's <title> and its full URL (the
	// iframe is cross-origin, so the frontend can neither read the title nor
	// observe in-frame navigations directly). Guarded by pageMu: responses
	// arrive on transport goroutines while the sink is registered right after
	// Manager.Start.
	pageMu   sync.Mutex
	pageSink func(title, url string)

	srv     *http.Server
	ln      net.Listener
	cleanup func()
	stopped sync.Once
}

// Manager owns all running proxies keyed by id, mirroring the lifecycle shape
// of localsrv.Manager: Start hands out a Proxy, Stop tears it down, and the
// caller (the browser tab) is expected to Stop when it closes.
type Manager struct {
	mu      sync.Mutex
	proxies map[string]*Proxy
	counter int
}

func NewManager() *Manager {
	return &Manager{proxies: make(map[string]*Proxy)}
}

// Start creates and launches a new proxy for opts.
func (m *Manager) Start(opts Options) (*Proxy, error) {
	p, err := newProxy(opts)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counter++
	p.ID = fmt.Sprintf("webproxy-%d-%s", m.counter, randHex(6))
	m.proxies[p.ID] = p
	return p, nil
}

// Get returns the proxy with the given id.
func (m *Manager) Get(id string) (*Proxy, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.proxies[id]
	return p, ok
}

// Stop tears down the proxy with the given id. Returns false when no proxy
// with that id exists (already stopped).
func (m *Manager) Stop(id string) bool {
	m.mu.Lock()
	p, ok := m.proxies[id]
	if ok {
		delete(m.proxies, id)
	}
	m.mu.Unlock()
	if ok {
		p.close()
	}
	return ok
}

// StopAll tears down every proxy (app shutdown).
func (m *Manager) StopAll() {
	m.mu.Lock()
	all := make([]*Proxy, 0, len(m.proxies))
	for _, p := range m.proxies {
		all = append(all, p)
	}
	m.proxies = make(map[string]*Proxy)
	m.mu.Unlock()
	for _, p := range all {
		p.close()
	}
}

func newProxy(opts Options) (*Proxy, error) {
	tgt, err := normalizeTarget(opts.Target)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	p := &Proxy{
		target:  tgt,
		ln:      ln,
		cleanup: opts.Cleanup,
		dial:    opts.Dial,
	}

	// One-shot storage handoff for popup tabs (consumed by the first HTML
	// response — see Options.StorageJSON).
	p.storageMu.Lock()
	p.storagePayload = opts.StorageJSON
	p.storageMu.Unlock()

	tlsCfg := &tls.Config{
		InsecureSkipVerify: opts.InsecureTLS,
		// Old appliances often only offer static RSA key exchange, which Go
		// disables by default since 1.22. Listing the suites explicitly
		// re-enables them without leaning on GODEBUG.
		CipherSuites: legacyTLSCipherSuites,
	}
	tr := &http.Transport{
		TLSClientConfig: tlsCfg,
		// The custom Dial path speaks HTTP/1.1 upstream; fine for
		// management interfaces and keeps the dialer shape simple.
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if p.dial != nil {
				return p.dial(network, addr)
			}
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}
	rp := &httputil.ReverseProxy{
		Rewrite:        p.rewrite,
		Transport:      tr,
		ModifyResponse: p.modifyResponse,
		FlushInterval:  100 * time.Millisecond,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// Surface the underlying reason (dial refused/timeout/TLS/...) —
			// with an SSH egress the usual cause is that the exit host
			// itself cannot reach the target.
			applog.Writef("[webproxy %s] upstream error %s: %v", p.ID, r.URL, err)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			detail := html.EscapeString(err.Error())
			_, _ = io.WriteString(w, "<html><body style=\"font-family:sans-serif;color:#888;text-align:center;padding-top:4em\">502 &mdash; upstream unreachable<br><code style=\"font-size:0.8em\">"+detail+"</code></body></html>")
		},
	}
	p.srv = &http.Server{Handler: rp}
	// The loopback origin is served over HTTPS (same port answers both
	// schemes; the self-signed cert is SPKI-pinned in the browser args).
	// HTTPS matters: appliance frontends hardcode an https API base built
	// from window.location, and an http-origin page calling those https URLs
	// turns every API call into a CORS-blocked cross-origin request — the
	// BMC login observed dead for exactly this reason. Same origin, no CORS.
	p.LocalURL = "https://" + ln.Addr().String()
	go p.serve(ln)
	return p, nil
}

// currentStoragePayload reads the one-shot storage handoff payload without
// consuming it (consumption happens in injectPageScript, on the injection
// path only — payloads for responses that skip rewriting survive).
func (p *Proxy) currentStoragePayload() string {
	p.storageMu.Lock()
	defer p.storageMu.Unlock()
	return p.storagePayload
}

// serve accepts loopback connections and dispatches each to the HTTP server
// as plain HTTP or TLS depending on the first byte (0x16 = TLS ClientHello).
// Both protocols live on the same port: appliance frontends (BMC web UIs)
// hardcode an https scheme when building API URLs from window.location, so
// they navigate the frame to https://127.0.0.1:<port> — with a plain-HTTP
// listener the whole page died in ERR_SSL_PROTOCOL_ERROR and the request
// never even reached the proxy.
func (p *Proxy) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go p.dispatch(c)
	}
}

func (p *Proxy) dispatch(c net.Conn) {
	InitTLS() // lazy init: tests and direct Manager.Start users skip main.go
	br := bufio.NewReader(c)
	// conn must end up as *tls.Conn when TLS is used — http.Server only
	// performs the TLS handshake when the concrete type is *tls.Conn.
	var conn net.Conn = &bufferedConn{r: br, Conn: c}
	if head, err := br.Peek(1); err == nil && head[0] == 0x16 && tlsCert != nil {
		conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*tlsCert}})
	}
	_ = p.srv.Serve(&oneConnListener{conn: conn})
}

// bufferedConn replays bytes already consumed by the protocol Peek.
type bufferedConn struct {
	r *bufio.Reader
	net.Conn
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// oneConnListener feeds a single pre-established connection to http.Server.
type oneConnListener struct {
	conn net.Conn
	done bool
}

func (l *oneConnListener) Accept() (net.Conn, error) {
	if l.done {
		return nil, io.EOF
	}
	l.done = true
	return l.conn, nil
}

func (l *oneConnListener) Close() error { return nil }

func (l *oneConnListener) Addr() net.Addr { return l.conn.LocalAddr() }

// TLS support for the https://127.0.0.1:<port> connections described above.
// The certificate is generated once per process (self-signed, loopback-only
// SANs); the app feeds its SPKI hash to WebView2 via
// --ignore-certificate-errors-spki-list so the browser accepts it for the
// loopback origin only — no global certificate-error bypass.
var (
	tlsOnce    sync.Once
	tlsCert    *tls.Certificate
	tlsSPKIB64 string
)

// InitTLS prepares the loopback listener's self-signed certificate. Called
// once at app startup, before the WebView2 environment is created, so the
// SPKI hash can be passed as a browser argument.
func InitTLS() {
	tlsOnce.Do(func() {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return
		}
		tmpl := x509.Certificate{
			SerialNumber:          big.NewInt(time.Now().UnixNano()),
			Subject:               pkix.Name{CommonName: "127.0.0.1"},
			NotBefore:             time.Now().Add(-time.Hour),
			NotAfter:              time.Now().AddDate(10, 0, 0),
			KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
			ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			BasicConstraintsValid: true,
			IsCA:                  true,
			DNSNames:              []string{"localhost"},
			IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		}
		der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
		if err != nil {
			return
		}
		leaf, err := x509.ParseCertificate(der)
		if err != nil {
			return
		}
		tlsCert = &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
		sum := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
		tlsSPKIB64 = base64.StdEncoding.EncodeToString(sum[:])
	})
}

// TLSSPKIBase64 returns the base64 SHA-256 hash of the loopback certificate's
// SubjectPublicKeyInfo (for --ignore-certificate-errors-spki-list). Empty
// when InitTLS failed to generate a key.
func TLSSPKIBase64() string {
	InitTLS()
	return tlsSPKIB64
}

// Target returns the currently proxied origin.
func (p *Proxy) Target() *url.URL {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.target
}

func (p *Proxy) rewrite(pr *httputil.ProxyRequest) {
	tgt := p.currentTarget()
	out := pr.Out
	out.URL.Scheme = tgt.Scheme
	out.URL.Host = tgt.Host
	if out.URL.Path == "" {
		out.URL.Path = "/"
	}
	// Drop the browser's Accept-Encoding so the transport adds its own
	// "gzip" and transparently decompresses every response. With the browser
	// header intact (gzip, br, zstd) the transport skips auto-decompression
	// entirely, compressed bodies pass through untouched, and body rewriting
	// plus script injection silently stop working.
	out.Header.Del("Accept-Encoding")
	// Some appliance ws servers match the handshake headers
	// case-SENSITIVELY and 400 on Go's canonical "Sec-Websocket-Key" casing
	// (verified: RFC casing → 101, canonical → 400). ReverseProxy will re-set
	// Connection/Upgrade itself (safe words); re-map the Sec-WebSocket-*
	// headers to RFC casing via direct map assignment, which bypasses Go's
	// canonicalizing Set so the transport writes them verbatim.
	if out.Header.Get("Upgrade") != "" {
		h := out.Header
		for _, pair := range [][2]string{
			{"Sec-Websocket-Key", "Sec-WebSocket-Key"},
			{"Sec-Websocket-Version", "Sec-WebSocket-Version"},
			{"Sec-Websocket-Protocol", "Sec-WebSocket-Protocol"},
			{"Sec-Websocket-Extensions", "Sec-WebSocket-Extensions"},
		} {
			if v, ok := h[pair[0]]; ok {
				h[pair[1]] = v
				delete(h, pair[0])
			}
		}
	}
	// Rewrite mode leaves Out.Host unset; send the target host so virtual
	// hosts and host checks on the server side see the expected value.
	out.Host = tgt.Host
	rewriteOriginHeaders(out.Header, tgt)
}

// rewriteOriginHeaders rewrites Origin and Referer from the loopback origin
// to the target origin — many appliance UIs check either for CSRF.
func rewriteOriginHeaders(h http.Header, tgt *url.URL) {
	if v := h.Get("Origin"); v != "" && v != "null" {
		h.Set("Origin", retargetOrigin(v, tgt))
	}
	if v := h.Get("Referer"); v != "" {
		if u, err := url.Parse(v); err == nil && u.Host != "" {
			u.Scheme = tgt.Scheme
			u.Host = tgt.Host
			h.Set("Referer", u.String())
		}
	}
}

func retargetOrigin(origin string, tgt *url.URL) string {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return origin
	}
	u.Scheme = tgt.Scheme
	u.Host = tgt.Host
	return u.String()
}

func (p *Proxy) modifyResponse(resp *http.Response) error {
	// 1xx (101 Switching Protocols — WebSocket/h2c): resp.Body is the LIVE
	// upgraded stream. ReverseProxy calls modifyResponse BEFORE switching to
	// bidirectional copy, and any buffered read here (rewriteHTMLBody) would
	// block forever consuming frames and strand the upgrade handler — the
	// browser's ws handshake never completes (observed: BMC KVM video dead,
	// "400" from the ws client). Pass informational responses untouched.
	if resp.StatusCode >= 100 && resp.StatusCode < 200 {
		return nil
	}
	tgt := p.currentTarget()
	payload := p.currentStoragePayload()
	h := resp.Header
	for _, k := range strippedHeaders {
		h.Del(k)
	}
	// Top-level document loads must never be cached by the browser: the whole
	// web-tab family maps many different sites onto the same 127.0.0.1:<port>
	// origin, so a cached document for URL / would be re-served for a totally
	// different site after a proxy restart — observed as "typed a new address
	// and got the previous site's page from cache without a single request
	// reaching the proxy". Also breaks history/address-bar tracking: a cached
	// navigation never reaches the proxy, so neither the page event nor the
	// navigation record fires. Subresources are left as-is (per-site caching
	// is safe within one proxy's lifetime).
	if documentNav(resp) {
		h.Set("Cache-Control", "no-store")
	}
	rewriteSetCookies(h)
	rewriteLocation(h, tgt)
	title := p.rewriteHTMLBody(resp, tgt, payload)
	p.notifyPage(resp, tgt, title)
	p.recordNav(resp)
	return nil
}

// documentNav reports whether resp finished a top-level document load inside
// the iframe (Sec-Fetch-Dest document / iframe / frame), as opposed to an
// XHR/fetch/subresource request.
func documentNav(resp *http.Response) bool {
	if resp.Request == nil {
		return false
	}
	dest := resp.Request.Header.Get("Sec-Fetch-Dest")
	return dest == "document" || dest == "iframe" || dest == "frame"
}

// maxHistEntries caps the remembered navigation stack.
const maxHistEntries = 100

// SetPageSink registers the callback invoked with each loaded document's
// <title> and full URL. nil clears it. Callers use this to follow the page
// title in UI (the app tab label) and the current address in the toolbar; it
// must be registered right after Manager.Start, before the first iframe
// navigation.
func (p *Proxy) SetPageSink(fn func(title, url string)) {
	p.pageMu.Lock()
	p.pageSink = fn
	p.pageMu.Unlock()
}

// notifyPage forwards a finished document load to the sink as (title, url).
// Document navigations only, so HTML fragments fetched by script never
// masquerade as the page title or the current address. url is the full
// target-origin URL (scheme://host + request URI), what a real browser's
// address bar would show; it is reported even when the page has no <title>
// so the frontend address bar can follow in-frame navigations.
func (p *Proxy) notifyPage(resp *http.Response, tgt *url.URL, title string) {
	if !documentNav(resp) {
		return
	}
	uri := ""
	if resp.Request != nil && resp.Request.URL != nil {
		uri = resp.Request.URL.RequestURI()
	}
	if title == "" && uri == "" {
		return
	}
	url := tgt.Scheme + "://" + tgt.Host + uri
	p.pageMu.Lock()
	sink := p.pageSink
	p.pageMu.Unlock()
	if sink != nil {
		sink(title, url)
	}
}

// recordNav appends finished document loads to the navigation history.
// Recording in ModifyResponse (not Rewrite) skips redirect responses, so
// back never re-triggers a bouncing 30x chain.
func (p *Proxy) recordNav(resp *http.Response) {
	if !documentNav(resp) {
		return
	}
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return
	}
	uri := ""
	if resp.Request != nil && resp.Request.URL != nil {
		uri = resp.Request.URL.RequestURI()
	}
	if uri == "" {
		return
	}
	p.histMu.Lock()
	defer p.histMu.Unlock()
	// Fresh proxies have a zero-value histPos (0) over an empty slice; clamp
	// before slicing or hist[:1] panics on cap 0.
	if p.histPos >= len(p.hist) {
		p.histPos = len(p.hist) - 1
	}
	// A finished load for a URI already on the stack snaps histPos to that
	// entry instead of truncating forward history. Rapid back/forward leaves
	// in-flight document loads that complete out of order — a plain
	// truncate-and-append would let a stale duplicate re-append its URI,
	// corrupt histPos and strand the toolbar at a stack edge with a blank
	// frame (nothing left to back/forward onto).
	for i, u := range p.hist {
		if u == uri {
			p.histPos = i
			return
		}
	}
	p.hist = append(p.hist[:p.histPos+1], uri)
	if len(p.hist) > maxHistEntries {
		p.hist = p.hist[len(p.hist)-maxHistEntries:]
	}
	p.histPos = len(p.hist) - 1
}

// Back moves one entry back in the navigation history and returns the target
// request URI ("" when already at the oldest entry).
func (p *Proxy) Back() string {
	p.histMu.Lock()
	defer p.histMu.Unlock()
	if p.histPos <= 0 {
		return ""
	}
	p.histPos--
	return p.hist[p.histPos]
}

// Forward moves one entry forward and returns the target request URI (""
// when already at the newest entry).
func (p *Proxy) Forward() string {
	p.histMu.Lock()
	defer p.histMu.Unlock()
	if p.histPos >= len(p.hist)-1 {
		return ""
	}
	p.histPos++
	return p.hist[p.histPos]
}

// History returns a copy of the navigation stack and the current position
// (the entry the frame is showing). The toolbar's back/forward right-click
// lists render entries before and after that position, like a real browser's
// long-press menus.
func (p *Proxy) History() ([]string, int) {
	p.histMu.Lock()
	defer p.histMu.Unlock()
	out := make([]string, len(p.hist))
	copy(out, p.hist)
	return out, p.histPos
}

// Current returns the full URL of the most recently finished document load —
// the current target origin plus the latest recorded request URI ("" when no
// document has loaded yet). Tab duplication uses it to inherit the URL the
// source tab is showing.
func (p *Proxy) Current() string {
	tgt := p.currentTarget()
	p.histMu.Lock()
	defer p.histMu.Unlock()
	if p.histPos < 0 || p.histPos >= len(p.hist) {
		return ""
	}
	return tgt.Scheme + "://" + tgt.Host + p.hist[p.histPos]
}

// rewriteSetCookies drops the cookie attributes that cannot survive the
// origin swap: Domain names the real host (the browser would reject the
// cookie for 127.0.0.1), Secure requires https, and SameSite=None requires
// Secure (an unpaired None gets the cookie dropped entirely). Cookies become
// host-only for the loopback origin, which is exactly what we want: the
// browser holds the jar, scoped per tab-proxy port.
// rewriteSetCookies rewrites each Set-Cookie so it survives in the embedded
// browser. The iframe is a THIRD-PARTY context relative to the app window's
// origin, and the browser drops plain cookies set in third-party contexts —
// observed as login endpoints succeeding (200 + Set-Cookie) while every
// follow-up request carried no cookie at all and bounced back to 401. The
// fix is CHIPS: Secure + SameSite=None + Partitioned are exactly the
// attributes under which Chromium stores and sends a partitioned cookie
// (partitioned per top-level site, which is the right scope for an embedded
// browser). Domain is dropped (cookies become host-only for 127.0.0.1 — the
// browser would otherwise reject a Domain naming the real host), Path is
// pinned to /, and other attributes (HttpOnly, Max-Age, Expires...) are
// kept. Requires the https loopback origin for Secure.
func rewriteSetCookies(h http.Header) {
	cookies := h.Values("Set-Cookie")
	for i, v := range cookies {
		parts := strings.Split(v, ";")
		kept := []string{strings.TrimSpace(parts[0]), "Path=/", "Secure", "SameSite=None", "Partitioned"}
		for _, attr := range parts[1:] {
			name := attr
			if eq := strings.IndexByte(attr, '='); eq >= 0 {
				name = attr[:eq]
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "domain", "secure", "samesite", "partitioned", "path":
				continue
			}
			kept = append(kept, strings.TrimSpace(attr))
		}
		cookies[i] = strings.Join(kept, "; ")
	}
}

// rewriteLocation keeps redirects inside the proxy: an absolute Location for
// the current target host is made relative so the browser navigates the
// loopback origin instead of escaping to the real host. Redirects to other
// hosts are left alone (documented limitation).
func rewriteLocation(h http.Header, tgt *url.URL) {
	loc := h.Get("Location")
	if loc == "" {
		return
	}
	u, err := url.Parse(loc)
	if err != nil || u.Host == "" || u.Host != tgt.Host {
		return
	}
	u.Scheme = ""
	u.Host = ""
	h.Set("Location", u.String())
}

// rewriteHTMLBody rewrites absolute same-origin URLs in HTML to relative
// paths (<base href>, absolute links, form actions), by buffering the body.
// Only plain-text HTML is touched (compressed responses pass through), and
// only when the whole body fits the buffer — partial rewrites would corrupt
// Content-Length. Returns the document <title> when the buffered body
// contains one ("" otherwise), so the caller can follow the page title
// without re-reading the body.
func (p *Proxy) rewriteHTMLBody(resp *http.Response, tgt *url.URL, payload string) string {
	if resp.Request != nil && resp.Request.Method == http.MethodHead {
		return ""
	}
	// Bodyless statuses often carry no Content-Type, so they would otherwise
	// fall through to the HTML path. Injecting a script there sets a body and
	// Content-Length on a response that must not have one; the HTTP server
	// then refuses to write it and drops the connection.
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusResetContent || resp.StatusCode == http.StatusNotModified {
		return ""
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(strings.ToLower(ct), "text/html") {
		return ""
	}
	if resp.Header.Get("Content-Encoding") != "" {
		// Not auto-decompressed (Transport strips the header when it handles
		// gzip itself); rewriting would corrupt the stream.
		return ""
	}
	if resp.ContentLength > maxRewriteBytes {
		return ""
	}
	head, err := io.ReadAll(io.LimitReader(resp.Body, maxRewriteBytes+1))
	if err != nil {
		// Can't safely rewrite; splice back what we read plus the remainder.
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
		return extractTitle(head)
	}
	_ = resp.Body.Close()
	if len(head) == 0 {
		// Nothing to rewrite: leave empty responses alone instead of turning
		// them into a script-only document.
		resp.Body = http.NoBody
		return ""
	}
	if len(head) > maxRewriteBytes {
		// Oversized: pass through unrewritten.
		resp.Body = io.NopCloser(bytes.NewReader(head))
		return extractTitle(head)
	}
	body := p.injectPageScript(rewriteAbsURLs(head, tgt), payload)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	return extractTitle(body)
}

// maxTitleRunes caps a forwarded <title>; pathological titles are truncated.
const maxTitleRunes = 200

// injectedScript is spliced into every rewritten HTML body. It runs in the
// page's own context, where the cross-origin iframe boundary does not apply,
// and covers what the app window cannot observe from outside:
//
//   - contextmenu: suppress the WebView2 default menu (whose "Refresh"
//     reloads the whole app, not the frame) and forward the position so the
//     app can show its own browser menu;
//   - target=_blank links (click / middle-click) and window.open: reported
//     to the app so a new in-app web tab opens instead of an extra WebView
//     window;
//   - history.pushState/replaceState + popstate/hashchange: SPA client-side
//     routing never produces a network request, so without this hook the
//     address bar and the panel's current-URL tracking would go stale.
//
// postMessage goes to window.top so nested iframes still reach the app; the
// app filters by the source marker and event.source identity. Inline scripts
// can be blocked by a page's own <meta> CSP — the proxy strips the CSP
// *header*, which only removes the header-based variant.
const injectedScript = `<script>(function(){
function rpt(m){try{window.top.postMessage(Object.assign({source:'uniterm-webproxy'},m),'*')}catch(_){}}
document.addEventListener('contextmenu',function(e){e.preventDefault();rpt({x:e.clientX,y:e.clientY})},true);
function openUrl(u){if(!u)return;try{var a=new URL(u,location.href);rpt({type:'open',href:a.href,path:a.pathname+a.search+a.hash})}catch(_){}}
function dismiss(){rpt({type:'dismiss'})}
document.addEventListener('click',function(e){
var a=e.target&&e.target.closest?e.target.closest('a[href]'):null;
if(a&&(a.getAttribute('target')||'').toLowerCase()==='_blank'){
e.preventDefault();e.stopPropagation();openUrl(a.href);return
}
dismiss();
},true);
document.addEventListener('auxclick',function(e){
if(e.button!==1)return;
var a=e.target&&e.target.closest?e.target.closest('a[href]'):null;
if(a){e.preventDefault();e.stopPropagation();openUrl(a.href);return}
dismiss();
},true);
addEventListener('wheel',dismiss,{capture:true,passive:true});
window.open=function(u){if(u)openUrl(u);return{closed:false,close:function(){},focus:function(){},blur:function(){},postMessage:function(){}}};
function spa(){rpt({type:'spa',path:location.pathname+location.search+location.hash})}
['pushState','replaceState'].forEach(function(n){
var o=history[n];
history[n]=function(){var r=o.apply(history,arguments);spa();return r};
});
addEventListener('popstate',spa,true);
addEventListener('hashchange',spa,true);
// Storage handoff export: the app asks for this page's storage snapshot
// (localStorage/sessionStorage) when opening a popup tab — the snapshot is
// injected into the popup's first HTML response so its scripts see the
// session. (The reverse direction — writing the snapshot into a popup — is
// done by a script the proxy injects at page load; see the storage payload.)
addEventListener('message',function(ev){
var d=ev.data;
if(!d||d.source!=='uniterm-webproxy-ctl')return;
if(d.action==='export-storage'){
var lo={},se={};
try{for(var i=0;i<localStorage.length;i++){var k=localStorage.key(i);lo[k]=localStorage.getItem(k)}for(var j=0;j<sessionStorage.length;j++){var k2=sessionStorage.key(j);se[k2]=sessionStorage.getItem(k2)}}catch(_){}
rpt({type:'storage',local:lo,session:se});
return;
}
});
})();
</script>`

// SetStoragePayload is unused; the payload is set at proxy creation via
// Options.StorageJSON so the first HTML response of the popup always carries
// it (see injectPageScript).

// injectPageScript splices injectedScript — plus the one-shot storage handoff
// payload when set (consumed on first use) — into a buffered HTML body: after
// the first <head> tag when present, else before <body>, else at the very
// start. Injection only works on bodies that go through the buffering
// rewrite path (compressed/oversized responses pass through untouched, same
// as URL rewriting), and meta-tag CSP may still block inline scripts.
func (p *Proxy) injectPageScript(body []byte, payload string) []byte {
	scripts := make([]byte, 0, len(injectedScript)+len(payload)+96)
	scripts = append(scripts, injectedScript...)
	if payload != "" {
		scripts = append(scripts, `<script>try{(function(){var d=`...)
		scripts = append(scripts, payload...)
		scripts = append(scripts, `;for(var k in d.local){localStorage.setItem(k,d.local[k])}for(var k in d.session){sessionStorage.setItem(k,d.session[k])}})()}catch(_){}</script>`...)
	}
	for _, re := range []*regexp.Regexp{headOpenRe, bodyOpenRe} {
		if m := re.FindIndex(body); m != nil {
			out := make([]byte, 0, len(body)+len(scripts))
			out = append(out, body[:m[1]]...)
			out = append(out, scripts...)
			out = append(out, body[m[1]:]...)
			return out
		}
	}
	out := make([]byte, 0, len(body)+len(scripts))
	out = append(out, scripts...)
	return append(out, body...)
}

// headOpenRe / bodyOpenRe locate the first opening tag for script injection.
var (
	headOpenRe = regexp.MustCompile(`(?i)<head[^>]*>`)
	bodyOpenRe = regexp.MustCompile(`(?i)<body[^>]*>`)
)

// titleRe extracts the first <title> element from a buffered HTML body.
var titleRe = regexp.MustCompile(`(?i)<title[^>]*>([\s\S]*?)</title>`)

// extractTitle returns the unescaped, trimmed <title> of a buffered HTML
// document ("" when absent).
func extractTitle(body []byte) string {
	m := titleRe.FindSubmatch(body)
	if m == nil {
		return ""
	}
	title := strings.TrimSpace(html.UnescapeString(string(m[1])))
	r := []rune(title)
	if len(r) > maxTitleRunes {
		title = string(r[:maxTitleRunes])
	}
	return title
}

// rewriteAbsURLs replaces absolute references to the proxied origin with
// path-only references, covering both schemes and protocol-relative URLs.
// The match must end at a URL boundary (/?#"'<>)\s or end of body), so a
// longer host that merely starts with the proxied hostname is untouched. The
// origin is replaced with "/" — never with "" — because href="" would make
// the browser resolve the link to the *current* page (a target=_blank link
// rewritten to href="" then opens the current page in a new window, which
// is exactly the popup bug this fixes).
func rewriteAbsURLs(body []byte, tgt *url.URL) []byte {
	// Go's RE2 has no lookahead, so the boundary character is consumed and
	// re-emitted: "/" is dropped (it IS the path root), any other boundary
	// character is kept after the "/".
	re := regexp.MustCompile(`(?i)(?:https?:)?//` + regexp.QuoteMeta(tgt.Host) + `([/?#"'<>)\s=]|$)`)
	return []byte(re.ReplaceAllStringFunc(string(body), func(m string) string {
		switch last := m[len(m)-1]; last {
		case '/':
			return "/"
		case '?', '#', '"', '\'', '<', '>', ')', '=', ' ', '\t', '\n', '\r':
			return "/" + string(last)
		default:
			return "/"
		}
	}))
}

func (p *Proxy) currentTarget() *url.URL {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.target
}

func (p *Proxy) close() {
	p.stopped.Do(func() {
		_ = p.srv.Close() // closes the listener and aborts in-flight conns
		if p.cleanup != nil {
			p.cleanup()
		}
	})
}

// normalizeTarget validates and fills in the target URL. Bare hosts get an
// https scheme (management interfaces over plain http keep working when the
// scheme is given explicitly).
func normalizeTarget(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty URL")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("URL %q has no host", raw)
	}
	return u, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
