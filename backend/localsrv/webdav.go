package localsrv

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/webdav"
)

// rootFS serves a WebDAV filesystem rooted at an *os.Root. Unlike webdav.Dir,
// which follows symlinks even when they escape the served tree, every lookup
// here goes through os.Root so containment is enforced at open time (mirroring
// the HTTP file server's sandbox). os.Root returns the same "path escapes from
// parent" error for an escape that http.go maps to a 403-style status.
type rootFS struct {
	root *os.Root
}

// resolve maps a WebDAV '/'-separated name onto a root-relative native path,
// rejecting explicit ".." segments the same way the HTTP handler does. The
// served root itself ("/") maps to ".".
func (r *rootFS) resolve(name string) (string, error) {
	if strings.ContainsRune(name, 0) {
		return "", fs.ErrInvalid
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return "", errTraversal
		}
	}
	rel := strings.TrimPrefix(path.Clean("/"+name), "/")
	if rel == "" {
		return ".", nil
	}
	return filepath.FromSlash(rel), nil
}

func (r *rootFS) Mkdir(_ context.Context, name string, perm os.FileMode) error {
	rel, err := r.resolve(name)
	if err != nil {
		return webdavToggle(err)
	}
	return webdavToggle(r.root.Mkdir(rel, perm))
}

func (r *rootFS) OpenFile(_ context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	rel, err := r.resolve(name)
	if err != nil {
		return nil, webdavToggle(err)
	}
	f, err := r.root.OpenFile(rel, flag, perm)
	if err != nil {
		return nil, webdavToggle(err)
	}
	return f, nil
}

func (r *rootFS) RemoveAll(_ context.Context, name string) error {
	rel, err := r.resolve(name)
	if err != nil {
		return webdavToggle(err)
	}
	// Refuse to remove the root itself.
	if rel == "" || rel == "." {
		return fs.ErrPermission
	}
	return webdavToggle(r.root.RemoveAll(rel))
}

func (r *rootFS) Rename(_ context.Context, oldName, newName string) error {
	oldRel, err := r.resolve(oldName)
	if err != nil {
		return webdavToggle(err)
	}
	newRel, err := r.resolve(newName)
	if err != nil {
		return webdavToggle(err)
	}
	return webdavToggle(r.root.Rename(oldRel, newRel))
}

func (r *rootFS) Stat(_ context.Context, name string) (os.FileInfo, error) {
	rel, err := r.resolve(name)
	if err != nil {
		return nil, webdavToggle(err)
	}
	fi, err := r.root.Lstat(rel)
	if err != nil {
		return nil, webdavToggle(err)
	}
	return fi, nil
}

// webdavToggle normalizes an error so the x/net/webdav handler maps it to a
// stable, non-disclosing status. os.Root reports any containment escape with
// the "path escapes from parent" message, which isRootEscape recognizes;
// explicit ".." requests are flagged by errTraversal. Both collapse to
// fs.ErrNotExist so the handler returns 404 and never reveals whether a path
// exists outside the served root (matching the HTTP file server's policy).
func webdavToggle(err error) error {
	switch {
	case err == nil:
		return nil
	case isRootEscape(err) || err == errTraversal || os.IsNotExist(err):
		return fs.ErrNotExist
	default:
		return err
	}
}

// StartWebDAVServer starts a WebDAV server serving rootDir on port, secured by
// HTTP Basic authentication (username/password). Clients such as Windows File
// Explorer, macOS Finder and RaiDrive can mount rootDir as a network share.
// Returns the server id.
func (m *Manager) StartWebDAVServer(cfg WebDAVConfig) (string, error) {
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return "", fmt.Errorf("invalid port: %d", cfg.Port)
	}
	absRoot, err := filepath.Abs(cfg.RootDir)
	if err != nil {
		return "", fmt.Errorf("invalid root directory: %w", err)
	}
	if err := os.MkdirAll(absRoot, 0o755); err != nil {
		return "", fmt.Errorf("cannot create root directory: %w", err)
	}
	root, err := os.OpenRoot(absRoot)
	if err != nil {
		return "", fmt.Errorf("invalid root directory: %w", err)
	}
	var closeOnce sync.Once
	closeRoot := func() { closeOnce.Do(func() { _ = root.Close() }) }

	id, ctx := m.newServer()
	m.log(ServiceWebDAV, id, fmt.Sprintf("Starting WebDAV server on port %d ...", cfg.Port))

	// Require authentication unless no credentials were configured.
	var authed bool
	user, pass := cfg.Username, cfg.Password
	if user == "" && pass == "" {
		authed = true
	}

	wd := &webdav.Handler{
		FileSystem: &rootFS{root: root},
		LockSystem: webdav.NewMemLS(),
		Logger: func(r *http.Request, herr error) {
			if herr != nil {
				m.log(ServiceWebDAV, id, fmt.Sprintf("%s %s %s: %v", r.RemoteAddr, r.Method, r.URL.Path, herr))
			}
		},
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.log(ServiceWebDAV, id, fmt.Sprintf("%s %s %s", r.RemoteAddr, r.Method, r.URL.Path))
		if !authed {
			u, p, ok := r.BasicAuth()
			if !ok || u != user || p != pass {
				w.Header().Set("WWW-Authenticate", `Basic realm="uniTerm WebDAV"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		}
		wd.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: handler,
	}

	ln, err := listen(ctx, "tcp", srv.Addr)
	if err != nil {
		closeRoot()
		m.finish(id)
		return "", fmt.Errorf("failed to listen on port %d: %w", cfg.Port, err)
	}

	m.setStop(id, func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		closeRoot()
	})

	go func() {
		defer m.finish(id)
		defer closeRoot()
		m.state(ServiceWebDAV, id, true)
		m.log(ServiceWebDAV, id, "WebDAV server started")
		m.log(ServiceWebDAV, id, fmt.Sprintf("WebDAV root: %s", absRoot))
		err := srv.Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			m.log(ServiceWebDAV, id, fmt.Sprintf("WebDAV server error: %v", err))
		}
		m.state(ServiceWebDAV, id, false)
		m.log(ServiceWebDAV, id, "WebDAV server stopped")
	}()

	m.startTimeout(id, ServiceWebDAV, cfg.TimeoutSeconds)
	return id, nil
}
