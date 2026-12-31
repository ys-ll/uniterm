//go:build fluidui && fluidpreview && fluiddemo && fluiduitest && darwin && !server

package main

import (
	"testing"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/store"
	desktopapp "github.com/ys-ll/uniterm/nativeui/app"
	"github.com/ys-ll/uniterm/nativeui/preview"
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
		a := NewApp(previewDir)
		var err error
		a.connectionStore, err = store.NewConnectionStore(previewDir)
		if err != nil {
			t.Fatal(err)
		}
		a.initCredentials(previewDir, false)
		a.storesReady.Store(true)
		desktopapp.CheckDemo(t, nativeHost(a))
		locked := credentials.New(previewDir, new(preview.Keys))
		if err = locked.AutoUnlock(); err != nil || locked.Unlocked() {
			t.Fatal("unrelated key store should not open test profile", err)
		}
		t.Log("launch", i+1, "credentialsReady, only Test Files, unrelated store locked")
	}
}
