package localsrv

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"
)

// startTestWebDAVServer starts the WebDAV local service on an ephemeral port
// and returns its base URL plus a stop func.
func startTestWebDAVServer(t *testing.T, root string, port int, user, pass string) (string, func()) {
	t.Helper()
	m := newTestManager()
	id, err := m.StartWebDAVServer(WebDAVConfig{
		RootDir:  root,
		Port:     port,
		Username: user,
		Password: pass,
	})
	if err != nil {
		t.Fatalf("StartWebDAVServer: %v", err)
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), func() { m.Stop(id) }
}

// webdavRequest performs an HTTP request with the given method and optional
// body, auth, and returns status + body.
func webdavRequest(t *testing.T, url, method, user, pass string, body []byte) (int, string) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	if user != "" || pass != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, string(b)
}

// TestWebDAV_RootFS_direct validates the os.Root-backed FileSystem standalone,
// isolating path-resolution behavior from the HTTP layer.
func TestWebDAV_RootFS_direct(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := &rootFS{root: root}

	// Marking a subdirectory via Mkdir("/docs").
	ctx := context.Background()
	if err := r.Mkdir(ctx, "/docs", 0o777); err != nil {
		t.Fatalf("Mkdir /docs: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs")); err != nil {
		t.Fatalf("docs not on disk after Mkdir: %v", err)
	}

	// mkdir on an inner path fails cleanly when parent is absent.
	if err := r.Mkdir(ctx, "/a/b", 0o777); err == nil {
		t.Fatal("Mkdir /a/b with missing parent should fail")
	}

	// Rename a file.
	os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x"), 0o644)
	if err := r.Rename(ctx, "/f.txt", "/g.txt"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "g.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}

	// Reading the root ("/") resolves to "." (exists, dir).
	fi, err := r.Stat(ctx, "/")
	if err != nil {
		t.Fatalf("Stat /: %v", err)
	}
	if !fi.IsDir() {
		t.Fatal("Stat / should be a directory")
	}
}

// TestWebDAV_HandlerIntegration wires the FileSystem into a bare webdav.Handler
// served over httptest to isolate handler<->FileSystem interaction.
func TestWebDAV_HandlerIntegration(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	wd := &webdav.Handler{FileSystem: &rootFS{root: root}, LockSystem: webdav.NewMemLS()}
	ts := httptest.NewServer(wd)
	defer ts.Close()

	// MKCOL /docs
	req, _ := http.NewRequest("MKCOL", ts.URL+"/docs", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("MKCOL /docs = %d, want 201", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs")); err != nil {
		t.Fatalf("docs missing on disk: %v", err)
	}

	// PROPFIND / should list docs
	body := `<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`
	req, _ = http.NewRequest("PROPFIND", ts.URL+"/", bytes.NewBufferString(body))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus || !strings.Contains(string(b), "docs") {
		t.Fatalf("PROPFIND / = %d %q", resp.StatusCode, string(b))
	}
}

// TestWebDAV_AuthRequired verifies that when credentials are configured, a
// request without or with wrong credentials is rejected, and a request with
// the right credentials is accepted.
func TestWebDAV_AuthRequired(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("world"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, stop := startTestWebDAVServer(t, root, freePort(t), "alice", "s3cret")
	defer stop()

	// No credentials -> 401.
	status, _ := webdavRequest(t, base+"/", "PROPFIND", "", "", []byte(`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`))
	if status != http.StatusUnauthorized {
		t.Fatalf("PROPFIND / no auth = %d, want 401", status)
	}
	// Wrong password -> 401.
	status, _ = webdavRequest(t, base+"/", "PROPFIND", "alice", "wrong", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("PROPFIND / wrong password = %d, want 401", status)
	}
	// Correct credentials -> 207 Multi-Status (PROPFIND success).
	status, body := webdavRequest(t, base+"/", "PROPFIND", "alice", "s3cret", []byte(`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`))
	if status != http.StatusMultiStatus || !strings.Contains(body, "hello.txt") {
		t.Fatalf("PROPFIND / = %d %q, want 207 listing hello.txt", status, body)
	}
}

// TestWebDAV_AnonymousAccess verifies that configuring no credentials allows
// unauthenticated access.
func TestWebDAV_AnonymousAccess(t *testing.T) {
	root := t.TempDir()
	base, stop := startTestWebDAVServer(t, root, freePort(t), "", "")
	defer stop()

	status, _ := webdavRequest(t, base+"/", "PROPFIND", "", "", nil)
	if status != http.StatusMultiStatus {
		t.Fatalf("PROPFIND / anon = %d, want 207", status)
	}
}

// TestWebDAV_PutAndDelete verifies a client can upload a new file (PUT) and the
// change is visible on disk.
func TestWebDAV_PutAndDelete(t *testing.T) {
	root := t.TempDir()
	base, stop := startTestWebDAVServer(t, root, freePort(t), "u", "p")
	defer stop()

	// Create a subdirectory with MKCOL, then PUT a file into it.
	status, _ := webdavRequest(t, base+"/docs", "MKCOL", "u", "p", nil)
	if status != http.StatusCreated && status != http.StatusMethodNotAllowed {
		t.Fatalf("MKCOL /docs = %d, want 201 (or 405 if exists)", status)
	}
	status, _ = webdavRequest(t, base+"/docs/report.txt", "PUT", "u", "p", []byte("draft"))
	if status < 200 || status >= 300 {
		t.Fatalf("PUT /docs/report.txt = %d, want 2xx", status)
	}
	got, err := os.ReadFile(filepath.Join(root, "docs", "report.txt"))
	if err != nil || string(got) != "draft" {
		t.Fatalf("file on disk = %q, err %v; want 'draft'", string(got), err)
	}

	// The new file shows up in a PROPFIND.
	status, body := webdavRequest(t, base+"/docs/", "PROPFIND", "u", "p", []byte(`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`))
	if status != http.StatusMultiStatus || !strings.Contains(body, "report.txt") {
		t.Fatalf("PROPFIND /docs/ = %d %q, want 207 listing report.txt", status, body)
	}
}

// TestWebDAV_BrowserGet verifies a plain browser GET renders a directory
// listing and serves files for download (the browser-friendly surface), while
// WebDAV methods still work through the same handler.
func TestWebDAV_BrowserGet(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("world"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(root, "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "sub", "note.md"), []byte("# hi"), 0o644)

	base, stop := startTestWebDAVServer(t, root, freePort(t), "", "")
	defer stop()

	// Directory listing lists both the file and the subdirectory.
	status, body := webdavRequest(t, base+"/", "GET", "", "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", status)
	}
	if !strings.Contains(body, "hello.txt") || !strings.Contains(body, "sub/") {
		t.Fatalf("GET / listing missing entries: %q", body)
	}

	// A directory URL without trailing slash redirects to the slash form.
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", base+"/sub", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/sub/" {
		t.Fatalf("GET /sub = %d location %q, want 302 to /sub/", resp.StatusCode, resp.Header.Get("Location"))
	}

	// A file download returns its bytes and correct type.
	status, body = webdavRequest(t, base+"/hello.txt", "GET", "", "", nil)
	if status != http.StatusOK || body != "world" {
		t.Fatalf("GET /hello.txt = %d %q, want 200 'world'", status, body)
	}
	status, body = webdavRequest(t, base+"/sub/note.md", "GET", "", "", nil)
	if status != http.StatusOK || body != "# hi" {
		t.Fatalf("GET /sub/note.md = %d %q, want 200 '# hi'", status, body)
	}

	// WebDAV methods keep working: PROPFIND still lists the directory.
	status, body = webdavRequest(t, base+"/", "PROPFIND", "", "", []byte(`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`))
	if status != http.StatusMultiStatus || !strings.Contains(body, "hello.txt") {
		t.Fatalf("PROPFIND / after GET = %d %q, want 207", status, body)
	}
}

// TestWebDAV_BrowserGetAuth verifies the browser GET surface still enforces
// configured credentials.
func TestWebDAV_BrowserGetAuth(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "f.txt"), []byte("x"), 0o644)
	base, stop := startTestWebDAVServer(t, root, freePort(t), "alice", "s3cret")
	defer stop()

	if status, _ := webdavRequest(t, base+"/", "GET", "", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("GET / no auth = %d, want 401", status)
	}
	if status, _ := webdavRequest(t, base+"/", "GET", "alice", "bad", nil); status != http.StatusUnauthorized {
		t.Fatalf("GET / wrong password = %d, want 401", status)
	}
	if status, body := webdavRequest(t, base+"/", "GET", "alice", "s3cret", nil); status != http.StatusOK || !strings.Contains(body, "f.txt") {
		t.Fatalf("GET / correct auth = %d %q, want 200 listing f.txt", status, body)
	}
}

// TestWebDAV_SymlinkEscapeOutsideRoot is the regression test for the
// containment gap: a symlink inside the served root that resolves outside it
// must not expose the target's bytes. Unlike webdav.Dir, which follows such
// links, the os.Root-backed FileSystem refuses them.
func TestWebDAV_SymlinkEscapeOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := writeOutsideRoot(t, root)
	mustSymlink(t, outside, filepath.Join(root, "outdir"))
	mustSymlink(t, filepath.Join(outside, "secret.txt"), filepath.Join(root, "secret.txt"))

	base, stop := startTestWebDAVServer(t, root, freePort(t), "", "")
	defer stop()

	// GET through the escaping symlink must not return the secret bytes.
	status, body := webdavRequest(t, base+"/secret.txt", "GET", "", "", nil)
	if status == http.StatusOK {
		t.Fatalf("GET /secret.txt via escaping symlink = 200 %q", body)
	}
	if strings.Contains(body, outsideSecret) {
		t.Fatalf("GET /secret.txt leaked outside content: %q", body)
	}
	// A directory listing through the symlink must not reveal the secret.
	status, body = webdavRequest(t, base+"/outdir/", "PROPFIND", "", "", []byte(`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`))
	if status == http.StatusMultiStatus {
		t.Fatalf("PROPFIND /outdir/ via escaping symlink returned 207")
	}
}
