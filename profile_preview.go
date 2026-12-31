package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/store"
)

// Set only by the FluidUI test build before any UI or store starts.
var previewBuild bool
var previewSource, previewDir string
var errPreview = errors.New("isolated preview: changing credentials or data directory is disabled")

func appDataDir() (store.DataDir, error) {
	if previewDir != "" {
		return store.DataDir{Path: previewDir, Type: "custom"}, nil
	}
	return store.ResolveDataDir()
}

var prepareDemo func() error
var demoKeychain credentials.Keychain

func preparePreview() error {
	if prepareDemo != nil {
		return prepareDemo()
	}
	dd, err := store.ResolveDataDir()
	if err != nil {
		return err
	}
	src, err := store.DefaultDataDir()
	if err != nil {
		return err
	}
	if dd.Path != src || dd.FirstRun || dd.Upgrade {
		return errors.New("preview requires an initialized default profile")
	}
	dst := src + "-FluidUI-Preview"
	if err := clonePreview(src, dst); err != nil {
		return err
	}
	previewSource, previewDir = src, dst
	return nil
}

func profileHashes(root string) (map[string][32]byte, error) {
	hashes := map[string][32]byte{}
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("preview: unsupported entry %s", name)
		}
		f, err := os.Open(filepath.Join(root, name))
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err = io.Copy(h, f); err != nil {
			return err
		}
		hashes[name] = [32]byte(h.Sum(nil))
		return nil
	})
	return hashes, err
}

// Publish a complete verified snapshot atomically. Never refresh over test edits.
func clonePreview(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() || dataDirContains(src, dst) {
		return errPreview
	}
	check := func(dir string) error {
		for _, name := range []string{"credentials.meta", "connections.json", "settings.json"} {
			fi, err := os.Lstat(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			if !fi.Mode().IsRegular() || fi.Size() == 0 {
				return errPreview
			}
		}
		return nil
	}
	if d, err := os.Lstat(dst); err == nil {
		if !d.IsDir() || os.SameFile(info, d) || (runtime.GOOS != "windows" && d.Mode().Perm()&0077 != 0) {
			return errPreview
		}
		marker, err := os.ReadFile(filepath.Join(dst, ".fluid-preview"))
		if err != nil || string(marker) != src {
			return errPreview
		}
		return check(dst)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := check(src); err != nil {
		return err
	}
	before, err := profileHashes(src)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), ".uniterm-preview-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = os.CopyFS(tmp, os.DirFS(src)); err != nil {
		return err
	}
	for _, dir := range []string{tmp, src} {
		after, err := profileHashes(dir)
		if err != nil {
			return err
		}
		if !maps.Equal(before, after) {
			return errors.New("profile changed during preview copy, retry")
		}
	}
	if err = os.WriteFile(filepath.Join(tmp, ".fluid-preview"), []byte(src), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// Keep the original key in the OS keychain. Only look up the two directory-
// scoped entries for this profile. Do not enumerate, migrate or delete keys.
type previewKeys struct {
	source   credentials.Keychain
	from, to string
}

func (k previewKeys) Get(name string) (string, error) {
	for _, prefix := range []string{"keychain-key/", "master-key/"} {
		if name == prefix+k.to {
			return k.source.Get(prefix + k.from)
		}
	}
	return "", errPreview
}
func (previewKeys) Set(string, string) error { return errPreview }
func (previewKeys) Delete(string) error      { return errPreview }
func (previewKeys) List() ([]string, error)  { return nil, errPreview }

type previewLegacy struct{ store.LegacyPasswordSource }

func (previewLegacy) DeletePassword(string) error { return errPreview }
