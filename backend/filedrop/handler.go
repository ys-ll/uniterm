// Package filedrop stages desktop browser File objects without asking WebView2
// to expose their native paths (archive drag sources can fail that permission check).
package filedrop

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const URL = "/api/desktop/file-drop"

// Handler keeps successful drops until the caller removes root on app exit.
// Transfers are asynchronous and failed tasks may still need their files for retry.
func Handler(root string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != URL {
			next.ServeHTTP(w, r)
			return
		}
		// A custom header prevents cross-origin HTML forms from staging files.
		if r.Method != http.MethodPost || r.Header.Get("X-UniTerm-File-Drop") != "1" {
			http.Error(w, "invalid file drop request", http.StatusForbidden)
			return
		}
		paths, err := stage(r, root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(paths)
	})
}

func stage(r *http.Request, root string) (paths []string, err error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(root, "drop-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	tops := map[string]bool{}
	pending := ""
	for {
		part, nextErr := reader.NextPart()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return nil, nextErr
		}
		switch part.FormName() {
		case "path", "directory":
			if pending != "" {
				return nil, fmt.Errorf("missing dropped file content")
			}
			data, readErr := io.ReadAll(io.LimitReader(part, 4097))
			if readErr != nil {
				return nil, readErr
			}
			rel := string(data)
			if len(data) > 4096 || !validPath(rel) {
				return nil, fmt.Errorf("invalid dropped file name")
			}
			top := strings.SplitN(rel, "/", 2)[0]
			if !tops[top] {
				tops[top] = true
				paths = append(paths, filepath.Join(dir, top))
			}
			if part.FormName() == "directory" {
				if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(rel)), 0700); err != nil {
					return nil, err
				}
			} else {
				pending = rel
			}
		case "file":
			if pending == "" || part.FileName() != path.Base(pending) {
				return nil, fmt.Errorf("missing or mismatched dropped file name")
			}
			dst := filepath.Join(dir, filepath.FromSlash(pending))
			if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
				return nil, err
			}
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return nil, err
			}
			_, copyErr := io.Copy(f, part)
			closeErr := f.Close()
			if copyErr != nil {
				return nil, copyErr
			}
			if closeErr != nil {
				return nil, closeErr
			}
			pending = ""
		default:
			return nil, fmt.Errorf("unexpected file drop field")
		}
		if err := part.Close(); err != nil {
			return nil, err
		}
	}
	if pending != "" || len(paths) == 0 {
		return nil, fmt.Errorf("incomplete file drop")
	}
	return paths, nil
}

func validPath(rel string) bool {
	if !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:<>\"|?*\x00") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}
