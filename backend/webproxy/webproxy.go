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
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"html"
	"io"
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
}

// Proxy is one loopback reverse proxy instance. Create via Manager.
type Proxy struct {
	ID       string
	LocalURL string // http://127.0.0.1:<port>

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

	// titleSink receives each loaded document's <title> (the iframe is
	// cross-origin, so the frontend cannot read it directly). Guarded by
	// titleMu: responses arrive on transport goroutines while the sink is
	// registered right after Manager.Start.
	titleMu   sync.Mutex
	titleSink func(string)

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

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: opts.InsecureTLS},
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
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			detail := html.EscapeString(err.Error())
			_, _ = io.WriteString(w, "<html><body style=\"font-family:sans-serif;color:#888;text-align:center;padding-top:4em\">502 &mdash; upstream unreachable<br><code style=\"font-size:0.8em\">"+detail+"</code></body></html>")
		},
	}
	p.srv = &http.Server{Handler: rp}
	p.LocalURL = "http://" + ln.Addr().String()
	go func() { _ = p.srv.Serve(ln) }()
	return p, nil
}

// Retarget points the proxy at a new target origin (address-bar navigation).
// The egress dialer and TLS settings are shared.
func (p *Proxy) Retarget(target string) error {
	tgt, err := normalizeTarget(target)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.target = tgt
	p.mu.Unlock()
	return nil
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
	tgt := p.currentTarget()
	h := resp.Header
	for _, k := range strippedHeaders {
		h.Del(k)
	}
	rewriteSetCookies(h)
	rewriteLocation(h, tgt)
	title := rewriteHTMLBody(resp, tgt)
	p.noteTitle(resp, title)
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

// SetTitleSink registers the callback invoked with each loaded document's
// <title>. nil clears it. Callers use this to follow the page title in UI
// (the app tab label); it must be registered right after Manager.Start,
// before the first iframe navigation.
func (p *Proxy) SetTitleSink(fn func(string)) {
	p.titleMu.Lock()
	p.titleSink = fn
	p.titleMu.Unlock()
}

// noteTitle forwards title to the sink for document navigations only, so
// HTML fragments fetched by script never masquerade as the page title.
func (p *Proxy) noteTitle(resp *http.Response, title string) {
	if title == "" || !documentNav(resp) {
		return
	}
	p.titleMu.Lock()
	sink := p.titleSink
	p.titleMu.Unlock()
	if sink != nil {
		sink(title)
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
	if p.histPos >= 0 && p.hist[p.histPos] == uri {
		return // reload / dedupe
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

// rewriteSetCookies drops the cookie attributes that cannot survive the
// origin swap: Domain names the real host (the browser would reject the
// cookie for 127.0.0.1), Secure requires https, and SameSite=None requires
// Secure (an unpaired None gets the cookie dropped entirely). Cookies become
// host-only for the loopback origin, which is exactly what we want: the
// browser holds the jar, scoped per tab-proxy port.
func rewriteSetCookies(h http.Header) {
	cookies := h.Values("Set-Cookie")
	for i, v := range cookies {
		parts := strings.Split(v, ";")
		kept := parts[:1]
		for _, attr := range parts[1:] {
			name := attr
			if eq := strings.IndexByte(attr, '='); eq >= 0 {
				name = attr[:eq]
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "domain", "secure", "samesite":
				continue
			}
			kept = append(kept, attr)
		}
		cookies[i] = strings.Join(kept, ";")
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
func rewriteHTMLBody(resp *http.Response, tgt *url.URL) string {
	if resp.Request != nil && resp.Request.Method == http.MethodHead {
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
	if len(head) > maxRewriteBytes {
		// Oversized: pass through unrewritten.
		resp.Body = io.NopCloser(bytes.NewReader(head))
		return extractTitle(head)
	}
	body := rewriteAbsURLs(head, tgt)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	return extractTitle(body)
}

// maxTitleRunes caps a forwarded <title>; pathological titles are truncated.
const maxTitleRunes = 200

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
func rewriteAbsURLs(body []byte, tgt *url.URL) []byte {
	out := body
	for _, scheme := range []string{"https", "http"} {
		if scheme == tgt.Scheme {
			continue
		}
		out = bytes.ReplaceAll(out, []byte(scheme+"://"+tgt.Host), nil)
	}
	out = bytes.ReplaceAll(out, []byte(tgt.Scheme+"://"+tgt.Host), nil)
	out = bytes.ReplaceAll(out, []byte("//"+tgt.Host), nil)
	return out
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
