//go:build fluidui && !server && !android

// Package sidebar implements the dock panels and connection menus.
package sidebar

import (
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Panels struct {
	*workspace.Context
	Workspaces        func() []*workspace.Tab
	AddPane           func(string, session.ConnectionConfig)
	OpenWorkspaceTab  func([]session.ConnectionConfig)
	OpenCompanion     func(string, any)
	Hydrate           func()
	SaveLocalUIState  func()
	SidebarSearch     string
	SidebarTypeFilter string
	ExpandedGroups    map[string]bool
	SelectedConnID    string
	ActiveNoteID      string
	QcSearch          string
	HistorySearch     string
	StartSearch       string
	StartTypeFilter   string
	Favorites         map[string]bool
	Recents           []string
	Shells            []string
}
