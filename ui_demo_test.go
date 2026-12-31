//go:build fluidui && fluidpreview && fluiddemo && darwin && !server

package main

import (
	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/store"
	"os"
	"testing"
)

func TestDemoLaunch(t *testing.T) {
	oldDir, oldSource, oldKeys := previewDir, previewSource, demoKeychain
	defer func() { previewDir, previewSource, demoKeychain = oldDir, oldSource, oldKeys }()
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	var last string
	for i := 0; i < 2; i++ {
		if err := preparePreview(); err != nil {
			t.Fatal(err)
		}
		if previewDir == last {
			t.Fatal("demo reused prior data")
		}
		last = previewDir
		n := auditUI(t)
		var err error
		n.app.connectionStore, err = store.NewConnectionStore(previewDir)
		if err != nil {
			t.Fatal(err)
		}
		n.app.initCredentials(previewDir, false)
		n.app.storesReady.Store(true)
		if !n.credentialsReady() {
			t.Fatal("unlock dialog would open")
		}
		data, err := n.app.LoadConnections()
		if err != nil || len(data.Connections) != 1 || data.Connections[0].Name != "Test Files" {
			t.Fatal("fixture", err)
		}
		n.bootstrapStores()
		n.ui.Flush()
		auditLayout(t, n, 1400, 900)
		if len(n.connections) != 1 || n.connections[0].ID != "demo-local" {
			t.Fatal("sidebar did not hydrate from fresh demo profile")
		}
		if n.companion != nil {
			t.Fatal("unexpected window")
		}
		if _, err = os.Stat(data.Connections[0].LocalDir + "/preview.txt"); err != nil {
			t.Fatal(err)
		}
		locked := credentials.New(previewDir, new(demoKeys))
		if err = locked.AutoUnlock(); err != nil || locked.Unlocked() {
			t.Fatal("unrelated key store should not open test profile", err)
		}
		t.Log("launch", i+1, "credentialsReady, only Test Files, unrelated store locked")
	}
}
