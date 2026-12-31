//go:build fluidui && !server && !android

// Package app wires desktop events and tab lifecycles to native components.
package app

import (
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"
	"github.com/ys-ll/uniterm/assets/fonts"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
	chat "github.com/ys-ll/uniterm/nativeui/components/ai"
	"github.com/ys-ll/uniterm/nativeui/components/browser"
	"github.com/ys-ll/uniterm/nativeui/components/containers"
	"github.com/ys-ll/uniterm/nativeui/components/database"
	"github.com/ys-ll/uniterm/nativeui/components/desktop"
	"github.com/ys-ll/uniterm/nativeui/components/files"
	"github.com/ys-ll/uniterm/nativeui/components/header"
	"github.com/ys-ll/uniterm/nativeui/components/monitor"
	"github.com/ys-ll/uniterm/nativeui/components/settings"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/components/start"
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
	"github.com/ys-ll/uniterm/nativeui/components/tools"
	"github.com/ys-ll/uniterm/nativeui/i18n"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

// Tab types matching frontend/src/App.vue 1:1.
const (
	tabTypeStart         = "start"
	tabTypeTerminal      = "terminal"
	tabTypeWorkspace     = "workspace"
	tabTypeSFTP          = "sftp"
	tabTypeDatabase      = "database"
	tabTypeRedis         = "redis"
	tabTypeMongoDB       = "mongodb"
	tabTypeElasticsearch = "elasticsearch"
	tabTypeContainer     = "container"
	tabTypeK8s           = "k8s"
	tabTypeMonitor       = "monitor"
	tabTypeSettings      = "settings"
	tabTypeTools         = "tools"
	tabTypeRDP           = "rdp"
	tabTypeVNC           = "vnc"
	tabTypeSPICE         = "spice"
	tabTypeX11Desktop    = "x11-desktop"
	tabTypeWeb           = "web"
)

type uiTab struct {
	workspace.Tab
	terminalView            *terminalView
	vertical, linkWhenReady bool
	locked                  bool

	// Tab-specific retained controllers
	termCtrl      *terminal.Tab
	desktopCtrl   *desktop.Tab
	sftpCtrl      *files.Tab
	companionSFTP *files.Tab
	dbCtrl        *database.Tab
	contCtrl      *containers.Tab
	k8sCtrl       *containers.K8sTab
	monCtrl       *monitor.Tab
	toolsCtrl     *tools.Tab
	settingsCtrl  *settings.Tab
	webviewCtrl   *browser.Tab
	wsPanes       []*terminal.Tab
}

// NativeUI owns the complete FluidUI application state and retained widget tree.
type NativeUI struct {
	workspace.Context
	shownTerminal *uiTab
	view          *window.View
	toaster       *fluidui.Toaster

	settingsSaveDone <-chan struct{}
	panels           *sidebar.Panels
	home             *start.Page

	// Tabs & Sessions
	tabs            []*uiTab
	tabStrip        header.StripState
	sessionToTab    map[string]*uiTab
	terminalBySess  map[string]*terminal.Tab
	companionBySess map[string]*files.Tab

	sidebar.State
	docks              *sidebar.Docks
	bottomDockExplicit bool
	layoutSaveDone     chan struct{}
	overview           monitor.Overview
	lastPane           *terminal.Tab
	rightActiveView    string
	frameless          bool
	systemTitleBar     bool

	// Panel controllers
	aiCtrl *chat.Panel

	companion        *application.WebviewWindow
	companionReady   bool
	waiting          []*application.CustomEvent
	terminalIDs      sync.Map
	unsubscribe      func()
	releaseCloseHook func()
	// Active modal dialog ID (if any)
	captureShortcut func(store.KeyBinding)

	// Debounce rapid double-clicks on connection rows/cards
	lastOpenConnID string
	lastOpenConnAt time.Time

	// Tracks mounted root child IDs per container slot for atomic replacement.
	slotChildren map[string][]string
}

func newNativeUI(w3app *application.App, app *Host, savedSettings store.AppSettings, frameless bool) *NativeUI {
	p := uitheme.Resolve(savedSettings, systemPrefersDark)
	n := &NativeUI{
		State: sidebar.State{
			SidebarVisible:    true,
			SidebarActiveView: sidebar.PanelConnections,
			BottomActiveView:  sidebar.PanelMonitor,
			CommandScope:      "current", CommandAppend: true, CommandDraft: fluidui.NewProperty(""),
			RightPanelVisible: true,
			RightPanelWidth:   440,
		},
		Context: workspace.Context{
			App:          app,
			Desktop:      w3app,
			I18n:         i18n.New(savedSettings.Language, resolveTrayLanguage),
			Palette:      p,
			Settings:     savedSettings,
			SidebarWidth: 290,
		},
		sessionToTab:    make(map[string]*uiTab),
		terminalBySess:  make(map[string]*terminal.Tab),
		companionBySess: make(map[string]*files.Tab),
		rightActiveView: sidebar.PanelAI,
		frameless:       frameless,
		slotChildren:    make(map[string][]string),
	}
	n.Actions = n
	n.overview = monitor.Overview{Context: &n.Context, Target: n.monitorTarget,
		Visible: func() bool { return n.dockShown() && n.BottomActiveView == sidebar.PanelMonitor }, Refresh: n.renderBottomDock}
	n.panels = &sidebar.Panels{
		Context:    &n.Context,
		Workspaces: n.workspaces, AddPane: n.addPane,
		OpenWorkspaceTab: n.openWorkspaceTab, OpenCompanion: n.openCompanion,
		Hydrate: n.hydrate, SaveLocalUIState: n.saveLocalUIState,
		SidebarTypeFilter: "all",
		ExpandedGroups:    map[string]bool{"__favorites__": true, "__ungrouped__": true},
		StartTypeFilter:   "all",
		Favorites:         make(map[string]bool),
	}
	n.home = &start.Page{
		Panels: n.panels, ControlRadius: n.controlRadius,
		OpenLocalTerminal: n.openLocalTerminal, OpenToolsTab: n.openToolsTab,
		TabAction: func(id, action string) {
			for _, t := range n.tabs {
				if t.ID == id {
					n.tabAction(t, action)
					return
				}
			}
		}}
	n.aiCtrl = chat.New(&n.Context)
	n.aiCtrl.Terminals = n.linkedTerminals
	n.aiCtrl.OpenSettings = n.openSettingsSection
	n.aiCtrl.LinkLocal = func(path string) {
		old := n.activeTab()
		n.openLocalTerminal(path)
		if t := n.activeTab(); t != nil && t != old && t.termCtrl != nil {
			t.linkWhenReady = true
		}
	}

	n.docks = &sidebar.Docks{Panels: n.panels, State: &n.State, Overview: &n.overview,
		DockShown: n.dockShown, PanelRadius: n.panelRadius, ReplaceChildren: n.replaceChildren,
		ToggleSidebar: n.toggleSidebar, ToggleBottomDock: n.toggleBottomDock, ToggleRightDock: n.toggleRightDock,
		BuildFiles: func() fluidui.Element { return n.buildSidebarFilesPanel(n.activeTab()) }, BuildAI: n.aiCtrl.Build,
		Send: func(payload string) int {
			targets := n.commandTargets()
			for _, tc := range targets {
				tc.SendCommand(payload)
			}
			return len(targets)
		},
	}
	// Initial Start tab
	startTab := &uiTab{Tab: workspace.Tab{
		ID:    "tab-start-" + uuid.NewString()[:8],
		Type:  tabTypeStart,
		Title: n.T("startTab.defaultName"),
	}}
	n.tabs = []*uiTab{startTab}
	n.ActiveTabID = startTab.ID
	return n
}

func (n *NativeUI) CurrentTab() *workspace.Tab {
	if t := n.activeTab(); t != nil {
		return &t.Tab
	}
	return nil
}

func (n *NativeUI) page(t *uiTab) *workspace.Page {
	return &workspace.Page{Context: &n.Context, Tab: &t.Tab, AttachSession: func(info *session.SessionInfo) bool { return n.attachSession(t, info) }}
}

func (n *NativeUI) controlRadius() float64 {
	if n.Settings.UiControlRadius != nil && *n.Settings.UiControlRadius > 0 {
		return float64(*n.Settings.UiControlRadius)
	}
	return 6
}

func (n *NativeUI) buildView() (*window.View, error) {
	u := fluidui.NewUI()
	n.UI = u

	uiFont, monoFont := uitheme.PlatformFonts()
	family := strings.ToLower(strings.TrimSpace(n.Settings.Terminal.FontFamily))
	if family == "" || strings.HasPrefix(family, "jetbrains mono") {
		monoFont = fonts.TerminalMono
	}
	var smoothing fluidui.FontSmoothing
	if runtime.GOOS == "darwin" {
		smoothing = fluidui.FontSmoothingMacOS
	}

	var releaseScratch *time.Timer
	v := &window.View{
		UI:            u,
		Theme:         n.Palette.FluidTheme(n.controlRadius()),
		FontData:      uiFont,
		MonoFontData:  monoFont,
		FontSmoothing: smoothing,
		Close: func() {
			if releaseScratch != nil {
				releaseScratch.Stop()
			}
			n.overview.Stop()
			n.App.SetEventSink(nil)
			for _, tab := range n.tabs {
				if tab.desktopCtrl != nil {
					tab.Closed = true
					tab.desktopCtrl.Stop()
				}
			}
			if n.unsubscribe != nil {
				n.unsubscribe()
			}
			if n.companion != nil {
				if n.releaseCloseHook != nil {
					n.releaseCloseHook()
				}
				n.companion.Close()
			}
		},
	}

	if runtime.GOOS == "windows" {
		// Avoid intermediate animations while resizing. Wait for the window to
		// settle before returning transient renderer allocations to Windows.
		v.Layout = func(_, _ int) error {
			u.Motion = nil
			const delay = 3 * time.Second
			if releaseScratch == nil {
				releaseScratch = time.AfterFunc(delay, debug.FreeOSMemory)
			} else {
				releaseScratch.Reset(delay)
			}
			return nil
		}
	}
	n.view = v

	// Global keyboard shortcuts
	u.OnKey = n.handleGlobalKey

	// Build root retained layout with draggable resize handles between docks (1:1 with Sidebar.vue).
	// NOTE: Do NOT put WindowDrag() on app-header-host (only on the empty drag
	// spacer inside app_header.go) so clicks on tabs and icon buttons are never
	// hijacked by macOS AppKit window dragging.
	leftSep := n.dockResizeHandle("left-dock-sep", "left-dock-host", true)
	rightSep := n.dockResizeHandle("right-dock-sep", "right-dock-host", false)
	panelR := n.panelRadius()

	root := fluidui.FlexColumn(
		// Top custom header / tab bar
		fluidui.FlexRow().ID("app-header-host").Height(fluidui.Px(n.Metrics().Px(components.HeaderHeight))).NoShrink(),
		// Main workspace row: floating rounded Left Sidebar | Gap | Center Column | Gap | Right Dock
		fluidui.FlexRow(
			fluidui.FlexColumn().ID("left-dock-host").Width(fluidui.Px(n.SidebarWidth)).NoShrink(),
			leftSep,
			fluidui.FlexColumn(
				fluidui.FlexColumn().ID("tab-content-host").
					Grow(1).Fill().
					Radius(panelR).ClipContent(true).
					Background(fluidui.Solid(n.Palette.BgBase)).
					Border(1, fluidui.Solid(n.Palette.BorderHover)),
				fluidui.FlexColumn().ID("bottom-dock-host").NoShrink(),
			).ID("center-column").Gap(6).Grow(1).Fill(),
			rightSep,
			fluidui.FlexColumn().ID("right-dock-host").Width(fluidui.Px(n.RightPanelWidth)).NoShrink(),
		).ID("main-content-row").Padding(2, 6, 6, 6).Grow(1).Fill(),
		// Modal overlay host
		fluidui.FlexColumn().ID("modal-host").Height(fluidui.Px(0)).NoShrink(),
	).ID("app-root").Fill().Background(fluidui.Solid(n.Palette.BgTitlebar))

	root.Widget.OnStepPending = func() bool { return false }
	root.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
		t := n.activeTab()
		if t == nil || w.Bounds.W <= 0 {
			return false
		}
		return n.fitSettingsDocks(t.Type == tabTypeSettings, w.Bounds.W)
	}
	if err := u.AddTree(root); err != nil {
		return nil, err
	}

	if toaster, err := u.AddToaster(fluidui.ToasterOptions{
		ID:         "app-toaster",
		Position:   fluidui.ToastBottomRight,
		MaxVisible: 4,
	}); err == nil {
		n.toaster = toaster
	}

	// Render initial chrome
	n.RenderHeader()
	n.RenderSidebar()
	n.RenderActiveTab()
	n.renderBottomDock()
	n.RenderRightDock()

	// Asynchronously hydrate stores once App.ServiceStartup has completed
	if n.Desktop != nil {
		n.App.SetEventSink(n.routeEvent)
		go n.bootstrapStores()
	}

	return v, nil
}

// bootstrapStores waits briefly for App.ServiceStartup to initialize stores,
// then loads settings, connections, groups, favorites, recents, and shells.
func (n *NativeUI) Post(fn func()) {
	if n.UI == nil || fn == nil {
		return
	}
	n.UI.Post(fn)
}

func (n *NativeUI) Toast(title, desc string, variant fluidui.Variant) {
	n.Post(func() {
		if n.toaster == nil {
			return
		}
		_, _ = n.toaster.Add(fluidui.ToastOptions{
			Title:       title,
			Description: desc,
			Variant:     variant,
			Duration:    3500 * time.Millisecond,
		})
	})
}

func (n *NativeUI) applyThemeFromSettings() {
	n.Palette = uitheme.Resolve(n.Settings, systemPrefersDark)
	if n.view != nil {
		n.view.Theme = n.Palette.FluidTheme(n.controlRadius())
	}
	if w, ok := n.UI.Lookup("app-root"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.Palette.BgBase)
	}
	if w, ok := n.UI.Lookup("app-header-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.Palette.BorderHairline)
	}
	if w, ok := n.UI.Lookup("left-dock-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.Palette.BorderHairline)
	}
	if w, ok := n.UI.Lookup("right-dock-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.Palette.BorderHairline)
	}
	// Update all live terminal themes
	termTheme := uitheme.Terminal(n.Settings.Terminal.Theme, n.Palette)
	for _, tab := range n.tabs {
		if tab.termCtrl != nil && tab.termCtrl.Term != nil {
			_ = tab.termCtrl.Term.SetTheme(&termTheme)
		}
	}
}

// replaceChildren atomically clears all direct children of parentID and mounts new ones.
// A retained element can only be mounted once. Scaling at this boundary
// covers sidebars, tab headers, dialogs and settings without accumulating
// changes on the next layout or scaling the terminal font twice.
func (n *NativeUI) Metrics() components.Metrics {
	return components.Metrics(components.InterfaceSize(n.Settings.UiFontSize))
}

func (n *NativeUI) uiScale() float64 { return n.Metrics().TextScale() }

func (n *NativeUI) replaceChildren(parentID string, children ...fluidui.Element) {
	if n.UI == nil {
		return
	}
	for _, cid := range n.slotChildren[parentID] {
		_ = n.UI.RemoveTree(cid)
	}
	n.slotChildren[parentID] = nil
	if len(children) > 0 {
		// Apply the interface setting before measurement. Terminal cells and
		// custom artwork have independent dimensions and must not be rescaled.
		components.ScaleText(children, n.uiScale())
		if err := n.UI.AddChildTree(parentID, children...); err != nil {
			log.Writef("[fluidui] AddChildTree(%s) error: %v", parentID, err)
			return
		}
		var ids []string
		for _, ch := range children {
			if ch.Widget != nil && ch.Widget.ID != "" {
				ids = append(ids, ch.Widget.ID)
			}
		}
		n.slotChildren[parentID] = ids
	}
}

// Content connects companion events and supplies the retained view builder.
func Content(w3app *application.App, app *Host, settings store.AppSettings, frameless, systemTitleBar bool) func() (*window.View, error) {
	nui := newNativeUI(w3app, app, settings, frameless)
	nui.systemTitleBar = systemTitleBar

	// Wire in-process event delivery from App.emit() directly into FluidUI.
	nui.unsubscribe = w3app.Event.On("fluid:ready", func(e *application.CustomEvent) {
		if e.Sender == "fluid-compat" {
			nui.Post(nui.companionMounted)
		}
	})

	return nui.buildView
}
