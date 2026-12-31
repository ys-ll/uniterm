//go:build fluidui && !server && !android

package main

import (
	_ "embed"
	"fmt"
	"image/color"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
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

// Dock panel views matching frontend/src/components/Sidebar.vue.
const (
	panelConnections   = "connections"
	panelFiles         = "files"
	panelTunnels       = "tunnels"
	panelQuickCommands = "quickCommands"
	panelMacros        = "macros"
	panelNotes         = "notes"
	panelHistory       = "history"
	panelMonitor       = "monitor"
	panelCommandSend   = "commandSend"
	panelAI            = "ai"
)

type uiTab struct {
	terminalView *terminalView
	closed       bool
	generation   uint64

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
	// Start page group navigation
	StartGroupID                       string
	startLayoutOpen                    bool
	foldRecent, foldAll                bool
	vertical, broadcast, linkWhenReady bool
	locked                             bool
	tint                               string

	// Tab-specific retained controllers
	termCtrl      *uiTerminalTab
	desktopCtrl   *uiDesktopTab
	sftpCtrl      *uiSFTPTab
	companionSFTP *uiSFTPTab
	dbCtrl        *uiDBTab
	contCtrl      *uiContainerTab
	k8sCtrl       *uiK8sTab
	monCtrl       *uiMonitorTab
	toolsCtrl     *uiToolsTab
	settingsCtrl  *uiSettingsTab
	webviewCtrl   *uiWebViewTab
	wsPanes       []*uiTerminalTab
}

// NativeUI owns the complete FluidUI application state and retained widget tree.
type NativeUI struct {
	shownTerminal *uiTab
	app           *App
	w3app         *application.App
	view          *window.View
	ui            *fluidui.UI
	toaster       *fluidui.Toaster

	i18n     *uiI18n
	palette  uiPalette
	settings store.AppSettings

	settingsSaveDone <-chan struct{}
	storeWrite       sync.Mutex
	// Store snapshots
	mu          sync.RWMutex
	connections []session.ConnectionConfig
	groups      []session.ConnectionGroup
	favorites   map[string]bool
	recents     []string
	shells      []string

	// Tabs & Sessions
	tabs            []*uiTab
	activeTabID     string
	sessionToTab    map[string]*uiTab
	terminalBySess  map[string]*uiTerminalTab
	companionBySess map[string]*uiSFTPTab

	// Layout / Docks (hydrated from local_state.json!)
	sidebarVisible     bool
	sidebarWidth       float64
	sidebarActiveView  string
	bottomDockExplicit bool
	bottomPanelVisible bool
	overview           *monitorOverview
	bottomActiveView   string
	commandDraft       *fluidui.Property[string]
	commandScope       string
	commandAppend      bool
	lastPane           *uiTerminalTab
	rightPanelVisible  bool
	rightPanelWidth    float64
	rightActiveView    string
	frameless          bool
	systemTitleBar     bool

	// Sidebar filter/tree state
	sidebarSearch     string
	sidebarTypeFilter string
	expandedGroups    map[string]bool
	selectedConnID    string
	activeNoteID      string
	qcSearch          string
	historySearch     string

	// Start page state
	modalReturn     func()
	startSearch     string
	startTypeFilter string

	// Panel controllers
	aiCtrl *uiAIPanel

	companion        *application.WebviewWindow
	companionReady   bool
	waiting          []*application.CustomEvent
	terminalIDs      sync.Map
	unsubscribe      func()
	releaseCloseHook func()
	// Active modal dialog ID (if any)
	captureShortcut func(store.KeyBinding)
	modalGeneration uint64
	activeDialogID  string

	// Debounce rapid double-clicks on connection rows/cards
	lastOpenConnID string
	lastOpenConnAt time.Time

	// Tracks mounted root child IDs per container slot for atomic replacement.
	slotChildren map[string][]string
}

func createMainWindow(
	w3app *application.App,
	app *App,
	savedSettings store.AppSettings,
	winW, winH, savedX, savedY int,
	startPos application.WindowStartPosition,
	startState application.WindowState,
	startHidden, systemTitleBar bool,
) *application.WebviewWindow {
	if dd, err := appDataDir(); os.Getenv("UNITERM_UI") == "vue" || err != nil || dd.FirstRun {
		return createVueWindow(w3app, app, savedSettings, winW, winH, savedX, savedY, startPos, startState, startHidden, systemTitleBar)
	}
	// On macOS, use native titled window with MacTitleBarHiddenInset so AppKit
	// preserves native rounded corners, window shadow, and real traffic lights
	// inside our 40px full-size header; on Windows/Linux use frameless.
	frameless := !systemTitleBar
	var macOpts application.MacWindow
	if runtime.GOOS == "darwin" && !systemTitleBar {
		frameless = false
		macOpts = application.MacWindow{
			TitleBar:   application.MacTitleBarHiddenInset,
			CornerType: application.MacWindowCornerTypeRounded,
		}
	}

	title := "uniTerm"
	if previewDir != "" {
		title += " · FluidUI Preview"
	}
	nui := newNativeUI(w3app, app, savedSettings, frameless)
	nui.systemTitleBar = systemTitleBar

	// Wire in-process event delivery from App.emit() directly into FluidUI.
	nui.unsubscribe = w3app.Event.On("fluid:ready", func(e *application.CustomEvent) {
		if e.Sender == "fluid-compat" {
			nui.post(nui.companionMounted)
		}
	})

	return w3app.Window.NewFluidUIWindow(application.FluidUIWindowOptions{
		Title:            title,
		Width:            winW,
		Height:           winH,
		X:                savedX,
		Y:                savedY,
		InitialPosition:  startPos,
		StartState:       startState,
		MinWidth:         500,
		MinHeight:        450,
		Hidden:           startHidden,
		Frameless:        frameless,
		BackgroundColour: windowBackgroundColour(savedSettings.Theme),
		EnableFileDrop:   true,
		Mac:              macOpts,
		Content:          window.Retained(nui.buildView),
	})
}

func newNativeUI(w3app *application.App, app *App, savedSettings store.AppSettings, frameless bool) *NativeUI {
	p := resolvePalette(savedSettings)
	n := &NativeUI{
		app:               app,
		w3app:             w3app,
		i18n:              newUII18n(savedSettings.Language),
		palette:           p,
		settings:          savedSettings,
		favorites:         make(map[string]bool),
		sessionToTab:      make(map[string]*uiTab),
		terminalBySess:    make(map[string]*uiTerminalTab),
		companionBySess:   make(map[string]*uiSFTPTab),
		sidebarVisible:    true,
		sidebarWidth:      290,
		sidebarActiveView: panelConnections,
		bottomActiveView:  panelMonitor, commandScope: "current", commandAppend: true, commandDraft: fluidui.NewProperty(""),
		rightPanelVisible: true,
		rightPanelWidth:   440,
		rightActiveView:   panelAI,
		frameless:         frameless,
		sidebarTypeFilter: "all",
		startTypeFilter:   "all",
		expandedGroups:    map[string]bool{"__favorites__": true, "__ungrouped__": true},
		slotChildren:      make(map[string][]string),
	}
	n.aiCtrl = newUIAIPanel(n)

	// Initial Start tab
	startTab := &uiTab{
		ID:    "tab-start-" + uuid.NewString()[:8],
		Type:  tabTypeStart,
		Title: n.T("startTab.defaultName"),
	}
	n.tabs = []*uiTab{startTab}
	n.activeTabID = startTab.ID
	return n
}

// clickable makes a FlexRow/FlexColumn container genuinely interactive in
// FluidUI (FlexKind is a decoration by default, so acceptsInput() is false
// unless OnPointer is set) and displays a pointer hand cursor on hover.
func clickable(el fluidui.Element, fn func()) fluidui.Element {
	if el.Widget != nil {
		cur := fluidui.CursorPointer
		el.Widget.CursorOverride = &cur
		el.Widget.OnPointer = func(ev fluidui.PointerEvent) bool {
			if ev.Phase == fluidui.PointerRelease && fn != nil {
				fn()
				return true
			}
			return ev.Phase == fluidui.PointerPress
		}
	}
	return el
}

// iconBtn renders a crisp, un-squished icon button (avoiding FluidUI Button's
// inner horizontal padding that shrinks small IconOnly buttons to tiny specks).
func iconBtn(id string, glyph lucide.Icon, iconPx, boxPx float64, col color.Color, onClick func()) fluidui.Element {
	return clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(glyph, fluidui.IconOptions{Color: col}).
				Width(fluidui.Px(iconPx)).Height(fluidui.Px(iconPx)).NoShrink(),
		).ID(id).
			Width(fluidui.Px(boxPx)).Height(fluidui.Px(boxPx)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Radius(5).NoShrink(),
		onClick,
	)
}

// hoverIconBtn is like iconBtn with a tooltip and hover icon color highlight.
func hoverIconBtn(id string, glyph lucide.Icon, iconPx, boxPx float64, normalCol, hoverCol color.Color, tooltip string, onClick func()) fluidui.Element {
	ic := fluidui.NewIcon(glyph, fluidui.IconOptions{Color: normalCol}).
		Width(fluidui.Px(iconPx)).Height(fluidui.Px(iconPx)).NoShrink()
	btn := clickable(
		fluidui.FlexRow(ic).ID(id).
			Width(fluidui.Px(boxPx)).Height(fluidui.Px(boxPx)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Radius(5).NoShrink(),
		onClick,
	)
	if tooltip != "" {
		btn = btn.WithTooltip(tooltip)
	}
	if btn.Widget != nil && ic.Widget != nil {
		lastHov := false
		btn.Widget.OnStepPending = func() bool { return false }
		btn.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
			hov := isHoveredWithin(ui, w.ID)
			if hov == lastHov {
				return false
			}
			lastHov = hov
			if hov {
				ic.Widget.IconOptions.Color = hoverCol
			} else {
				ic.Widget.IconOptions.Color = normalCol
			}
			return true
		}
	}
	return btn
}

// isHoveredWithin reports whether the currently hovered widget in ui is
// ancestorID, any descendant of it, or a ContextMenuKind wrapper immediately
// enclosing ancestorID (FluidUI's ContextMenu sits in paint order above its
// child row and receives hitFor hover).
func isHoveredWithin(ui *fluidui.UI, ancestorID string) bool {
	if ui == nil || ancestorID == "" {
		return false
	}
	hov := ui.Hovered()
	if hov == "" {
		return false
	}
	cur := hov
	for depth := 0; cur != "" && depth < 64; depth++ {
		if cur == ancestorID {
			return true
		}
		w, ok := ui.Lookup(cur)
		if !ok || w == nil {
			break
		}
		cur = w.Parent
	}
	if anc, ok := ui.Lookup(ancestorID); ok && anc != nil && anc.Parent == hov {
		if pw, ok := ui.Lookup(hov); ok && pw != nil && pw.Kind == fluidui.ContextMenuKind {
			return true
		}
	}
	return false
}

// attachHoverReveal wires mouse-hover detection onto a row container in
// FluidUI without idle polling (OnStepPending=false). When the pointer hovers
// anywhere inside the row (or its child action buttons), revealTarget (if
// non-nil) is shown/hidden directly via Widget.Hidden, and the row surface
// background switches from normalBg to hoverBg.
func attachHoverReveal(row fluidui.Element, revealTarget *fluidui.Widget, normalBg, hoverBg color.Color, pinned bool) fluidui.Element {
	if row.Widget == nil {
		return row
	}
	if row.Widget.OnPointer == nil {
		row.Widget.OnPointer = func(fluidui.PointerEvent) bool { return false }
	}
	if revealTarget != nil {
		revealTarget.Hidden = !pinned
	}
	lastShow := pinned
	row.Widget.OnStepPending = func() bool { return false }
	row.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
		wantShow := pinned || isHoveredWithin(ui, w.ID)
		if wantShow == lastShow {
			return false
		}
		lastShow = wantShow
		if revealTarget != nil {
			revealTarget.Hidden = !wantShow
		}
		if hoverBg != nil && normalBg != nil {
			if w.Surface == nil {
				w.Surface = &fluidui.SurfaceStyle{}
			}
			if wantShow {
				w.Surface.Fill = fluidui.Solid(hoverBg)
			} else {
				w.Surface.Fill = fluidui.Solid(normalBg)
			}
		}
		return true
	}
	return row
}

func (n *NativeUI) T(key string, kv ...any) string {
	return n.i18n.T(key, kv...)
}

func (n *NativeUI) controlRadius() float64 {
	if n.settings.UiControlRadius != nil && *n.settings.UiControlRadius > 0 {
		return float64(*n.settings.UiControlRadius)
	}
	return 6
}

// JetBrains Mono Variable v2.211, unmodified SIL OFL 1.1 (assets/fonts/OFL.txt).
//
//go:embed assets/fonts/JetBrainsMono.ttf
var terminalMono []byte

func loadPlatformFonts() (uiFont, monoFont []byte) {
	switch runtime.GOOS {
	case "darwin":
		if b, err := os.ReadFile("/System/Library/Fonts/SFNS.ttf"); err == nil {
			uiFont = b
		}
		if b, err := os.ReadFile("/System/Library/Fonts/SFNSMono.ttf"); err == nil {
			monoFont = b
		}
	case "windows":
		for _, p := range []string{`C:\Windows\Fonts\segoeui.ttf`, `C:\Windows\Fonts\msyh.ttc`} {
			if b, err := os.ReadFile(p); err == nil {
				uiFont = b
				break
			}
		}
		if b, err := os.ReadFile(`C:\Windows\Fonts\consola.ttf`); err == nil {
			monoFont = b
		}
	}
	return uiFont, monoFont
}

func (n *NativeUI) buildView() (*window.View, error) {
	u := fluidui.NewUI()
	n.ui = u

	uiFont, monoFont := loadPlatformFonts()
	family := strings.ToLower(strings.TrimSpace(n.settings.Terminal.FontFamily))
	if family == "" || strings.HasPrefix(family, "jetbrains mono") {
		monoFont = terminalMono
	}
	var smoothing fluidui.FontSmoothing
	if runtime.GOOS == "darwin" {
		smoothing = fluidui.FontSmoothingMacOS
	}

	v := &window.View{
		UI:            u,
		Theme:         n.palette.toFluidTheme(n.controlRadius()),
		FontData:      uiFont,
		MonoFontData:  monoFont,
		FontSmoothing: smoothing,
		Close: func() {
			n.stopOverview()
			n.app.setUIEventSink(nil)
			for _, tab := range n.tabs {
				if tab.desktopCtrl != nil {
					tab.closed = true
					tab.desktopCtrl.stop()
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

	n.view = v

	// Global keyboard shortcuts
	u.OnKey = n.handleGlobalKey

	// Build root retained layout with draggable resize handles between docks (1:1 with Sidebar.vue).
	// NOTE: Do NOT put WindowDrag() on app-header-host (only on the empty drag
	// spacer inside ui_header.go) so clicks on tabs and icon buttons are never
	// hijacked by macOS AppKit window dragging.
	leftSep := n.dockResizeHandle("left-dock-sep", "left-dock-host", true)
	rightSep := n.dockResizeHandle("right-dock-sep", "right-dock-host", false)
	panelR := n.panelRadius()

	root := fluidui.FlexColumn(
		// Top custom header / tab bar (48px matching uniTerm's macOS header)
		fluidui.FlexRow().ID("app-header-host").Height(fluidui.Px(48)).NoShrink(),
		// Main workspace row: floating rounded Left Sidebar | Gap | Center Column | Gap | Right Dock
		fluidui.FlexRow(
			fluidui.FlexColumn().ID("left-dock-host").Width(fluidui.Px(n.sidebarWidth)).NoShrink(),
			leftSep,
			fluidui.FlexColumn(
				fluidui.FlexColumn().ID("tab-content-host").
					Grow(1).Fill().
					Radius(panelR).ClipContent(true).
					Background(fluidui.Solid(n.palette.BgBase)).
					Border(1, fluidui.Solid(n.palette.BorderHover)),
				fluidui.FlexColumn().ID("bottom-dock-host").NoShrink(),
			).ID("center-column").Gap(6).Grow(1).Fill(),
			rightSep,
			fluidui.FlexColumn().ID("right-dock-host").Width(fluidui.Px(n.rightPanelWidth)).NoShrink(),
		).ID("main-content-row").Padding(2, 6, 6, 6).Grow(1).Fill(),
		// Modal overlay host
		fluidui.FlexColumn().ID("modal-host").Height(fluidui.Px(0)).NoShrink(),
	).ID("app-root").Fill().Background(fluidui.Solid(n.palette.BgTitlebar))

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
	n.renderHeader()
	n.renderSidebar()
	n.renderActiveTab()
	n.renderBottomDock()
	n.renderRightDock()

	// Asynchronously hydrate stores once App.ServiceStartup has completed
	if n.w3app != nil {
		n.app.setUIEventSink(n.routeEvent)
		go n.bootstrapStores()
	}

	return v, nil
}

// bootstrapStores waits briefly for App.ServiceStartup to initialize stores,
// then loads settings, connections, groups, favorites, recents, and shells.
func (n *NativeUI) bootstrapStores() {
	for i := 0; i < 60; i++ {
		if n.app.storesReady.Load() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !n.credentialsReady() {
		n.post(func() { n.openCompanion("", nil) })
		return
	}
	n.post(n.hydrate)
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
	n.renderHeader()
	n.renderSidebar()
	n.renderActiveTab()
	n.renderRightDock()
	n.renderBottomDock()
	// Notify deep-link queue that the native UI is ready
	n.app.markDeepLinkReady()
}

func (n *NativeUI) reloadStoreData() {
	if s, err := n.app.LoadSettings(); err == nil {
		n.mu.Lock()
		n.settings = s
		n.i18n.SetLanguage(s.Language)
		n.palette = resolvePalette(s)
		n.mu.Unlock()
	}
	if data, err := n.app.LoadConnections(); err == nil {
		n.mu.Lock()
		n.connections = data.Connections
		n.groups = data.Groups
		n.mu.Unlock()
	} else {
		n.toast(n.T("header.connections"), err.Error(), fluidui.Destructive)
	}
	favs := n.app.GetFavoriteConnections()
	m := make(map[string]bool, len(favs))
	for _, id := range favs {
		m[id] = true
	}
	recents := n.app.GetRecentConnections()
	shells := n.app.GetAvailableShells()
	if n.app.localStateStore != nil {
		if ls, err := n.app.localStateStore.Load(); err == nil {
			n.mu.Lock()
			if !n.bottomDockExplicit && ls.NativeDockVisible != nil {
				n.bottomDockExplicit = true
				n.bottomPanelVisible = *ls.NativeDockVisible
			}
			if ls.CommandSendAppendEnter != nil {
				n.commandAppend = *ls.CommandSendAppendEnter
			}
			if ls.SidebarWidth >= 200 && ls.SidebarWidth <= 500 {
				n.sidebarWidth = float64(ls.SidebarWidth)
			}
			if ls.AISidebarWidth >= 280 && ls.AISidebarWidth <= 700 {
				n.rightPanelWidth = float64(ls.AISidebarWidth)
			}
			n.mu.Unlock()
		}
	}
	n.mu.Lock()
	n.favorites = m
	n.recents = recents
	n.shells = shells
	n.mu.Unlock()
}

func (n *NativeUI) post(fn func()) {
	if n.ui == nil || fn == nil {
		return
	}
	n.ui.Post(fn)
}

func (n *NativeUI) toast(title, desc string, variant fluidui.Variant) {
	n.post(func() {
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
	n.palette = resolvePalette(n.settings)
	if n.view != nil {
		n.view.Theme = n.palette.toFluidTheme(n.controlRadius())
	}
	if w, ok := n.ui.Lookup("app-root"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BgBase)
	}
	if w, ok := n.ui.Lookup("app-header-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BorderHairline)
	}
	if w, ok := n.ui.Lookup("left-dock-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BorderHairline)
	}
	if w, ok := n.ui.Lookup("right-dock-sep"); ok && w.Surface != nil {
		w.Surface.Fill = fluidui.Solid(n.palette.BorderHairline)
	}
	// Update all live terminal themes
	termTheme := resolveTerminalTheme(n.settings.Terminal.Theme, n.palette)
	for _, tab := range n.tabs {
		if tab.termCtrl != nil && tab.termCtrl.term != nil {
			_ = tab.termCtrl.term.SetTheme(&termTheme)
		}
	}
}

// replaceChildren atomically clears all direct children of parentID and mounts new ones.
// A retained element can only be mounted once. Scaling at this boundary
// covers sidebars, tab headers, dialogs and settings without accumulating
// changes on the next layout or scaling the terminal font twice.
func scaleInterfaceText(elements []fluidui.Element, scale float64) {
	for _, el := range elements {
		if w := el.Widget; w != nil {
			switch w.Kind {
			case fluidui.TextKind, fluidui.LabelKind, fluidui.ButtonKind, fluidui.DropdownKind,
				fluidui.InputKind, fluidui.TextareaKind, fluidui.SelectKind, fluidui.ComboboxKind:
				if w.Size == 0 {
					w.Size = 14
				}
				w.Size *= scale
			}
		}
		scaleInterfaceText(el.Children, scale)
	}
}

func (n *NativeUI) replaceChildren(parentID string, children ...fluidui.Element) {
	if n.ui == nil {
		return
	}
	for _, cid := range n.slotChildren[parentID] {
		_ = n.ui.RemoveTree(cid)
	}
	n.slotChildren[parentID] = nil
	if len(children) > 0 {
		// Apply the interface setting before measurement. Terminal cells and
		// custom artwork have independent dimensions and must not be rescaled.
		if scale := n.uiScale(); scale != 1 {
			scaleInterfaceText(children, scale)
		}
		if err := n.ui.AddChildTree(parentID, children...); err != nil {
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

func (n *NativeUI) activeTab() *uiTab {
	for _, t := range n.tabs {
		if t.ID == n.activeTabID {
			return t
		}
	}
	if len(n.tabs) > 0 {
		return n.tabs[0]
	}
	return nil
}

func (n *NativeUI) activateTab(tabID string) {
	if n.activeTabID == tabID {
		return
	}
	n.activeTabID = tabID
	n.renderHeader()
	n.renderActiveTab()
	if n.sidebarVisible {
		n.renderSidebar()
	}
	if n.rightPanelVisible {
		n.renderRightDock()
	}
}

func (n *NativeUI) closeTab(tabID string) {
	idx := -1
	for i, t := range n.tabs {
		if t.ID == tabID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	tab := n.tabs[idx]
	tab.closed = true
	n.releaseTerminal(tab)
	if tab.desktopCtrl != nil {
		tab.desktopCtrl.stop()
	}
	if tab.k8sCtrl != nil && tab.k8sCtrl.connID != "" {
		go n.app.K8sDisconnect(tab.k8sCtrl.connID)
	}
	// Clean up backend sessions
	if tab.SessionID != "" {
		if tab.termCtrl != nil {
			tab.termCtrl.detach()
		}
		delete(n.aiCtrl.linked, tab.SessionID)
		delete(n.sessionToTab, tab.SessionID)
		delete(n.terminalBySess, tab.SessionID)
		n.terminalIDs.Delete(tab.SessionID)
		go func(sid string) { _ = n.app.CloseSession(sid) }(tab.SessionID)
	}
	if tab.WebProxyID != "" {
		go func(pid string) { _ = n.app.WebProxyStop(pid) }(tab.WebProxyID)
	}
	if tab.companionSFTP != nil && tab.companionSFTP.sessionID != "" {
		csid := tab.companionSFTP.sessionID
		delete(n.companionBySess, csid)
		go func(sid string) { _ = n.app.CloseSession(sid) }(csid)
	}
	for _, pane := range tab.wsPanes {
		pane.tab.closed = true
		pane.detach()
		if pane.sessionID != "" {
			delete(n.aiCtrl.linked, pane.sessionID)
			delete(n.sessionToTab, pane.sessionID)
			delete(n.terminalBySess, pane.sessionID)
			n.terminalIDs.Delete(pane.sessionID)
			go func(sid string) { _ = n.app.CloseSession(sid) }(pane.sessionID)
		}
	}

	n.tabs = append(n.tabs[:idx], n.tabs[idx+1:]...)
	if len(n.tabs) == 0 {
		// Always keep a Start tab when last tab closes
		st := &uiTab{
			ID:    "tab-start-" + uuid.NewString()[:8],
			Type:  tabTypeStart,
			Title: n.T("startTab.defaultName"),
		}
		n.tabs = []*uiTab{st}
		n.activeTabID = st.ID
	} else if n.activeTabID == tabID {
		nextIdx := idx
		if nextIdx >= len(n.tabs) {
			nextIdx = len(n.tabs) - 1
		}
		n.activeTabID = n.tabs[nextIdx].ID
	}
	n.renderHeader()
	n.renderActiveTab()
	if n.sidebarVisible {
		n.renderSidebar()
	}
	if n.rightPanelVisible {
		n.renderRightDock()
	}
}

func (n *NativeUI) openStartTab() {
	for _, t := range n.tabs {
		if t.Type == tabTypeStart {
			n.activateTab(t.ID)
			return
		}
	}
	t := &uiTab{
		ID:    "tab-start-" + uuid.NewString()[:8],
		Type:  tabTypeStart,
		Title: n.T("startTab.defaultName"),
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openSettingsSection(section string) {
	for _, t := range n.tabs {
		if t.Type == tabTypeSettings {
			if t.settingsCtrl != nil && section != "" {
				t.settingsCtrl.section = section
			}
			n.activateTab(t.ID)
			n.renderActiveTab()
			return
		}
	}
	ctrl := newUISettingsTab(n)
	if section != "" {
		ctrl.section = section
	}
	t := &uiTab{
		ID:           "tab-settings-" + uuid.NewString()[:8],
		Type:         tabTypeSettings,
		Title:        n.T("settings.title"),
		settingsCtrl: ctrl,
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openSettingsTab() {
	n.openSettingsSection("")
}

func (n *NativeUI) openToolsTab() {
	for _, t := range n.tabs {
		if t.Type == tabTypeTools {
			n.activateTab(t.ID)
			return
		}
	}
	t := &uiTab{
		ID:        "tab-tools-" + uuid.NewString()[:8],
		Type:      tabTypeTools,
		Title:     n.T("tools.title"),
		toolsCtrl: newUIToolsTab(n),
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openLocalTerminal(shellPath string) {
	cfg := session.ConnectionConfig{
		ID:        "local-" + uuid.NewString()[:8],
		Name:      n.T("conn.localTerminal"),
		Type:      "local",
		ShellPath: shellPath,
	}
	if shellPath != "" {
		cfg.Name = shortShellName(shellPath)
	}
	n.openConnection(cfg)
}

func (n *NativeUI) openConnection(cfg session.ConnectionConfig) {
	if n.w3app != nil && !n.credentialsReady() {
		n.openCompanion("fluid:connect", cfg)
		return
	}
	if needsCompatibilityWindow(cfg.Type) || (cfg.Type == "ssh" && cfg.IdentityId == "" && (cfg.User == "" || (cfg.AuthType == "password" && cfg.Password == ""))) {
		n.openCompanion("fluid:connect", cfg)
		return
	}
	// Guard against double-click spawning two identical sessions in <500ms
	if cfg.ID != "" && !strings.HasPrefix(cfg.ID, "local-") {
		if n.lastOpenConnID == cfg.Type+":"+cfg.ID && time.Since(n.lastOpenConnAt) < 500*time.Millisecond {
			return
		}
		n.lastOpenConnID = cfg.Type + ":" + cfg.ID
		n.lastOpenConnAt = time.Now()
		go n.app.RecordRecentConnection(cfg.ID)
	}
	title := cfg.Name
	if title == "" {
		if cfg.Host != "" {
			title = cfg.Host
		} else {
			title = strings.ToUpper(cfg.Type)
		}
	}
	cCopy := cfg

	switch cfg.Type {
	case tabTypeRDP, tabTypeVNC, tabTypeSPICE, tabTypeX11Desktop:
		t := &uiTab{ID: "tab-desktop-" + uuid.NewString(), Type: cfg.Type, Title: title, Conn: &cCopy, Status: session.StatusConnecting}
		t.desktopCtrl = &uiDesktopTab{n: n, tab: t}
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.desktopCtrl.start()
	case "scp", "sftp", "ftp", "smb", "webdav", "s3", "local-file":
		t := &uiTab{
			ID:     "tab-sftp-" + uuid.NewString()[:8],
			Type:   tabTypeSFTP,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.sftpCtrl = newUISFTPTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.sftpCtrl.connect()

	case "database", "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		t := &uiTab{
			ID:     "tab-db-" + uuid.NewString()[:8],
			Type:   tabTypeDatabase,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "sql")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "redis", "valkey":
		t := &uiTab{
			ID:     "tab-redis-" + uuid.NewString()[:8],
			Type:   tabTypeRedis,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "redis")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "mongodb":
		t := &uiTab{
			ID:     "tab-mongo-" + uuid.NewString()[:8],
			Type:   tabTypeMongoDB,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "mongodb")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "elasticsearch", "opensearch":
		t := &uiTab{
			ID:     "tab-es-" + uuid.NewString()[:8],
			Type:   tabTypeElasticsearch,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.dbCtrl = newUIDBTab(n, t, "elasticsearch")
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.dbCtrl.connect()

	case "docker", "podman", "container":
		t := &uiTab{
			ID:     "tab-cont-" + uuid.NewString()[:8],
			Type:   tabTypeContainer,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnected,
		}
		t.contCtrl = newUIContainerTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.contCtrl.refresh()

	case "k8s", "kubernetes":
		t := &uiTab{
			ID:     "tab-k8s-" + uuid.NewString()[:8],
			Type:   tabTypeK8s,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.k8sCtrl = newUIK8sTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.k8sCtrl.connect()

	case "monitor":
		t := &uiTab{
			ID:     "tab-mon-" + uuid.NewString()[:8],
			Type:   tabTypeMonitor,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.monCtrl = newUIMonitorTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		go t.monCtrl.connect()

	case "web":
		t := &uiTab{
			ID:     "tab-wv-" + uuid.NewString()[:8],
			Type:   cfg.Type,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.webviewCtrl = newUIWebViewTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.webviewCtrl.connect()

	default:
		// SSH, Local, WSL, Telnet, Serial, Mosh, WinRM -> Native GPU FluidUI Terminal!
		t := &uiTab{
			ID:     "tab-term-" + uuid.NewString()[:8],
			Type:   tabTypeTerminal,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}
		t.termCtrl = newUITerminalTab(n, t)
		n.tabs = append(n.tabs, t)
		n.activateTab(t.ID)
		t.termCtrl.connect()
	}
}

func (n *NativeUI) openWorkspaceTab(configs []session.ConnectionConfig) {
	if n.w3app != nil && !n.credentialsReady() {
		n.openCompanion("", nil)
		return
	}
	t := &uiTab{
		ID:    "tab-ws-" + uuid.NewString()[:8],
		Type:  tabTypeWorkspace,
		Title: n.T("workspace.defaultName"),
	}
	for _, cfg := range configs {
		cCopy := cfg
		sub := &uiTab{
			ID:    "pane-" + uuid.NewString()[:8],
			Type:  tabTypeTerminal,
			Title: cCopy.Name,
			Conn:  &cCopy,
		}
		pane := newUITerminalTab(n, sub)
		t.wsPanes = append(t.wsPanes, pane)
	}
	n.tabs = append(n.tabs, t)
	n.activateTab(t.ID)
	for _, pane := range t.wsPanes {
		pane.connect()
	}
}

func (n *NativeUI) renderActiveTab() {
	tab := n.activeTab()
	if tab == nil {
		return
	}
	view := n.describeTerminal(tab)
	restored := n.switchTerminal(tab, view)
	if n.bottomActiveView == panelMonitor {
		n.renderBottomDock()
	}
	if root, ok := n.ui.Lookup("app-root"); ok && root.Bounds.W > 0 {
		n.fitSettingsDocks(tab.Type == tabTypeSettings, root.Bounds.W)
	}
	// Preserve preferred dock widths, letting settings retain a readable minimum.
	for _, id := range []string{"left-dock-host", "right-dock-host"} {
		if dock, ok := n.ui.Lookup(id); ok {
			dock.Flex.NoShrink = tab.Type != tabTypeSettings
		}
	}
	if center, ok := n.ui.Lookup("center-column"); ok {
		center.Flex.MinWidth = fluidui.Length{}
		if tab.Type == tabTypeSettings {
			center.Flex.MinWidth = fluidui.Px(760)
		}
	}
	if restored {
		return
	}
	var el fluidui.Element
	switch tab.Type {
	case tabTypeStart:
		el = n.buildStartPage(tab)
	case tabTypeTerminal:
		if tab.termCtrl != nil {
			el = tab.termCtrl.build()
			if len(tab.wsPanes) > 0 {
				panes := []fluidui.Element{el}
				for _, pane := range tab.wsPanes {
					panes = append(panes, pane.build())
				}
				el = fluidui.NewResizable(fluidui.ResizableProps{Options: fluidui.ResizableOptions{WithHandle: true, Vertical: tab.vertical}}, panes...).ID("split-" + tab.ID).Grow(1).Fill()
			}
		}
	case tabTypeWorkspace:
		el = n.buildWorkspaceTab(tab)
	case tabTypeSFTP:
		if tab.sftpCtrl != nil {
			el = tab.sftpCtrl.build()
		}
	case tabTypeDatabase, tabTypeRedis, tabTypeMongoDB, tabTypeElasticsearch:
		if tab.dbCtrl != nil {
			el = tab.dbCtrl.build()
		}
	case tabTypeContainer:
		if tab.contCtrl != nil {
			el = tab.contCtrl.build()
		}
	case tabTypeK8s:
		if tab.k8sCtrl != nil {
			el = tab.k8sCtrl.build()
		}
	case tabTypeMonitor:
		if tab.monCtrl != nil {
			el = tab.monCtrl.build()
		}
	case tabTypeSettings:
		if tab.settingsCtrl != nil {
			el = tab.settingsCtrl.build()
		}
	case tabTypeTools:
		if tab.toolsCtrl != nil {
			el = tab.toolsCtrl.build()
		}
	case tabTypeRDP, tabTypeVNC, tabTypeSPICE, tabTypeX11Desktop:
		if tab.desktopCtrl != nil {
			el = tab.desktopCtrl.build()
		}
	case tabTypeWeb:
		if tab.webviewCtrl != nil {
			el = tab.webviewCtrl.build()
		}
	default:
		el = fluidui.FlexColumn(
			fluidui.Text(fmt.Sprintf("Unsupported tab type: %s", tab.Type)).Muted(),
		).Padding(24).Grow(1)
	}
	if view != nil {
		n.mountTerminal(tab, view, el)
	} else {
		n.replaceChildren("tab-content-host", el)
	}
}

func (n *NativeUI) panelRadius() float64 {
	if n.settings.UiPanelRadius != nil {
		r := float64(*n.settings.UiPanelRadius)
		if r >= 0 && r <= 16 {
			return r
		}
	}
	return 8
}

func (n *NativeUI) dockResizeHandle(sepID, hostID string, isLeft bool) fluidui.Element {
	el := fluidui.FlexColumn().
		ID(sepID).
		Width(fluidui.Px(6)).
		NoShrink()
	if el.Widget != nil {
		cur := fluidui.CursorEWResize
		el.Widget.CursorOverride = &cur
		var dragging bool
		var startX float64
		el.Widget.OnPointer = func(ev fluidui.PointerEvent) bool {
			switch ev.Phase {
			case fluidui.PointerPress:
				dragging = true
				startX = ev.X
				return true
			case fluidui.PointerMove:
				if !dragging {
					return false
				}
				dx := ev.X - startX
				if isLeft {
					w := n.sidebarWidth + dx
					if w < 200 {
						w = 200
					} else if w > 640 {
						w = 640
					}
					n.sidebarWidth = w
					if host, ok := n.ui.Lookup(hostID); ok && host != nil && host.Flex != nil {
						host.Flex.Width = fluidui.Px(w)
					}
				} else {
					w := n.rightPanelWidth - dx
					if w < 280 {
						w = 280
					} else if w > 720 {
						w = 720
					}
					n.rightPanelWidth = w
					if host, ok := n.ui.Lookup(hostID); ok && host != nil && host.Flex != nil {
						host.Flex.Width = fluidui.Px(w)
					}
				}
				return true
			case fluidui.PointerRelease, fluidui.PointerCancel:
				if dragging {
					dragging = false
					n.saveLocalUIState()
					return true
				}
			}
			return false
		}
	}
	return el
}

func (n *NativeUI) saveLocalUIState() {
	if n.app == nil || n.app.localStateStore == nil {
		return
	}
	sidebarVis := n.sidebarVisible
	bottomVis, explicit := n.bottomPanelVisible, n.bottomDockExplicit
	rightVis := n.rightPanelVisible
	sbW := int(n.sidebarWidth)
	aiW := int(n.rightPanelWidth)
	n.mu.RLock()
	var collapsed []string
	for id, open := range n.expandedGroups {
		if !open {
			collapsed = append(collapsed, id)
		}
	}
	n.mu.RUnlock()
	go func() {
		ls, err := n.app.localStateStore.Load()
		if err != nil {
			return
		}
		ls.SidebarVisible = sidebarVis
		if explicit {
			ls.NativeDockVisible = &bottomVis
		}
		ls.AISidebarVisible = rightVis
		ls.SidebarWidth = sbW
		ls.AISidebarWidth = aiW
		ls.CollapsedGroupIds = collapsed
		_ = n.app.localStateStore.Save(ls)
	}()
}

func (n *NativeUI) showCheckUpdateDialog() {
	statusProp := fluidui.NewProperty(n.T("settings.checking"))
	body := fluidui.FlexColumn(
		fluidui.Text("").BindText(statusProp).FontSize(13).Color(n.palette.TextPrimary),
	).Gap(10).Padding(8, 0)
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.close"), fluidui.ButtonProps{OnClick: n.closeModal}),
	).Justify(fluidui.JustifyEnd)
	n.showModal("check-update", n.T("settings.checkUpdate"), "uniTerm", 460, body, footer)
	go func() {
		src := "auto"
		if n.settings.UpdateSource != nil && *n.settings.UpdateSource != "" {
			src = *n.settings.UpdateSource
		}
		info, err := n.app.CheckForUpdate(src)
		n.post(func() {
			if err != nil {
				statusProp.Set(err.Error())
				return
			}
			if info == nil || !info.HasUpdate {
				statusProp.Set(fmt.Sprintf("%s (v%s)", n.T("settings.upToDate"), Version))
				return
			}
			statusProp.Set(fmt.Sprintf("v%s -> v%s\n%s", info.Current, info.Latest, info.ReleaseURL))
		})
	}()
}

func (n *NativeUI) showExportConnectionsDialog() {
	pathProp := fluidui.NewProperty("uniterm-connections.json")
	passProp := fluidui.NewProperty("")
	passInput := fluidui.Input().ID("export-pass").BindValue(passProp).Placeholder("••••••••").Height(fluidui.Px(34))
	passInput.Widget.Password = true
	body := fluidui.FlexColumn(
		fluidui.Text(n.T("importExport.export")).FontSize(12).Color(n.palette.TextMuted),
		fluidui.Input().ID("export-path").BindValue(pathProp).Placeholder("/path/to/uniterm-export.json").Height(fluidui.Px(34)),
		fluidui.Text(n.T("conn.password")).FontSize(12).Color(n.palette.TextMuted),
		passInput,
	).Gap(8)
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}),
		fluidui.NewButton(n.T("importExport.export"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			dest := strings.TrimSpace(pathProp.Get())
			if dest == "" {
				return
			}
			pass := passProp.Get()
			n.closeModal()
			go func() {
				if err := n.app.ExportConnections(dest, pass); err != nil {
					n.toast(n.T("importExport.export"), err.Error(), fluidui.Destructive)
					return
				}
				n.toast(n.T("importExport.export"), dest, fluidui.Default)
			}()
		}}),
	).Gap(8).Justify(fluidui.JustifyEnd)
	n.showModal("export-conns", n.T("importExport.export"), "", 460, body, footer)
}

func (n *NativeUI) toggleSidebar() {
	n.sidebarVisible = !n.sidebarVisible
	n.saveLocalUIState()
	n.renderSidebar()
	n.renderHeader()
}

func (n *NativeUI) dockShown() bool {
	if n.bottomDockExplicit || n.bottomPanelVisible || n.bottomActiveView != panelMonitor {
		return n.bottomPanelVisible
	}
	t := n.monitorTarget()
	return t != nil && t.Conn != nil && t.Conn.Type == "ssh"
}
func (n *NativeUI) toggleBottomDock() {
	n.bottomPanelVisible = !n.dockShown()
	n.bottomDockExplicit = true
	n.saveLocalUIState()
	n.renderBottomDock()
	n.renderHeader()
}

func (n *NativeUI) toggleRightDock() {
	n.rightPanelVisible = !n.rightPanelVisible
	n.saveLocalUIState()
	n.renderRightDock()
	n.renderHeader()
}

func (n *NativeUI) closeOtherTabs(keepID string) {
	var toClose []string
	for _, t := range n.tabs {
		if t.ID != keepID {
			toClose = append(toClose, t.ID)
		}
	}
	for _, id := range toClose {
		n.closeTab(id)
	}
}

func (n *NativeUI) duplicateTab(tabID string) {
	for _, t := range n.tabs {
		if t.ID == tabID && t.Conn != nil {
			n.openConnection(*t.Conn)
			return
		}
	}
}

func (n *NativeUI) handleGlobalKey(k fluidui.Key, mods fluidui.Modifiers) bool {
	if n.dispatchShortcut(k, mods) {
		return true
	}
	if n.activeDialogID != "" || mods.Alt || mods.Shift {
		return false
	}
	cmdOrCtrl := mods.Control
	if runtime.GOOS == "darwin" {
		cmdOrCtrl = mods.Meta
	}
	if !cmdOrCtrl {
		return false
	}
	switch k {
	case fluidui.KeyT:
		n.openLocalTerminal("")
		return true
	case fluidui.KeyN:
		n.showConnectionFormDialog(nil, "")
		return true
	case fluidui.KeyW:
		if t := n.activeTab(); t != nil {
			n.tabAction(t, "close")
		}
		return true
	case fluidui.KeyB:
		n.toggleSidebar()
		return true
	case fluidui.KeyJ:
		n.toggleBottomDock()
		return true
	case fluidui.KeyI:
		n.toggleRightDock()
		return true
	case fluidui.KeyK:
		if !n.sidebarVisible {
			n.sidebarVisible = true
			n.renderSidebar()
			n.renderHeader()
		}
		_ = n.ui.Focus("sb-conn-search")
		return true
	case fluidui.Key1, fluidui.Key2, fluidui.Key3, fluidui.Key4, fluidui.Key5,
		fluidui.Key6, fluidui.Key7, fluidui.Key8, fluidui.Key9:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			idx := int(k[0] - '1')
			if idx >= 0 && idx < len(n.tabs) {
				n.activateTab(n.tabs[idx].ID)
				return true
			}
		}
	}
	return false
}

// onAppEvent handles every event emitted by App.emit() directly in-process.
func (n *NativeUI) onAppEvent(name string, data []any) {
	switch name {
	case "session:status":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]any)
		if !ok {
			return
		}
		sid, _ := m["id"].(string)
		status, _ := m["status"].(session.SessionStatus)
		errMsg, _ := m["errorMessage"].(string)
		proxyAddr, _ := m["proxyAddr"].(string)
		remoteDistro, _ := m["remoteDistro"].(string)
		n.post(func() {
			if st, ok := n.companionBySess[sid]; ok {
				if status == session.StatusConnected {
					st.listDir("")
				} else if status == session.StatusError {
					st.loading = false
					st.errMsg = errMsg
					st.refreshUI()
				}
				return
			}
			if tab, ok := n.sessionToTab[sid]; ok {
				if tab.desktopCtrl != nil {
					// The proxy listener is not a successful client handshake.
					// X11DesktopConnect returns a detailed error after its empty status event.
					if tab.Type == tabTypeX11Desktop && status == session.StatusError && errMsg == "" {
						return
					}
					if tab.Type == tabTypeX11Desktop || status == session.StatusDisconnected || status == session.StatusError {
						tab.desktopCtrl.state(status, errMsg)
					}
					return
				}
				wasConnected := tab.Status == session.StatusConnected
				if status != "" {
					tab.Status = status
					if n.bottomActiveView == panelMonitor && tab.Conn != nil && tab.Conn.Type == "ssh" {
						n.renderBottomDock()
					}
				}
				if errMsg != "" {
					tab.StatusErr = errMsg
				}
				if proxyAddr != "" {
					tab.ProxyAddr = proxyAddr
				}
				if remoteDistro != "" && tab.RemoteDistro != remoteDistro {
					tab.RemoteDistro = remoteDistro
					if tab.Conn != nil && tab.Conn.DetectedOS != remoteDistro {
						tab.Conn.DetectedOS = remoteDistro
						n.updateConnectionDetectedOS(tab.Conn.ID, remoteDistro)
					}
					n.renderSidebar()
					if active := n.activeTab(); active != nil && active.Type == tabTypeStart {
						n.renderActiveTab()
					}
				}
				n.renderHeader()
				if tab.termCtrl != nil {
					tab.termCtrl.updateStatus(status, errMsg)
					if tab.linkWhenReady && status == session.StatusConnected {
						n.aiCtrl.linked[sid] = true
						tab.linkWhenReady = false
					}
					if status == session.StatusDisconnected || status == session.StatusError {
						tab.broadcast = false
						tab.linkWhenReady = false
						delete(n.aiCtrl.linked, sid)
					}
					if n.rightPanelVisible {
						n.renderRightDock()
					}
				}
				if status == session.StatusConnected && !wasConnected {
					if tab.dbCtrl != nil {
						tab.dbCtrl.loadObjects()
					}
					if tab.monCtrl != nil {
						tab.monCtrl.refresh()
					}
					if tab.sftpCtrl != nil {
						tab.sftpCtrl.listLocal("")
						tab.sftpCtrl.listDir("")
					}
					// MobaXterm-style: automatically switch left sidebar to SSH companion SFTP files when SSH connects!
					if tab.termCtrl != nil && tab.Conn != nil && tab.Conn.Type == "ssh" && tab.Conn.FileTransferProto != "none" {
						if n.activeTabID == tab.ID && n.sidebarVisible {
							n.sidebarActiveView = panelFiles
							n.renderSidebar()
						}
					}
				} else if status == session.StatusError {
					if tab.dbCtrl != nil {
						tab.dbCtrl.errMsg = errMsg
						tab.dbCtrl.statusMsg = n.T("sftp.error")
						if n.activeTabID == tab.ID {
							n.renderActiveTab()
						}
					}
					if tab.monCtrl != nil {
						tab.monCtrl.errMsg = errMsg
						if n.activeTabID == tab.ID {
							n.renderActiveTab()
						}
					}
					if tab.sftpCtrl != nil {
						tab.sftpCtrl.loading = false
						tab.sftpCtrl.errMsg = errMsg
						if n.activeTabID == tab.ID {
							n.renderActiveTab()
						}
					}
				}
			}
		})

	case "terminal:cwd":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]any)
		if !ok {
			return
		}
		sid, _ := m["sessionId"].(string)
		cwd, _ := m["cwd"].(string)
		n.post(func() {
			if tab, ok := n.sessionToTab[sid]; ok {
				tab.CWD = cwd
				if tab.termCtrl != nil {
					tab.termCtrl.updateCWD(cwd)
				}
				if tab.companionSFTP != nil && cwd != "" && cwd != tab.companionSFTP.cwd &&
					n.settings.Terminal.FollowTerminalPath != nil && *n.settings.Terminal.FollowTerminalPath {
					tab.companionSFTP.listDir(cwd)
				}
			}
		})

	case "webproxy:page":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]string)
		if !ok {
			return
		}
		pid := m["id"]
		title := m["title"]
		pageURL := m["url"]
		n.post(func() {
			for _, tab := range n.tabs {
				if tab.WebProxyID == pid {
					if title != "" {
						tab.Title = title
					}
					if pageURL != "" {
						tab.WebURL = pageURL
					}
					n.renderHeader()
					if tab.webviewCtrl != nil {
						tab.webviewCtrl.updateAddress(pageURL)
					}
					break
				}
			}
		})

	case "app:open-settings":
		n.post(n.openSettingsTab)

	case "app:open-about":
		n.post(n.showAboutDialog)

	case "store:connections:changed", "store:connections:delta":
		n.post(func() {
			if !n.credentialsReady() {
				return
			}
			n.reloadStoreData()
			n.renderSidebar()
			if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
				n.renderActiveTab()
			}
		})
	case "ai:token":
		n.aiCtrl.handleToken(data)
	}
}

func (n *NativeUI) updateConnectionDetectedOS(connID, distro string) {
	if connID == "" || distro == "" {
		return
	}
	n.mu.Lock()
	for i := range n.connections {
		if n.connections[i].ID == connID {
			n.connections[i].DetectedOS = distro
			break
		}
	}
	n.mu.Unlock()
	// Detection is informational. Never rewrite the credential store or
	// trigger sync merely because a terminal reported its OS.
}

func connectionTypeIcon(connType string) lucide.Icon {
	switch strings.ToLower(connType) {
	case tabTypeStart:
		return lucide.SquarePlus
	case "ssh":
		return lucide.SquareTerminal
	case "telnet":
		return lucide.Terminal
	case "winrm":
		return lucide.MonitorCog
	case "mosh":
		return lucide.Zap
	case "local":
		return lucide.Laptop
	case "wsl":
		return lucide.LaptopMinimal
	case "serial":
		return lucide.Cable
	case "tcp":
		return lucide.ArrowLeftRight
	case tabTypeWorkspace:
		return lucide.LayoutDashboard
	case tabTypeSFTP:
		return lucide.Folders
	case "scp":
		return lucide.FileUp
	case "ftp":
		return lucide.FolderUp
	case "smb":
		return lucide.HardDrive
	case "s3":
		return lucide.Cloud
	case "webdav":
		return lucide.Globe
	case "local-file":
		return lucide.Folder
	case tabTypeDatabase, "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		return lucide.Database
	case tabTypeRedis, "valkey", tabTypeMongoDB, tabTypeElasticsearch, "opensearch":
		return lucide.DatabaseZap
	case tabTypeContainer, "docker", "podman":
		return lucide.Box
	case tabTypeK8s, "kubernetes":
		return lucide.Boxes
	case tabTypeMonitor:
		return lucide.Activity
	case tabTypeSettings:
		return lucide.Settings
	case tabTypeTools:
		return lucide.Wrench
	case tabTypeRDP:
		return lucide.Monitor
	case tabTypeVNC:
		return lucide.MonitorSmartphone
	case tabTypeSPICE:
		return lucide.MonitorCloud
	case tabTypeX11Desktop:
		return lucide.AppWindow
	case tabTypeWeb:
		return lucide.Globe
	default:
		return lucide.Server
	}
}

func tabIconForType(tabType string, conn *session.ConnectionConfig) lucide.Icon {
	t := tabType
	if conn != nil && conn.Type != "" && (tabType == tabTypeTerminal || tabType == tabTypeSFTP) {
		t = conn.Type
	}
	return connectionTypeIcon(t)
}

func shortShellName(shellPath string) string {
	s := strings.ReplaceAll(shellPath, "\\", "/")
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimSuffix(s, ".exe")
}

// Register on the UI thread before reconciling the current backend state.
// Fast file/monitor connections can finish before the create call returns.
func (n *NativeUI) attachSession(tab *uiTab, info *session.SessionInfo) bool {
	if tab.closed {
		go n.app.CloseSession(info.ID)
		return false
	}
	tab.SessionID = info.ID
	n.sessionToTab[info.ID] = tab
	state := info.Status
	if n.app.sessionManager != nil {
		if live, ok := n.app.sessionManager.Get(info.ID); ok {
			state = live.Status()
		}
	}
	if state == session.StatusConnected || state == session.StatusError {
		msg := ""
		if state == session.StatusError {
			msg = "Connection failed"
		}
		n.onAppEvent("session:status", []any{map[string]any{"id": info.ID, "status": state, "errorMessage": msg}})
	}
	return true
}

// Hide docks temporarily instead of crushing their controls into a narrow column.
// Keep user visibility and preferred widths unchanged when switching tabs.
func (n *NativeUI) fitSettingsDocks(settings bool, width float64) bool {
	available := width - 760 - 24
	left, right := n.sidebarVisible, n.rightPanelVisible
	if settings {
		if left && available < n.sidebarWidth {
			left = false
		}
		if left {
			available -= n.sidebarWidth
		}
		if available < n.rightPanelWidth {
			right = false
		}
	}
	changed := false
	for _, side := range []struct {
		id      string
		visible bool
	}{{"left", left}, {"right", right}} {
		for _, suffix := range []string{"-dock-host", "-dock-sep"} {
			if w, ok := n.ui.Lookup(side.id + suffix); ok && w.Hidden == side.visible {
				w.Hidden = !side.visible
				changed = true
			}
		}
	}
	return changed
}
