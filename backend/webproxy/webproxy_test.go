package webproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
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
	if strings.Contains(got[0], "Domain=") || strings.Contains(got[0], "Secure") || strings.Contains(got[0], "SameSite") {
		t.Errorf("attributes not stripped: %q", got[0])
	}
	if !strings.Contains(got[0], "Path=/admin") || !strings.Contains(got[0], "HttpOnly") {
		t.Errorf("kept attributes lost: %q", got[0])
	}
	if !strings.Contains(got[1], "theme=dark") {
		t.Errorf("second cookie mangled: %q", got[1])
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
	out := string(rewriteAbsURLs(body, tgt))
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
	rewriteHTMLBody(resp, tgt) // must not panic or touch non-HTML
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
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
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
	if strings.Contains(cookie, "Domain=") || strings.Contains(cookie, "Secure") {
		t.Errorf("cookie attributes survived: %q", cookie)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	if strings.Contains(buf.String(), "upstream.lan") && upstream.URL != "" {
		if strings.Contains(buf.String(), upstream.URL) {
			t.Errorf("absolute upstream URL survived rewrite: %s", buf.String())
		}
	}
}

func TestRetarget(t *testing.T) {
	m := NewManager()
	p, err := m.Start(Options{Target: "https://first.example"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop(p.ID)
	if err := p.Retarget("http://second.example:8080"); err != nil {
		t.Fatalf("Retarget: %v", err)
	}
	if got := p.Target().Host; got != "second.example:8080" {
		t.Errorf("target host = %q", got)
	}
	if _, err := m.Get(p.ID); !err {
		t.Errorf("Get after Retarget lost the proxy")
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
