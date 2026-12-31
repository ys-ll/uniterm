package main

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestFluidUIPreviewIsolation(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "preview")
	kc := memKeychainStub{entries: map[string]string{}}
	original := credentials.New(src, kc)
	if err := original.Setup(credentials.ModeKeychain, ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"settings.json", "quickCommands.json", "tunnels.json", "local_state.json", "terminal-history.json"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cs, err := store.NewConnectionStore(src)
	if err != nil {
		t.Fatal(err)
	}
	cs.SetPasswordStore(original)
	if err := cs.Save(session.ConnectionStoreData{Connections: []session.ConnectionConfig{{ID: "id", AuthType: "password", Password: "fake-test-only"}}}); err != nil {
		t.Fatal(err)
	}
	before, err := profileHashes(src)
	if err != nil {
		t.Fatal(err)
	}
	keys := maps.Clone(kc.entries)
	if err := clonePreview(src, dst); err != nil {
		t.Fatal(err)
	}
	ro := previewKeys{kc, original.DirHash(), credentials.New(dst, nil).DirHash()}
	copyCred := credentials.New(dst, ro)
	if err := copyCred.AutoUnlock(); err != nil {
		t.Fatal(err)
	}
	other, err := store.NewConnectionStore(dst)
	if err != nil {
		t.Fatal(err)
	}
	other.SetPasswordStore(copyCred)
	data, err := other.Load()
	if err != nil || len(data.Connections) != 1 || data.Connections[0].Password != "fake-test-only" {
		t.Fatal("test credential not preserved")
	}
	data.Connections[0].Name = "test edit"
	if err := other.Save(data); err != nil {
		t.Fatal(err)
	}
	if err := clonePreview(src, dst); err != nil {
		t.Fatal(err)
	}
	if d, err := other.Load(); err != nil || len(d.Connections) != 1 || d.Connections[0].Name != "test edit" {
		t.Fatal("test edit overwritten")
	}
	if ro.Set("key", "value") == nil || ro.Delete("key") == nil {
		t.Fatal("keychain writable")
	}
	after, err := profileHashes(src)
	if err != nil || !maps.Equal(before, after) || !maps.Equal(keys, kc.entries) {
		t.Fatal("source changed")
	}
	if err := clonePreview(src, src); err == nil {
		t.Fatal("allowed self copy")
	}
	if err := os.Remove(filepath.Join(dst, "connections.json")); err != nil {
		t.Fatal(err)
	}
	if err := clonePreview(src, dst); err == nil {
		t.Fatal("missing data must not trigger a silent reset")
	}
}
