//go:build fluidui && fluidpreview && fluiddemo && darwin && !server

package preview

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/session"
)

// Only the dedicated demo build creates a new disposable profile.
// It never tries to open the user's store or a previous demo directory.

var ErrReadOnly = errors.New("demo keychain is read-only")

type Keys struct{ name, value string }

func (k *Keys) Get(name string) (string, error) {
	if name != k.name {
		return "", credentials.ErrKeychainNotFound
	}
	return k.value, nil
}

func (k *Keys) Set(name, value string) error {
	if k.name != "" {
		return ErrReadOnly
	}
	k.name, k.value = name, value
	return nil
}

func (*Keys) Delete(string) error     { return ErrReadOnly }
func (*Keys) List() ([]string, error) { return nil, ErrReadOnly }

func NewDemoProfile() (dir string, keychain credentials.Keychain, err error) {
	dir, err = os.MkdirTemp("", "uniterm-test-files-")
	if err != nil {
		return "", nil, err
	}
	left, right := filepath.Join(dir, "left"), filepath.Join(dir, "right")
	for _, path := range []string{left, right} {
		if err = os.Mkdir(path, 0700); err != nil {
			return "", nil, err
		}
	}
	if err = os.WriteFile(filepath.Join(left, "preview.txt"), []byte("FluidUI Demo\n"), 0600); err != nil {
		return "", nil, err
	}
	data := session.ConnectionStoreData{Groups: []session.ConnectionGroup{}, Connections: []session.ConnectionConfig{{ID: "demo-local", Name: "Test Files", Type: "local-file", LocalDir: left, Cwd: right}}}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", nil, err
	}
	if err = os.WriteFile(filepath.Join(dir, "connections.json"), raw, 0600); err != nil {
		return "", nil, err
	}
	if err = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"theme":"dark","language":"zh-CN","terminal":{"fontSize":14,"showLineNumbers":true}}`), 0600); err != nil {
		return "", nil, err
	}
	keys := new(Keys)
	if err = credentials.New(dir, keys).Setup(credentials.ModeKeychain, ""); err != nil {
		return "", nil, err
	}
	return dir, keys, nil
}

func init() { Demo = NewDemoProfile }
