package webproxy

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// WebSocket handshake through the proxy vs direct — KVM video streams are
// ws/wss upgrades and the browser reported a 400 through the proxy path.
func diagWS(label, url string) {
	dialer := &websocket.Dialer{
		TLSClientConfig:  &tls.Config{InsecureSkipVerify: true},
		HandshakeTimeout: 10 * time.Second,
	}
	ws, resp, err := dialer.Dial(url, http.Header{"Origin": []string{"http://172.22.2.142"}})
	if err != nil {
		status := 0
		body := ""
		if resp != nil {
			status = resp.StatusCode
			b, _ := io.ReadAll(resp.Body)
			body = string(b)
			hdrNames := []string{}
			for k := range resp.Header {
				hdrNames = append(hdrNames, k)
			}
			body += " headers=[" + strings.Join(hdrNames, ",") + "]"
		}
		fmt.Printf("!!! WS %s %s -> error: %v (status %d) %q\n", label, url, err, status, body)
		return
	}
	fmt.Printf("WS %s %s -> OK subprotocol=%q\n", label, url, ws.Subprotocol())
	ws.Close()
}

func diagWebSocket(t *testing.T, target string, proxyLocalURL string) {
	u, err := url.Parse(target)
	if err != nil {
		return
	}
	diagWS("direct ", "wss://"+u.Host+"/kvm")
	if i := strings.LastIndex(proxyLocalURL, ":"); i > 0 {
		diagWS("proxied", "wss://127.0.0.1"+proxyLocalURL[strings.LastIndex(proxyLocalURL, ":"):]+"/kvm")
	}
}

// LiveTargetDiagnostic drives a real Proxy against a reachable device and
// dumps exactly what the browser would receive: served headers, body sizes,
// a WebSocket handshake comparison, and optionally a headless-browser DOM
// dump. Skipped unless UNITERM_WEBPROXY_DIAG_TARGET is set.
func TestDiagLiveTarget(t *testing.T) {
	target := os.Getenv("UNITERM_WEBPROXY_DIAG_TARGET")
	if target == "" {
		t.Skip("set UNITERM_WEBPROXY_DIAG_TARGET=https://host to run")
	}
	m := NewManager()
	p, err := m.Start(Options{Target: target, InsecureTLS: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop(p.ID)

	client := &http.Client{
		Timeout:       15 * time.Second,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}
	get := func(path string) (int, http.Header, []byte, error) {
		req, _ := http.NewRequest(http.MethodGet, p.LocalURL+path, nil)
		req.Header.Set("Sec-Fetch-Dest", "document")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, body, err
	}

	paths := []string{"/", "/authentication", "/app.css", "/app.bundle.js"}
	// Save the served root page for inspection (injected script placement).
	if _, _, body, err := get("/"); err == nil {
		if dump := os.Getenv("UNITERM_WEBPROXY_DIAG_DUMP"); dump != "" {
			_ = os.WriteFile(dump, body, 0644)
			fmt.Printf("served / written to %s (%d bytes)\n", dump, len(body))
		}
	}
	// pull resource URLs out of the main document and probe them too
	srcRe := regexp.MustCompile(`(?:src|href)=["']([^"']+)["']`)
	_, _, doc, err := get("/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	seen := map[string]bool{"/": true, "/authentication": true, "/app.css": true, "/app.bundle.js": true}
	for _, m2 := range srcRe.FindAllSubmatch(doc, -1) {
		u := string(m2[1])
		if len(seen) > 25 || seen[u] || len(u) == 0 || u[0] == '#' {
			continue
		}
		if len(u) > 0 && u[0] == '/' {
			seen[u] = true
			paths = append(paths, u)
		}
	}

	for _, path := range paths {
		status, hdr, body, err := get(path)
		if err != nil {
			t.Logf("GET %s -> transport error: %v", path, err)
			continue
		}
		bad := false
		for k, vs := range hdr {
			for _, v := range vs {
				for i := 0; i < len(v); i++ {
					c := v[i]
					if c != '\t' && (c < 0x20 || c == 0x7f) {
						fmt.Printf("!!! INVALID HEADER BYTE in %s (%s): %q\n", path, k, v)
						bad = true
					}
				}
			}
		}
		fmt.Printf("GET %s -> %d bytes=%d badHdr=%v ct=%q cl=%q enc=%q\n",
			path, status, len(body), bad, hdr.Get("Content-Type"), hdr.Get("Content-Length"), hdr.Get("Content-Encoding"))
	}

	// WebSocket handshake: direct vs through the proxy (KVM video stream).
	diagWebSocket(t, target, p.LocalURL)

	// Optional: drive a headless Chromium against the proxy and dump the DOM
	// (error pages surface as text like ERR_INVALID_RESPONSE).
	if browser := os.Getenv("UNITERM_WEBPROXY_DIAG_BROWSER"); browser != "" {
		ctx := p.LocalURL
		if extra := os.Getenv("UNITERM_WEBPROXY_DIAG_PATH"); extra != "" {
			ctx += extra
		}
		profile := os.Getenv("UNITERM_WEBPROXY_DIAG_PROFILE")
		args := []string{"--headless=new", "--disable-gpu",
			"--ignore-certificate-errors", "--virtual-time-budget=15000"}
		if profile != "" {
			args = append(args, "--user-data-dir="+profile)
		}
		args = append(args, "--dump-dom", ctx)
		cmd := exec.Command(browser, args...)
		out, err2 := cmd.CombinedOutput()
		dump := os.Getenv("UNITERM_WEBPROXY_DIAG_DUMP")
		if dump != "" {
			_ = os.WriteFile(dump, out, 0644)
			fmt.Printf("browser dump written to %s (%d bytes)\n", dump, len(out))
		}
		fmt.Printf("===== BROWSER DUMP (err=%v, %d bytes) =====\n", err2, len(out))
		s := string(out)
		if len(s) > 4000 {
			fmt.Printf("%s\n...[truncated]\n", s[:4000])
		} else {
			fmt.Println(s)
		}
		if strings.Contains(s, "ERR_") {
			re := regexp.MustCompile(`ERR_[A-Z_]+`)
			fmt.Printf("!!! net errors seen: %v\n", re.FindAllString(s, -1))
		}
	}
}
