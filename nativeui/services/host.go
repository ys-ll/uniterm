//go:build fluidui && !server && !android

package services

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// Host carries access to desktop-only operations. Stores and the window become
// available after service startup, so obtain them at the point of use.
type Host struct {
	Services
	Version                               string
	Preview                               bool
	ConfigureWindow                       func(application.WebviewWindowOptions) application.WebviewWindowOptions
	Window                                func() *application.WebviewWindow
	LocalState                            func() *store.LocalStateStore
	Sessions                              func() *session.SessionManager
	Tunnels                               func() *session.TunnelService
	StoresReady, Quitting, SyncEnabled    func() bool
	ApprovalPending                       func(string) bool
	MCPSettings                           func() store.MCPSettings
	SetEventSink                          func(func(string, []any) bool)
	MarkDeepLinkReady                     func()
	MaterializeIdentity, MaterializeProxy func(session.ConnectionConfig) (session.ConnectionConfig, error)
	SetupTunnel                           func(string, string, *session.ConnectionConfig) error
	CreateDeferredSession                 func(string, session.ConnectionConfig, bool) (*session.SessionInfo, error)
}
