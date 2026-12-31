//go:build fluidui && !server && !android

package workspace

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/i18n"
	"github.com/ys-ll/uniterm/nativeui/services"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

// Context holds live state shared by the shell and tab components.
// Updates happen on the UI thread, except for snapshots guarded by StoreMu.
type Context struct {
	Actions
	App               *services.Host
	Desktop           *application.App
	UI                *fluidui.UI
	I18n              *i18n.Bundle
	Palette           uitheme.Palette
	Settings          store.AppSettings
	StoreWrite        sync.Mutex
	StoreMu           sync.RWMutex
	Connections       []session.ConnectionConfig
	Groups            []session.ConnectionGroup
	ActiveTabID       string
	PanelToggleLayout string
	SidebarWidth      float64
	ModalReturn       func()
	ModalGeneration   uint64
	ActiveDialogID    string
}

func (c *Context) T(key string, kv ...any) string { return c.I18n.T(key, kv...) }

// Actions are implemented by the shell. Components do not import the shell.
type Actions interface {
	CloseModal()
	ConfirmAction(title, target string, run func())
	EditShortcut(id, label string)
	MenuItem(value, key string, icon lucide.Icon, children ...fluidui.SelectOption) fluidui.SelectOption
	Metrics() components.Metrics
	OpenConnection(cfg session.ConnectionConfig)
	Post(fn func())
	RenderActiveTab()
	RenderHeader()
	RenderRightDock()
	RenderSidebar()
	SaveAndApplySettings()
	SetPanelToggleLayout(string)
	SendToActiveTerminal(cmd string)
	Shortcut(id string) store.KeyBinding
	ShowCheckUpdateDialog()
	ShowModal(id, title, desc string, widthPx float64, body fluidui.Element, footer fluidui.Element)
	Toast(title, desc string, variant fluidui.Variant)
	UpsertConnection(c session.ConnectionConfig) error
	UpsertGroup(g session.ConnectionGroup) error
	CurrentTab() *Tab
}

// Tab is the state owned by one tab and shared with its content.
type Tab struct {
	Broadcast                            bool
	StartGroupID                         string
	StartLayoutOpen, FoldRecent, FoldAll bool
	Closed                               bool
	Generation                           uint64

	ID           string
	Type         string
	Title        string
	Conn         *session.ConnectionConfig
	SessionID    string
	Status       session.SessionStatus
	StatusErr    string
	RemoteDistro string
	CWD          string
	ProxyAddr    string
	WebProxyID   string
	WebURL       string
}

// Page binds a content component to the lifetime of its owning tab.
type Page struct {
	*Context
	*Tab
	AttachSession func(*session.SessionInfo) bool
}

func (c *Context) ActiveType() string {
	if t := c.CurrentTab(); t != nil {
		return t.Type
	}
	return ""
}
