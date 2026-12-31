package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnreadableProfileIsNotEmpty(t *testing.T) {
	dir := t.TempDir()
	identities, err := NewIdentityStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	proxies, err := NewProxyStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ai, err := NewAIConfigStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for file, read := range map[string]func() error{
		identityStoreFileName: func() error { _, e := identities.Load(); return e },
		proxyStoreFileName:    func() error { _, e := proxies.Load(); return e },
		aiConfigFileName:      func() error { _, e := ai.Load(); return e },
		settingsFileName:      func() error { _, e := settings.Load(); return e },
		tunnelsFileName:       func() error { _, e := NewTunnelStore(dir).Load(); return e },
		localStateFileName:    func() error { _, e := NewLocalStateStore(dir).Load(); return e },
	} {
		t.Run(file, func(t *testing.T) {
			if e := read(); e != nil {
				t.Fatal("new profile", e)
			}
			if e := os.Mkdir(filepath.Join(dir, file), 0700); e != nil {
				t.Fatal(e)
			}
			if e := read(); e == nil {
				t.Fatal("read error treated as empty profile")
			}
		})
	}
}
