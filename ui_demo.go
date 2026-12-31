//go:build fluidui && fluidpreview && fluiddemo && darwin && !server

package main

import (
	"encoding/json"
	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/session"
	"os"
	"path/filepath"
)

// Only the dedicated demo build creates a new disposable profile.
// It never tries to open the user's store or a previous demo directory.
func init() { prepareDemo = newDemoProfile }

type demoKeys struct{ name, value string }

func (k *demoKeys) Get(name string) (string, error) {
	if name != k.name {
		return "", credentials.ErrKeychainNotFound
	}
	return k.value, nil
}
func (k *demoKeys) Set(name, value string) error {
	if k.name != "" {
		return errPreview
	}
	k.name, k.value = name, value
	return nil
}
func (*demoKeys) Delete(string) error     { return errPreview }
func (*demoKeys) List() ([]string, error) { return nil, errPreview }

func newDemoProfile() error {
	dir, err := os.MkdirTemp("", "uniterm-test-files-")
	if err != nil {
		return err
	}
	left, right := filepath.Join(dir, "left"), filepath.Join(dir, "right")
	for _, path := range []string{left, right} {
		if err = os.Mkdir(path, 0700); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(left, "preview.txt"), []byte("FluidUI Demo\n"), 0600); err != nil {
		return err
	}
	data := session.ConnectionStoreData{Groups: []session.ConnectionGroup{}, Connections: []session.ConnectionConfig{{ID: "demo-local", Name: "Test Files", Type: "local-file", LocalDir: left, Cwd: right}}}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "connections.json"), raw, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"theme":"dark","language":"zh-CN","terminal":{"fontSize":14,"showLineNumbers":true}}`), 0600); err != nil {
		return err
	}
	keys := new(demoKeys)
	if err = credentials.New(dir, keys).Setup(credentials.ModeKeychain, ""); err != nil {
		return err
	}
	demoKeychain = keys
	previewSource, previewDir = dir, dir
	return nil
}
