//go:build fluidui && fluidpreview && fluiduitest && !server && !android

package main

import (
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui"
	desktopapp "github.com/ys-ll/uniterm/nativeui/app"
)

// Exercise the real desktop adapter against disposable stores.
func integrationHost(t *testing.T, codec store.PasswordStore) *nativeui.Host {
	t.Helper()
	dir := t.TempDir()
	a := NewApp(dir)
	a.dataDir = dir
	a.ctx = t.Context()
	a.sessionManager = session.NewSessionManager()
	var e error
	a.connectionStore, e = store.NewConnectionStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	a.connectionStore.SetPasswordStore(codec)
	a.settingsStore, e = store.NewSettingsStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	a.skillsStore = store.NewSkillsStore(t.TempDir())
	a.commandsStore = store.NewCommandsStore(t.TempDir())
	identityDir := t.TempDir()
	a.identityStore, e = store.NewIdentityStore(identityDir)
	if e != nil {
		t.Fatal(e)
	}
	a.proxyStore, e = store.NewProxyStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a.tunnelStore = store.NewTunnelStore(t.TempDir())
	a.aiConfigStore, e = store.NewAIConfigStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a.identityStore.SetPasswordStore(codec)
	a.proxyStore.SetPasswordStore(codec)
	a.tunnelStore.SetPasswordStore(codec)
	a.aiConfigStore.SetPasswordStore(codec)
	return nativeHost(a)
}

func TestCapture(t *testing.T) {
	desktopapp.RunCapture(t, integrationHost, serverMCPClientProcessEnabled())
}

func TestFluidUIOverviewRetry(t *testing.T) { desktopapp.RunFluidUIOverviewRetry(t, integrationHost) }

func TestFluidUINativeProtocols(t *testing.T) {
	desktopapp.RunFluidUINativeProtocols(t, integrationHost)
}

func TestFluidUINativeDesktop(t *testing.T) { desktopapp.RunFluidUINativeDesktop(t, integrationHost) }
