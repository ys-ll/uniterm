//go:build fluidui && !server && !android

package app

import (
	"encoding/json"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

func (n *NativeUI) bootstrapStores() {
	for i := 0; i < 60; i++ {
		if n.App.StoresReady() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !n.credentialsReady() {
		n.Post(func() { n.openCompanion("", nil) })
		return
	}
	n.Post(n.hydrate)
}

func (n *NativeUI) hydrate() {
	n.reloadStoreData()
	n.applyThemeFromSettings()
	// Refresh Start tab title after locale loads
	for _, t := range n.tabs {
		if t.Type == tabTypeStart {
			t.Title = n.T("startTab.defaultName")
		}
	}
	n.RenderHeader()
	n.RenderSidebar()
	n.RenderActiveTab()
	n.RenderRightDock()
	n.renderBottomDock()
	// Notify deep-link queue that the native UI is ready
	n.App.MarkDeepLinkReady()
}

func (n *NativeUI) reloadStoreData() {
	if s, err := n.App.LoadSettings(); err == nil {
		n.StoreMu.Lock()
		n.Settings = s
		n.I18n.SetLanguage(s.Language)
		n.Palette = uitheme.Resolve(s, systemPrefersDark)
		n.StoreMu.Unlock()
	}
	if data, err := n.App.LoadConnections(); err == nil {
		n.StoreMu.Lock()
		n.Connections = data.Connections
		n.Groups = data.Groups
		n.StoreMu.Unlock()
	} else {
		n.Toast(n.T("header.connections"), err.Error(), fluidui.Destructive)
	}
	favs := n.App.GetFavoriteConnections()
	m := make(map[string]bool, len(favs))
	for _, id := range favs {
		m[id] = true
	}
	recents := n.App.GetRecentConnections()
	shells := n.App.GetAvailableShells()
	if n.App.LocalState() != nil {
		if ls, err := n.App.LocalState().Load(); err == nil {
			n.StoreMu.Lock()
			n.PanelToggleLayout = ls.PanelToggleLayout
			if !n.bottomDockExplicit && ls.NativeDockVisible != nil {
				n.bottomDockExplicit = true
				n.BottomPanelVisible = *ls.NativeDockVisible
			}
			if ls.CommandSendAppendEnter != nil {
				n.CommandAppend = *ls.CommandSendAppendEnter
			}
			if ls.SidebarWidth >= 200 && ls.SidebarWidth <= 500 {
				n.SidebarWidth = float64(ls.SidebarWidth)
			}
			if ls.AISidebarWidth >= 280 && ls.AISidebarWidth <= 700 {
				n.RightPanelWidth = float64(ls.AISidebarWidth)
			}
			n.StoreMu.Unlock()
		}
	}
	n.StoreMu.Lock()
	n.panels.Favorites = m
	n.panels.Recents = recents
	n.panels.Shells = shells
	n.StoreMu.Unlock()
}

func (n *NativeUI) UpsertConnection(c session.ConnectionConfig) error {
	n.StoreWrite.Lock()
	defer n.StoreWrite.Unlock()
	data, err := n.App.LoadConnections()
	if err != nil {
		return err
	}
	replaced := false
	for i := range data.Connections {
		if data.Connections[i].ID == c.ID {
			data.Connections[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		data.Connections = append(data.Connections, c)
	}
	if err := n.App.SaveConnections(data); err != nil {
		return err
	}
	n.StoreMu.Lock()
	n.Connections = append([]session.ConnectionConfig(nil), data.Connections...)
	n.StoreMu.Unlock()
	return nil
}

func (n *NativeUI) UpsertGroup(g session.ConnectionGroup) error {
	n.StoreWrite.Lock()
	defer n.StoreWrite.Unlock()
	data, err := n.App.LoadConnections()
	if err != nil {
		return err
	}
	replaced := false
	for i := range data.Groups {
		if data.Groups[i].ID == g.ID {
			data.Groups[i] = g
			replaced = true
			break
		}
	}
	if !replaced {
		data.Groups = append(data.Groups, g)
	}
	if err := n.App.SaveConnections(data); err != nil {
		return err
	}
	n.StoreMu.Lock()
	n.Groups = append([]session.ConnectionGroup(nil), data.Groups...)
	n.StoreMu.Unlock()
	return nil
}

func (n *NativeUI) SaveAndApplySettings() {
	// The store re-decodes settings into its argument while preparing a save.
	// Snapshot on the UI thread so neither nested pointers nor mutable maps
	// are shared with the writer.
	raw, err := json.Marshal(n.Settings)
	if err != nil {
		n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
		return
	}
	// Rapid clicks must reach disk in order. A mutex inside the store protects
	// each write but cannot order goroutines created by consecutive UI events.
	previous := n.settingsSaveDone
	done := make(chan struct{})
	n.settingsSaveDone = done
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		var snapshot store.AppSettings
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		if err := n.App.SaveSettings(snapshot); err != nil {
			n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
		}
	}()
	n.applyThemeFromSettings()
	n.RenderHeader()
	n.RenderSidebar()
	n.RenderActiveTab()
	n.renderBottomDock()
	n.RenderRightDock()
}
