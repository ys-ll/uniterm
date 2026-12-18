package mcp

import (
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestValidRequestOriginAllowlist(t *testing.T) {
	req := func(origin string) *http.Request {
		r, err := http.NewRequest("POST", "http://127.0.0.1:61207/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "127.0.0.1:61207"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	cases := []struct {
		name    string
		origin  string
		allowed []string
		want    bool
	}{
		{"no-origin-cli", "", nil, true},
		{"same-origin", "http://127.0.0.1:61207", nil, true},
		{"foreign-without-allowlist", "http://localhost:3000", nil, false},
		{"allowlist-exact", "http://localhost:3000", []string{"http://localhost:3000"}, true},
		{"allowlist-trailing-slash-entry", "http://localhost:3000", []string{"http://localhost:3000/"}, true},
		{"allowlist-case-insensitive", "http://LOCALHOST:3000", []string{"http://localhost:3000"}, true},
		{"allowlist-wrong-port", "http://localhost:3001", []string{"http://localhost:3000"}, false},
		{"allowlist-wrong-scheme", "https://localhost:3000", []string{"http://localhost:3000"}, false},
		{"allowlist-wildcard-star-ignored", "http://evil.example", []string{"*"}, false},
		{"allowlist-wildcard-host-ignored", "http://evil.example", []string{"http://*.example"}, false},
		{"allowlist-entry-with-path-ignored", "http://localhost:3000", []string{"http://localhost:3000/path"}, false},
		{"allowlist-entry-with-credentials-ignored", "http://localhost:3000", []string{"http://user@localhost:3000"}, false},
		{"origin-with-path-still-rejected", "http://localhost:3000/path", []string{"http://localhost:3000"}, false},
	}
	for _, tc := range cases {
		if got := validRequestOrigin(req(tc.origin), tc.allowed...); got != tc.want {
			t.Errorf("%s: validRequestOrigin(%q, %v) = %v, want %v", tc.name, tc.origin, tc.allowed, got, tc.want)
		}
	}
}

func TestListenMCPLocalLoopback(t *testing.T) {
	srv := NewServer(Env{})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	hosts := srv.BindHosts()
	if len(hosts) == 0 || hosts[0] != "127.0.0.1" {
		t.Fatalf("bind hosts = %v, want 127.0.0.1 first", hosts)
	}
	for _, h := range hosts[1:] {
		if h != "::1" {
			t.Fatalf("unexpected secondary bind host %q (all: %v)", h, hosts)
		}
	}
	if len(srv.lns) > 1 {
		port := srv.Port()
		if got := srv.lns[1].Addr().(*net.TCPAddr).Port; got != port {
			t.Fatalf("secondary listener port = %d, want %d", got, port)
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://[::1]:" + strconv.Itoa(port) + "/mcp")
		if err != nil {
			t.Fatalf("IPv6 loopback request failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("IPv6 loopback status = %d, want 401", resp.StatusCode)
		}
	}
}

func TestListenMCPRemoteWildcard(t *testing.T) {
	srv := NewServer(Env{})
	if err := srv.Start(0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	hosts := srv.BindHosts()
	if len(hosts) == 0 || hosts[0] != "0.0.0.0" {
		t.Fatalf("bind hosts = %v, want 0.0.0.0 first", hosts)
	}
	for _, h := range hosts[1:] {
		if h != "::" {
			t.Fatalf("unexpected secondary bind host %q (all: %v)", h, hosts)
		}
	}
}
