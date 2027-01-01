package webproxy

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestNormalizeTarget(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "https://1.2.3.4", want: "https://1.2.3.4"},
		{in: "1.2.3.4", want: "https://1.2.3.4"},
		{in: "http://1.2.3.4:8080/admin/", want: "http://1.2.3.4:8080/admin/"},
		{in: "", wantErr: true},
		{in: "ftp://x", wantErr: true},
		{in: "https://", wantErr: true},
	}
	for _, c := range cases {
		u, err := normalizeTarget(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("normalizeTarget(%q): expected error", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeTarget(%q): unexpected error %v", c.in, err)
			continue
		}
		if u.String() != c.want {
			t.Errorf("normalizeTarget(%q) = %q, want %q", c.in, u.String(), c.want)
		}
	}
}

func TestRewriteSetCookies(t *testing.T) {
	h := http.Header{}
	h.Add("Set-Cookie", "sid=abc; Path=/admin; Domain=appliance.lan; Secure; SameSite=None; HttpOnly")
	h.Add("Set-Cookie", "theme=dark; SameSite=Lax")
	rewriteSetCookies(h)
	got := h.Values("Set-Cookie")
	if len(got) != 2 {
		t.Fatalf("cookie count = %d, want 2", len(got))
	}
	// CHIPS: Domain stripped, Path preserved, Secure+SameSite=None+
	// Partitioned forced (see rewriteSetCookies — the iframe is a third-party
	// context and plain cookies are dropped by the browser).
	if strings.Contains(got[0], "Domain=") || !strings.Contains(got[0], "Path=/admin") {
		t.Errorf("attributes not rewritten: %q", got[0])
	}
	for _, attr := range []string{"Path=/", "Secure", "SameSite=None", "Partitioned", "HttpOnly"} {
		if !strings.Contains(got[0], attr) {
			t.Errorf("CHIPS attribute %q missing: %q", attr, got[0])
		}
	}
	if strings.Contains(got[1], "Path=") || strings.Contains(got[1], "SameSite=Lax") || !strings.Contains(got[1], "theme=dark") || !strings.Contains(got[1], "Partitioned") {
		t.Errorf("second cookie not CHIPS-rewritten: %q", got[1])
	}
}

func TestRewriteLocation(t *testing.T) {
	tgt, _ := normalizeTarget("https://appliance.lan:8443")
	h := http.Header{}
	h.Set("Location", "https://appliance.lan:8443/login?next=/dash")
	rewriteLocation(h, tgt)
	if got := h.Get("Location"); got != "/login?next=/dash" {
		t.Errorf("same-host location = %q, want relative path", got)
	}
	h.Set("Location", "https://sso.other.example/auth")
	rewriteLocation(h, tgt)
	if got := h.Get("Location"); got != "https://sso.other.example/auth" {
		t.Errorf("cross-host location rewritten: %q", got)
	}
	h.Set("Location", "/relative")
	rewriteLocation(h, tgt)
	if got := h.Get("Location"); got != "/relative" {
		t.Errorf("relative location rewritten: %q", got)
	}
}

func TestRewriteAbsURLs(t *testing.T) {
	tgt, _ := normalizeTarget("https://appliance.lan:8443")
	body := []byte(`<base href="https://appliance.lan:8443/app/"><a href="https://appliance.lan:8443/x"><img src="//appliance.lan:8443/i.png"><link href="http://appliance.lan:8443/s.css">`)
	out := string(rewriteAbsURLs(body, tgt, "https://127.0.0.1:1234"))
	if strings.Contains(out, "appliance.lan") {
		t.Errorf("absolute origin survived: %s", out)
	}
	want := `<base href="/app/"><a href="/x"><img src="/i.png"><link href="/s.css">`
	if out != want {
		t.Errorf("out = %s, want %s", out, want)
	}
}

func TestRewriteHTMLBodySkipsNonHTML(t *testing.T) {
	tgt, _ := normalizeTarget("https://appliance.lan")
	resp := &http.Response{Header: http.Header{}, Body: http.NoBody}
	resp.Header.Set("Content-Type", "application/json")
	resp.Body = http.NoBody
	(&Proxy{}).rewriteHTMLBody(resp, tgt, "") // must not panic or touch non-HTML
}

// Regression: a bodyless 204 without Content-Type must pass through untouched.
// Treating it as HTML injected a script into the empty body and set
// Content-Length, which made the server drop the connection.
func TestProxyNoContentResponse(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "token=abc; Path=/; HttpOnly")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	m := NewManager()
	p, err := m.Start(Options{Target: upstream.URL})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop(p.ID)

	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	resp, err := client.Post(p.LocalURL+"/api/v1/login", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("POST through proxy: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusNoContent || len(body) != 0 {
		t.Fatalf("status=%d body=%q, want 204 with empty body", resp.StatusCode, body)
	}
	if resp.Header.Get("Content-Length") != "" {
		t.Errorf("Content-Length = %q, want empty", resp.Header.Get("Content-Length"))
	}
	cookie := resp.Header.Get("Set-Cookie")
	if !strings.Contains(cookie, "token=abc") || !strings.Contains(cookie, "Partitioned") {
		t.Errorf("cookie not rewritten: %q", cookie)
	}
}

// End-to-end: a proxied request strips anti-framing headers and rewrites the
// body; the rewritten page renders under the loopback origin.
func TestProxyEndToEnd(t *testing.T) {
	var gotPath, gotQuery, gotHost, gotOrigin, gotReferer string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery, gotHost = r.URL.Path, r.URL.RawQuery, r.Host
		gotOrigin, gotReferer = r.Header.Get("Origin"), r.Header.Get("Referer")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("Set-Cookie", "sid=1; Domain=upstream.lan; Secure; HttpOnly")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<a href="https://upstream.lan/page">x</a>`))
	}))
	defer upstream.Close()

	m := NewManager()
	p, err := m.Start(Options{Target: upstream.URL})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop(p.ID)

	local, _ := url.Parse(p.LocalURL)
	// The loopback origin is https with a self-signed cert (see LocalURL).
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	req, _ := http.NewRequest(http.MethodGet, p.LocalURL+"/admin/index.html?a=1", nil)
	req.Header.Set("Origin", local.String())
	req.Header.Set("Referer", local.String()+"/prev")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if gotPath != "/admin/index.html" || gotQuery != "a=1" || gotHost != upstream.Listener.Addr().String() {
		t.Errorf("upstream got path=%q query=%q host=%q", gotPath, gotQuery, gotHost)
	}
	if gotOrigin != upstream.URL || !strings.HasPrefix(gotReferer, upstream.URL) {
		t.Errorf("origin/reference not retargeted: origin=%q referer=%q", gotOrigin, gotReferer)
	}
	for _, hdr := range []string{"X-Frame-Options", "Content-Security-Policy"} {
		if resp.Header.Get(hdr) != "" {
			t.Errorf("%s survived", hdr)
		}
	}
	cookie := resp.Header.Get("Set-Cookie")
	// Domain must go (would name the real host), CHIPS attributes must be
	// forced (see rewriteSetCookies).
	if strings.Contains(cookie, "Domain=") || !strings.Contains(cookie, "Partitioned") {
		t.Errorf("cookie not CHIPS-rewritten: %q", cookie)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	if strings.Contains(buf.String(), "upstream.lan") && upstream.URL != "" {
		if strings.Contains(buf.String(), upstream.URL) {
			t.Errorf("absolute upstream URL survived rewrite: %s", buf.String())
		}
	}
}

// Regression: recordNav on a fresh proxy must not panic on the zero-value
// histPos over an empty history slice.
func TestRecordNavFreshProxy(t *testing.T) {
	p := &Proxy{}
	doc := func(path string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:1"+path, nil)
		req.Header.Set("Sec-Fetch-Dest", "document")
		return &http.Response{
			StatusCode: http.StatusOK,
			Request:    req,
			Header:     http.Header{},
			Body:       http.NoBody,
		}
	}
	// first recorded navigation on an empty stack
	p.recordNav(doc("/a"))
	if got := p.Forward(); got != "" {
		t.Errorf("forward on single entry = %q, want empty", got)
	}
	// reload dedupe
	p.recordNav(doc("/a"))
	// second navigation, then back should return the first
	p.recordNav(doc("/b"))
	if got := p.Back(); got != "/a" {
		t.Errorf("back = %q, want /a", got)
	}
	if got := p.Forward(); got != "/b" {
		t.Errorf("forward = %q, want /b", got)
	}
	// non-document dests are ignored
	skip := doc("/c")
	skip.Request.Header.Set("Sec-Fetch-Dest", "empty")
	p.recordNav(skip)
	if got := p.Forward(); got != "" {
		t.Errorf("xhr request polluted history: forward = %q", got)
	}
	// redirects are ignored
	redir := doc("/d")
	redir.StatusCode = http.StatusFound
	p.recordNav(redir)
	if got := p.Forward(); got != "" {
		t.Errorf("redirect polluted history: forward = %q", got)
	}
}

// The context-menu suppression script must be spliced after <head> (or before
// <body>) and must not disturb title extraction or URL rewriting.
func TestInjectContextMenuBlock(t *testing.T) {
	contains := func(body []byte) bool {
		return strings.Contains(string(body), "uniterm-webproxy")
	}
	head := []byte("<html><head><title>T</title></head><body></body></html>")
	got := (&Proxy{}).injectPageScript(head, "")
	if !contains(got) {
		t.Fatalf("script missing after <head>: %s", got)
	}
	if idx := strings.Index(string(got), "<title>"); idx < strings.Index(string(got), "uniterm-webproxy") {
		t.Fatalf("script injected before <title> outside head: %s", got)
	}
	if title := extractTitle(got); title != "T" {
		t.Fatalf("title extraction broken: %q", title)
	}
	noHead := []byte("<html><body><p>x</p></body></html>")
	got = (&Proxy{}).injectPageScript(noHead, "")
	if !contains(got) {
		t.Fatalf("script missing before <body>: %s", got)
	}
	plain := []byte("<p>fragment</p>")
	if got = (&Proxy{}).injectPageScript(plain, ""); !contains(got) || !strings.HasSuffix(string(got), "<p>fragment</p>") {
		t.Fatalf("prepend path broken: %s", got)
	}
}

// Regression: origin-only absolute URLs (href="https://host") were rewritten
// to href="" by the old strip-the-origin replacement, and the browser then
// resolved the empty href to the *current* page — a target=_blank link opened
// the current page in a popup. The origin must point to the proxy root and the match must
// respect host boundaries.
func TestRewriteAbsURLsOriginOnly(t *testing.T) {
	tgt, _ := url.Parse("https://uniterm.net")
	body := []byte(`<a href="https://uniterm.net">home</a>` +
		`<a href="https://uniterm.net/guide/x">doc</a>` +
		`<a href="//uniterm.net">prel</a>` +
		`<a href="https://uniterm.netatic.com">foreign</a>` +
		`<a href="https://other.example/path">other</a>`)
	out := string(rewriteAbsURLs(body, tgt, "https://127.0.0.1:1234"))
	want := []string{
		`href="https://127.0.0.1:1234">home</a>`,
		`href="/guide/x">doc</a>`,
		`href="https://127.0.0.1:1234">prel</a>`,
		`href="https://uniterm.netatic.com">foreign</a>`,
		`href="https://other.example/path">other</a>`,
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("rewrite result missing %q:\n%s", w, out)
		}
	}
}

// secWebSocketAccept computes the RFC 6455 Sec-WebSocket-Accept value for a
// handshake key.
func secWebSocketAccept(key string) string {
	h := sha1.New()
	h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// End-to-end WebSocket upgrade through the proxy: a 101 response body is the
// live upgraded stream — ModifyResponse must not buffer it (it used to block
// forever consuming frames, stranding the upgrade handler and killing KVM
// video streams).
func TestProxyWebSocketUpgrade(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "" {
			http.Error(w, "not an upgrade", 400)
			return
		}
		// Canonical upgrade handling: hijack first, answer the handshake on
		// the raw conn, then echo one raw client frame back.
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		accept := secWebSocketAccept(r.Header.Get("Sec-WebSocket-Key"))
		fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
		rw.Flush()
		// Server-to-client frames are never masked (RFC 6455): send a plain
		// unmasked binary frame with a 4-byte payload "ping" and let the
		// client verify the stream flows both ways (its own ping frames
		// travel upstream meanwhile).
		frame := []byte{0x82, 0x04, 'p', 'i', 'n', 'g'}
		_, _ = conn.Write(frame)
	}))
	defer upstream.Close()

	m := NewManager()
	p, err := m.Start(Options{Target: upstream.URL})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop(p.ID)

	lu, _ := url.Parse(p.LocalURL)
	wsURL := "wss://" + lu.Host + "/kvm"
	dialer := &websocket.Dialer{HandshakeTimeout: 5 * time.Second, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	ws, resp, err := dialer.Dial(wsURL, nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("ws dial through proxy: %v (status %d)", err, status)
	}
	defer ws.Close()
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("client-frame")); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, payload, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("read from upstream: %v", err)
	}
	if string(payload) != "ping" {
		t.Errorf("payload = %q, want ping", payload)
	}
}

// Regression: the injected script must be a syntactically balanced IIFE. A
// missing closing brace once silently disabled ALL interception — the script
// failed to parse, no listeners registered, and every site popup opened a
// native window instead of an in-app tab. (Naive brace count is fine here:
// the script's string literals contain no unbalanced braces.)
func TestInjectedScriptBalanced(t *testing.T) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(injectedScript, "</script>"), "<script>"))
	depth := 0
	for _, c := range s {
		switch c {
		case '{':
			depth++
		case '}':
			depth--
		}
	}
	if depth != 0 {
		t.Fatalf("injected script has unbalanced braces (depth %d)", depth)
	}
	if !strings.HasSuffix(s, "})();") {
		t.Errorf("injected script does not end with the IIFE invocation: %q", s[len(s)-24:])
	}
}

// Old appliances may only support TLS 1.2 with static RSA key exchange, which
// Go disables by default. The proxy must still be able to talk to them.
func TestProxyStaticRSAKeyExchange(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}

	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	upstream.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		MaxVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_256_GCM_SHA384},
	}
	upstream.StartTLS()
	defer upstream.Close()

	m := NewManager()
	p, err := m.Start(Options{Target: upstream.URL, InsecureTLS: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop(p.ID)

	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	resp, err := client.Get(p.LocalURL + "/")
	if err != nil {
		t.Fatalf("GET through proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, body)
	}
}

func TestCookieApplicationPaths(t *testing.T) {
	h := http.Header{}
	for _, path := range []string{"/ekp", "/auth"} {
		h.Add("Set-Cookie", "JSESSIONID=abc; Path="+path+"; HttpOnly")
	}
	rewriteSetCookies(h)
	cookies := (&http.Response{Header: h}).Cookies()
	if len(cookies) != 2 || cookies[0].Path != "/ekp" || cookies[1].Path != "/auth" {
		t.Fatalf("lost application paths: %v", cookies)
	}
}

func TestRedirectPorts(t *testing.T) {
	for _, tc := range []struct{ target, location, want string }{
		{"https://oa.example", "https://OA.example:443/login?a=1#next", "/login?a=1#next"},
		{"http://oa.example:80", "http://oa.example/login", "/login"},
		{"https://oa.example", "//oa.example:443/login", "/login"},
		{"https://oa.example", "https://oa.example:8443/login", "https://oa.example:8443/login"},
		{"https://oa.example", "https://sso.example:443/login", "https://sso.example:443/login"},
	} {
		tgt, _ := url.Parse(tc.target)
		h := http.Header{}
		h.Set("Location", tc.location)
		rewriteLocation(h, tgt)
		if got := h.Get("Location"); got != tc.want {
			t.Errorf("%s redirect %s: got %q, want %q", tc.target, tc.location, got, tc.want)
		}
	}
}

func TestInlineScriptBaseURL(t *testing.T) {
	tgt, _ := url.Parse("https://oa.example")
	body := []byte("<script>var base='https://oa.example';fetch(base+'/ekp/login')</script>")
	got := string(rewriteAbsURLs(body, tgt, "https://127.0.0.1:1234"))
	if got != "<script>var base='https://127.0.0.1:1234';fetch(base+'/ekp/login')</script>" {
		t.Fatal(got)
	}
}

func TestOversizedHTMLUnknownLength(t *testing.T) {
	tgt, _ := url.Parse("https://oa.example")
	src := strings.Repeat("a", maxRewriteBytes) + "<footer>end</footer>"
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: -1, Body: io.NopCloser(strings.NewReader(src))}
	new(Proxy).rewriteHTMLBody(resp, tgt, "")
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil || string(got) != src {
		t.Fatalf("got %d bytes, want %d, error %v", len(got), len(src), err)
	}
}
