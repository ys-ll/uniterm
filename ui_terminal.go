//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

// uiTerminalTab manages a single native GPU-rendered FluidUI terminal session.
type uiTerminalTab struct {
	nui                  *NativeUI
	tab                  *uiTab
	term                 *fluidui.Terminal
	writeDone            chan struct{}
	mounted              bool
	mountID              uint64
	sessionID            string
	zoom                 float64
	cellFont, cellHeight float64
	cast                 string
	cols                 int
	rows                 int

	mu             sync.Mutex
	outputRevision uint64
	gutter         *terminalRows
	replayBuf      terminalReplay
	plainHistory   []string // rolling plain-text lines for instant in-terminal search
	cwd            string
	status         session.SessionStatus
	errMsg         string
	searchOpen     bool
	searchQuery    string
	loggingEnabled bool
	logPath        string

	cwdProp       *fluidui.Property[string]
	statusProp    *fluidui.Property[string]
	searchResProp *fluidui.Property[string]
}

func newUITerminalTab(nui *NativeUI, tab *uiTab) *uiTerminalTab {
	return &uiTerminalTab{
		nui:           nui,
		tab:           tab,
		cols:          120,
		rows:          36,
		status:        session.StatusConnecting,
		cwdProp:       fluidui.NewProperty(""),
		statusProp:    fluidui.NewProperty(nui.T("companion.connecting")),
		searchResProp: fluidui.NewProperty(""),
	}
}

func (tc *uiTerminalTab) connect() { tc.connectFrom("") }
func (tc *uiTerminalTab) connectFrom(source string) {
	if tc.tab.Conn == nil {
		return
	}
	cfg := *tc.tab.Conn
	cfg.InitialCols = tc.cols
	cfg.InitialRows = tc.rows

	sessType := cfg.Type
	if sessType == "" {
		sessType = "local"
	}

	tc.tab.generation++
	gen := tc.tab.generation
	go func() {
		var info *session.SessionInfo
		var err error
		if source != "" {
			info, err = tc.nui.app.DuplicateSSHChannel(source, cfg)
		} else {
			info, err = tc.nui.app.createSession(sessType, cfg, true)
		}
		tc.nui.post(func() {
			if tc.tab.closed || gen != tc.tab.generation {
				if err == nil {
					go tc.nui.app.CloseSession(info.ID)
				}
				return
			}
			if err != nil {
				tc.updateStatus(session.StatusError, err.Error())
				tc.writeOutput([]byte(err.Error() + "\r\n"))
				return
			}
			tc.sessionID, tc.tab.SessionID = info.ID, info.ID
			tc.nui.sessionToTab[info.ID] = tc.tab
			tc.nui.terminalBySess[info.ID] = tc
			tc.nui.terminalIDs.Store(info.ID, &terminalBatch{})
			tc.nui.app.RegisterSessionForPanel(info.ID, tc.tab.ID)
			tc.nui.renderHeader()
			cfg.InitialCols, cfg.InitialRows = tc.cols, tc.rows
			if err := tc.nui.app.SessionStart(info.ID, cfg); err != nil {
				tc.updateStatus(session.StatusError, err.Error())
				tc.writeOutput([]byte(err.Error() + "\r\n"))
			}
		})
	}()
}

func (tc *uiTerminalTab) reconnect() {
	tc.stopCast()
	tc.tab.broadcast = false
	if tc.sessionID != "" {
		old := tc.sessionID
		delete(tc.nui.aiCtrl.linked, old)
		tc.tab.Status = session.StatusConnecting
		if tc.nui.rightPanelVisible {
			tc.nui.renderRightDock()
		}
		tc.nui.app.UnregisterSession(old)
		delete(tc.nui.sessionToTab, old)
		delete(tc.nui.terminalBySess, old)
		tc.nui.terminalIDs.Delete(old)
		go func() { _ = tc.nui.app.CloseSession(old) }()
		tc.sessionID = ""
		tc.tab.SessionID = ""
		if tc.nui.bottomActiveView == panelMonitor {
			tc.nui.renderBottomDock()
		}
	}
	tc.updateStatus(session.StatusConnecting, "")
	if tc.term != nil {
		_ = tc.term.Clear()
	}
	tc.outputRevision++
	tc.replayBuf = terminalReplay{}
	tc.resetGutter()
	tc.plainHistory = nil
	tc.connect()
}

func (tc *uiTerminalTab) writeOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	if tc.cast != "" {
		if err := tc.nui.app.RecorderWriteData(tc.cast, string(data)); err != nil {
			tc.stopCast()
			tc.nui.toast(tc.nui.T("record.menu"), err.Error(), fluidui.Destructive)
		}
	}
	// Record plain lines for terminal search (keep last 2000 lines)
	tc.mu.Lock()
	tc.outputRevision++
	tc.replayBuf.push(data)
	if tc.gutter != nil {
		tc.gutter.write(data)
	}
	for _, line := range strings.Split(string(data), "\n") {
		clean := strings.TrimRight(line, "\r")
		if clean != "" {
			tc.plainHistory = append(tc.plainHistory, clean)
		}
	}
	if len(tc.plainHistory) > 2000 {
		tc.plainHistory = tc.plainHistory[len(tc.plainHistory)-2000:]
	}
	if tc.term == nil || !tc.mounted {
		tc.mu.Unlock()
		return
	}
	tc.mu.Unlock()
	_, _ = tc.term.Write(data)
}

func (tc *uiTerminalTab) runSearch(q string) {
	tc.searchQuery = q
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		tc.searchResProp.Set("")
		return
	}
	tc.mu.Lock()
	lines := append([]string(nil), tc.plainHistory...)
	tc.mu.Unlock()
	matches := 0
	for _, l := range lines {
		if strings.Contains(strings.ToLower(l), q) {
			matches++
		}
	}
	tc.searchResProp.Set(fmt.Sprintf("%d matches", matches))
}

// The retained context menu survives tab switches and log toggles.
func (tc *uiTerminalTab) syncLogMenu() {
	if w, ok := tc.nui.ui.Lookup("term-ctx-" + tc.tab.ID); ok {
		for i, opt := range w.Options {
			if opt.Value == "log" {
				w.Options[i].Checked = tc.loggingEnabled
				return
			}
		}
	}
}

func (tc *uiTerminalTab) toggleLogging() {
	if tc.loggingEnabled {
		go func() {
			_ = tc.nui.app.DisableSessionOutputLog(tc.tab.ID)
			tc.nui.post(func() { tc.loggingEnabled = false; tc.logPath = ""; tc.syncLogMenu(); tc.nui.renderHeader() })
			tc.nui.toast("Session Log", "Stopped", fluidui.Default)
		}()
		return
	}
	go func() {
		p, err := tc.nui.app.EnableSessionOutputLog(tc.tab.ID, "")
		if err != nil {
			tc.nui.toast(tc.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		tc.nui.post(func() {
			if tc.tab.closed {
				go tc.nui.app.DisableSessionOutputLog(tc.tab.ID)
				return
			}
			tc.loggingEnabled = true
			tc.logPath = p
			tc.syncLogMenu()
			tc.nui.renderHeader()
		})
		tc.nui.toast("Session Log", p, fluidui.Default)
	}()
}

func (tc *uiTerminalTab) showMultilinePasteDialog() {
	text := ""
	if tc.nui.w3app != nil {
		text, _ = tc.nui.w3app.Clipboard.Text()
	}
	// Single-line text or direct-paste setting sends straight to terminal without modal interruption.
	if text != "" && (!strings.ContainsAny(text, "\r\n") || tc.nui.settings.Terminal.MultilinePaste == "direct") {
		if tc.term != nil {
			_ = tc.term.SendPaste(text)
		} else {
			tc.sendCommand(text)
		}
		return
	}
	pasteProp := fluidui.NewProperty(text)
	lineCount := strings.Count(text, "\n") + 1
	body := fluidui.FlexColumn(
		fluidui.Text(tc.nui.T("terminal.multilinePasteWarning", "n", fmt.Sprintf("%d", lineCount))).FontSize(12).Color(tc.nui.palette.TextMuted),
		fluidui.Textarea().ID("term-paste-area").BindValue(pasteProp).Width(fluidui.Percent(100)).Height(fluidui.Px(180)),
	).Gap(8).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(tc.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: tc.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(tc.nui.T("common.confirm"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				txt := pasteProp.Get()
				tc.nui.closeModal()
				if txt != "" {
					if tc.term != nil {
						_ = tc.term.SendPaste(txt)
					} else {
						tc.sendCommand(txt)
					}
				}
			},
		}),
	).Gap(8).Width(fluidui.Percent(100))
	tc.nui.showModal("dlg-term-paste", tc.nui.T("terminal.multilinePasteTitle"), "", 480, body, footer)
}

func (tc *uiTerminalTab) updateStatus(status session.SessionStatus, errMsg string) {
	tc.status = status
	tc.errMsg = errMsg
	label := string(status)
	switch status {
	case session.StatusConnected:
		// A split may change dimensions while the PTY is being created.
		// Publish the current size only once the session can receive it.
		if tc.sessionID != "" && tc.cols > 0 && tc.rows > 0 {
			go tc.nui.app.SessionResize(tc.sessionID, tc.cols, tc.rows)
		}
		label = tc.nui.T("vnc.connected")
	case session.StatusConnecting:
		label = tc.nui.T("companion.connecting")
	case session.StatusDisconnected:
		label = tc.nui.T("vnc.disconnected")
	case session.StatusError:
		if errMsg != "" {
			label = tc.nui.T("sftp.error") + ": " + errMsg
		} else {
			label = tc.nui.T("sftp.error")
		}
	}
	tc.statusProp.Set(label)
}

func (tc *uiTerminalTab) updateCWD(cwd string) {
	tc.cwd = cwd
	tc.cwdProp.Set(cwd)
}

func (tc *uiTerminalTab) sendCommand(cmd string) {
	if tc.sessionID == "" || cmd == "" {
		return
	}
	sid := tc.sessionID
	prev := tc.writeDone
	done := make(chan struct{})
	tc.writeDone = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		_ = tc.nui.app.SessionWrite(sid, cmd)
	}()
}

// Present in the preview built by scripts/fluidgo. Stock Wails builds
// continue using their own fixed line height for both fit and gutter.
type terminalMetrics interface {
	SetUniTermMetrics(font, height float64) error
}

func (tc *uiTerminalTab) displayFont() float64 {
	font := float64(tc.nui.settings.Terminal.FontSize)
	if font < 7 {
		font = 14
	}
	return min(40, max(8, font+tc.zoom))
}

func gutterWidth(font float64) float64 {
	return math.Max(24, math.Ceil(5*fluidui.TerminalCellWidth(font))+8)
}

func (tc *uiTerminalTab) applyMetrics() bool {
	font := tc.displayFont()
	metrics, ok := any(tc.term).(terminalMetrics)
	if tc.term == nil || !ok {
		return font == tc.cellFont
	}
	height := math.Round(font * 1.15)
	if font == tc.cellFont && height == tc.cellHeight {
		return true
	}
	if metrics.SetUniTermMetrics(font, height) != nil {
		return false
	}
	tc.cellFont, tc.cellHeight = font, height
	if w, ok := tc.nui.ui.Lookup("term-gutter-" + tc.tab.ID); ok {
		w.Flex.Width = fluidui.Px(gutterWidth(font))
	}
	return true
}

func (tc *uiTerminalTab) build() fluidui.Element {
	p := tc.nui.palette
	fontSize := tc.displayFont()
	tc.cellFont, tc.cellHeight = fontSize, math.Ceil(fontSize*1.55)
	scrollback := tc.nui.settings.Terminal.MaxHistoryLines
	if scrollback <= 0 {
		scrollback = 5000
	}
	termTheme := resolveTerminalTheme(tc.nui.settings.Terminal.Theme, p)

	tc.mounted = false
	tc.gutter = nil
	tc.mountID++
	mountID := tc.mountID
	resizeSession := func(cols, rows int) {
		if cols <= 0 || rows <= 0 {
			return
		}
		tc.cols, tc.rows = cols, rows
		if tc.gutter != nil {
			tc.gutter.resize(cols, rows)
		}
		if tc.sessionID != "" && tc.status == session.StatusConnected {
			go tc.nui.app.SessionResize(tc.sessionID, cols, rows)
		}
	}
	termEl := fluidui.NewTerminal(fluidui.TerminalOptions{
		Columns:    tc.cols,
		Rows:       tc.rows,
		Scrollback: scrollback,
		FontSize:   fontSize,
		Theme:      &termTheme,
		OnInput: func(data string) {
			if tc.sessionID != "" {
				tc.sendCommand(data)
				for _, target := range tc.nui.tabs {
					if target.broadcast && target.termCtrl != nil && target.termCtrl != tc && target.Status == session.StatusConnected {
						target.termCtrl.sendCommand(data)
					}
				}
			}
		},
		OnResponse: func(resp string) {
			if !tc.mounted {
				return
			}
			if tc.sessionID != "" {
				tc.sendCommand(resp)
			}
		},
		OnResize: resizeSession,
		OnTitle: func(title string) {
			if title != "" {
				tc.tab.Title = title
				tc.nui.renderHeader()
			}
		},
	}).ID("term-widget-" + tc.tab.ID).Grow(1).Fill().Into(&tc.term)

	// Match discrete terminal scrollback. Do not ease past the first row.
	termEl.Widget.ScrollArea.Behavior = fluidui.ScrollInstant
	fit := func(w *fluidui.Widget) bool {
		// FluidUI's OnResize only handles terminal escape sequences. Track actual
		// pane geometry too, including Dock changes, font changes and splits.
		if tc.mountID == mountID && tc.term != nil && tc.cellHeight > 0 {
			cols := int((w.Bounds.W - 16) / fluidui.TerminalCellWidth(tc.cellFont))
			rows := int((w.Bounds.H - 16) / tc.cellHeight)
			if cols > 0 && rows > 0 && (cols != tc.cols || rows != tc.rows) {
				if err := tc.term.Resize(cols, rows); err == nil {
					resizeSession(cols, rows)
					return true
				}
			}
		}

		return false
	}
	// Keep the last focused pane when the Dock takes keyboard focus.
	stepTerminal := termEl.Widget.OnStep
	if stepTerminal == nil {
		termEl.Widget.OnStepPending = func() bool { return false }
	}
	termEl.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
		if ui.Focused() == w.ID && tc.nui.lastPane != tc {
			tc.nui.lastPane = tc
			tc.nui.post(func() {
				if tc.nui.lastPane == tc && tc.nui.bottomActiveView == panelMonitor {
					tc.nui.renderBottomDock()
				}
			})
		}
		changed := stepTerminal != nil && stepTerminal(ui, w)
		changed = fit(w) || changed
		if w.ContentHeight <= w.Bounds.H && w.ScrollY != 0 {
			_ = ui.ScrollTo(w.ID, 0, 0)
			changed = true
		}
		return changed
	}

	// Right-click context menu on the terminal (Copy, Paste, Search, Clear, Reconnect, Log, SFTP, Monitor)
	ctxOpts := []fluidui.SelectOption{
		{Value: "copy", Label: tc.nui.T("common.copy"), Icons: fluidui.IconSlots{Leading: lucide.Copy}},
		{Value: "paste", Label: tc.nui.T("common.paste"), Icons: fluidui.IconSlots{Leading: lucide.ClipboardPaste}},
		{Value: "search", Label: tc.nui.T("sidebar.searchPlaceholder"), Icons: fluidui.IconSlots{Leading: lucide.Search}},
		{Value: "clear", Label: tc.nui.T("terminal.clearScrollback"), Icons: fluidui.IconSlots{Leading: lucide.Trash}},
		{Value: "reconnect", Label: tc.nui.T("tab.reconnect"), Icons: fluidui.IconSlots{Leading: lucide.RefreshCw}},
		{Value: "log", Label: tc.nui.T("settings.sessionLogSection"), Icons: fluidui.IconSlots{Leading: lucide.FileText}, Checked: tc.loggingEnabled},
		{Value: "newtab", Label: tc.nui.T("startTab.defaultName"), Icons: fluidui.IconSlots{Leading: lucide.Plus}},
	}
	if tc.tab.Conn != nil && tc.tab.Conn.Type == "ssh" {
		ctxOpts = append(ctxOpts,
			fluidui.SelectOption{Value: "sftp", Label: tc.nui.T("sidebar.connectSftp"), Icons: fluidui.IconSlots{Leading: lucide.FolderOpen}},
			fluidui.SelectOption{Value: "monitor", Label: tc.nui.T("header.monitor"), Icons: fluidui.IconSlots{Leading: lucide.Activity}},
		)
	}
	// Track row history even when numbers are hidden so toggling is lossless.
	numbers := tc.nui.settings.Terminal.ShowLineNumbers
	tc.gutter = newTerminalRows(tc.cols, tc.rows, scrollback)
	tc.gutter.write(tc.replayBuf.bytes())
	gutter := tc.buildLineNumberGutter(fontSize, termTheme.Background)
	gutter.Widget.Hidden = numbers == nil || !*numbers
	termBody := fluidui.FlexRow(gutter, termEl).ID("term-row-" + tc.tab.ID).Grow(1).Fill()
	termWithMenu := fluidui.NewContextMenu(fluidui.ContextMenuProps{
		Options: ctxOpts,
		OnAction: func(val string) {
			switch val {
			case "copy":
				if tc.term != nil {
					tc.term.CopySelection()
				}
			case "paste":
				tc.showMultilinePasteDialog()
			case "search":
				tc.searchOpen = !tc.searchOpen
				tc.nui.renderActiveTab()
			case "clear":
				tc.clearBuffer()
			case "reconnect":
				tc.reconnect()
			case "log":
				tc.toggleLogging()
			case "newtab":
				tc.nui.openStartTab()
			case "sftp":
				if tc.tab.Conn != nil {
					cfg := *tc.tab.Conn
					cfg.Type = "sftp"
					tc.nui.openConnection(cfg)
				}
			case "monitor":
				if tc.tab.Conn != nil {
					cfg := *tc.tab.Conn
					cfg.Type = "monitor"
					tc.nui.openConnection(cfg)
				}
			}
		},
	}, termBody).ID("term-ctx-" + tc.tab.ID).Grow(1).Fill()

	// Into binds only when AddChildTree mounts the widget. Replay after mount
	// and suppress terminal replies to old control sequences during replay.
	tc.nui.post(func() {
		if tc.tab.closed || tc.mountID != mountID || tc.term == nil {
			return
		}
		root, ok := tc.nui.ui.Lookup("term-widget-" + tc.tab.ID)
		if !ok || root != tc.term.Root() {
			return
		}
		tc.applyMetrics()
		fit(root)
		if prefix := tc.replayBuf.bytes(); len(prefix) > 0 {
			_, _ = tc.term.Write(prefix)
		}
		tc.mounted = true
		if tc.nui.ui.Visible(root.ID) {
			tc.nui.ui.RestoreFocus(root.ID)
		}
	})
	var children []fluidui.Element
	searchBar := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       tc.searchQuery,
			Placeholder: tc.nui.T("sidebar.searchPlaceholder"),
			OnChange:    tc.runSearch,
		}).ID("term-search-input-"+tc.tab.ID).Width(fluidui.Px(240)).Height(fluidui.Px(26)),
		fluidui.Text("").BindText(tc.searchResProp).FontSize(11).Color(p.TextMuted).Grow(1),
		iconBtn("term-search-close-"+tc.tab.ID, lucide.X, 14, 24, p.TextMuted, func() {
			tc.searchOpen = false
			tc.nui.renderActiveTab()
		}),
	).Gap(8).Padding(4, 10, 4, 10).Align(fluidui.AlignCenter).Height(fluidui.Px(32)).Background(fluidui.Solid(p.BgSurface)).NoShrink()
	searchBar = searchBar.ID("term-search-bar-" + tc.tab.ID)
	searchBar.Widget.Hidden = !tc.searchOpen
	children = append(children, searchBar)
	children = append(children, termWithMenu)

	return fluidui.FlexColumn(children...).
		ID("term-tab-root-" + tc.tab.ID).
		Grow(1).Fill().
		Background(fluidui.Solid(termTheme.Background))
}

// buildLineNumberGutter renders a GPU-drawn line-number gutter synchronized
// with fluidui.Terminal's current cell height, 8px top
// padding, and live ScrollY / ContentHeight.
func (tc *uiTerminalTab) buildLineNumberGutter(fontSize float64, bg color.Color) fluidui.Element {
	p := tc.nui.palette

	var revision uint64
	var cols int
	ink := p.TextMuted
	if p.Dark {
		ink = nrgba(0xa1a1aa)
	}

	gutter := fluidui.NewCustom(func(r *fluidui.Renderer, bounds fluidui.Rect) {
		fontSize, lineH := tc.cellFont, tc.cellHeight
		r.Fill(bounds, 0, bg)
		r.Fill(fluidui.Rect{X: bounds.X + bounds.W - 1, Y: bounds.Y, W: 1, H: bounds.H}, 0, p.BorderSubtle)
		if tc.term == nil || tc.term.Root() == nil || lineH <= 0 {
			return
		}
		root := tc.term.Root()
		scrollY := root.ScrollY
		revision, cols = tc.outputRevision, tc.cols
		if tc.gutter == nil || tc.gutter.alternate {
			return
		}
		labels := tc.gutter.labels
		totalLines := int(math.Round((root.ContentHeight - 16) / lineH))
		if totalLines < tc.rows {
			totalLines = tc.rows
		}
		start := max(0, int(math.Floor((scrollY-8)/lineH)))
		end := min(totalLines, int(math.Ceil((scrollY+bounds.H)/lineH)))
		r.Clip(bounds, 0, func() {
			for row := start; row < end; row++ {
				y := bounds.Y + 8 + float64(row)*lineH - scrollY
				if y+lineH < bounds.Y || y > bounds.Y+bounds.H {
					continue
				}
				idx := row + max(0, len(labels)-totalLines)
				if idx >= len(labels) || labels[idx] == 0 {
					continue
				}
				label := strconv.Itoa(labels[idx])
				r.Text(fluidui.Rect{X: bounds.X + bounds.W - 8 - float64(len(label))*fluidui.TerminalCellWidth(fontSize), Y: y, W: bounds.W - 10, H: lineH}, label, fontSize, 400, ink, false)
			}
		})
	}).ID("term-gutter-" + tc.tab.ID).Width(fluidui.Px(gutterWidth(fontSize))).NoShrink()

	if gutter.Widget != nil {
		gutter.Widget.FontFamily = fluidui.MonospaceFont
		lastScroll := -1.0
		lastContentH := -1.0
		gutter.Widget.OnStepPending = func() bool { return false }
		gutter.Widget.OnStep = func(_ *fluidui.UI, _ *fluidui.Widget) bool {
			if tc.term == nil || tc.term.Root() == nil {
				return false
			}
			root := tc.term.Root()
			if root.ScrollY == lastScroll && root.ContentHeight == lastContentH && revision == tc.outputRevision && cols == tc.cols {
				return false
			}
			lastScroll = root.ScrollY
			lastContentH = root.ContentHeight
			return true
		}
	}
	return gutter
}

func (n *NativeUI) buildWorkspaceTab(tab *uiTab) fluidui.Element {
	p := n.palette
	if len(tab.wsPanes) == 0 {
		// 1:1 WorkspaceView.vue empty canvas: centered LayoutGrid + "将连接拖动到此处加入工作区"
		// Right-click allows adding any saved connection or a local terminal into this workspace.
		n.mu.RLock()
		conns := append([]session.ConnectionConfig(nil), n.connections...)
		n.mu.RUnlock()

		var menuOpts []fluidui.SelectOption
		menuOpts = append(menuOpts, n.menuItem("add-local", "conn.startLocalTerminal", lucide.SquareTerminal))
		if len(conns) > 0 {
			menuOpts = append(menuOpts, fluidui.SelectOption{Kind: fluidui.MenuSeparator})
			for _, c := range conns {
				if isNativeTerminal(c.Type) {
					menuOpts = append(menuOpts, fluidui.SelectOption{
						Value: "add-conn:" + c.ID,
						Label: c.Name,
						Icons: fluidui.IconSlots{Leading: lucide.SquareTerminal},
					})
				}
			}
		}

		empty := fluidui.FlexColumn(
			fluidui.NewIcon(lucide.LayoutGrid, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(36)).Height(fluidui.Px(36)).NoShrink(),
			fluidui.Text(n.T("workspace.dropHint")).FontSize(14).Color(p.TextMuted),
		).ID("ws-empty-" + tab.ID).Gap(12).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))

		return fluidui.NewContextMenu(fluidui.ContextMenuProps{
			Options: menuOpts,
			OnAction: func(act string) {
				if act == "add-local" {
					cfg := session.ConnectionConfig{ID: "local-ws-" + uuid.NewString()[:6], Name: n.T("conn.startLocalTerminal"), Type: "local"}
					n.addWorkspacePane(tab, cfg)
					return
				}
				if cid, ok := strings.CutPrefix(act, "add-conn:"); ok {
					for _, c := range conns {
						if c.ID == cid {
							n.addWorkspacePane(tab, c)
							return
						}
					}
				}
			},
		}, empty).ID("ws-root-" + tab.ID).Grow(1).Fill()
	}

	if len(tab.wsPanes) == 1 {
		return fluidui.FlexColumn(tab.wsPanes[0].build()).ID("ws-root-" + tab.ID).Grow(1).Fill()
	}
	var panes []fluidui.Element
	for _, pane := range tab.wsPanes {
		panes = append(panes, pane.build())
	}
	opts := fluidui.ResizableOptions{WithHandle: true, Vertical: tab.vertical}
	return fluidui.NewResizable(fluidui.ResizableProps{
		Options: opts,
	}, panes...).ID("ws-root-" + tab.ID).Grow(1).Fill()
}

func (n *NativeUI) addWorkspacePane(tab *uiTab, cfg session.ConnectionConfig) {
	cCopy := cfg
	sub := &uiTab{
		ID:    "pane-" + uuid.NewString()[:8],
		Type:  tabTypeTerminal,
		Title: cCopy.Name,
		Conn:  &cCopy,
	}
	pane := newUITerminalTab(n, sub)
	tab.wsPanes = append(tab.wsPanes, pane)
	n.renderActiveTab()
	pane.connect()
}

// terminalReplay retains the newest bytes without copying the entire screen per read.
const replayCapacity = 128 << 10

type terminalReplay struct {
	buf  []byte
	next int
}

func (r *terminalReplay) push(data []byte) {
	if len(data) >= replayCapacity {
		data = data[len(data)-replayCapacity:]
		r.next = 0
		r.buf = r.buf[:0]
	}
	if len(r.buf) < replayCapacity {
		n := min(replayCapacity-len(r.buf), len(data))
		r.buf = append(r.buf, data[:n]...)
		data = data[n:]
	}
	if len(data) > 0 {
		n := copy(r.buf[r.next:], data)
		copy(r.buf, data[n:])
		r.next = (r.next + len(data)) % replayCapacity
	}
}
func (r *terminalReplay) bytes() []byte {
	out := make([]byte, 0, len(r.buf))
	out = append(out, r.buf[r.next:]...)
	return append(out, r.buf[:r.next]...)
}

func (tc *uiTerminalTab) detach() {
	tc.stopCast()
	if tc.sessionID != "" {
		tc.nui.app.UnregisterSession(tc.sessionID)
	}
	go tc.nui.app.DisableSessionOutputLog(tc.tab.ID)
}

// Queue one UI callback per burst instead of one callback per PTY read.
type terminalBatch struct {
	mu   sync.Mutex
	data []byte
}

func (b *terminalBatch) enqueue(n *NativeUI, id, chunk string) {
	if chunk == "" {
		return
	}
	b.mu.Lock()
	pending := len(b.data) > 0
	b.data = append(b.data, chunk...)
	b.mu.Unlock()
	if pending {
		return
	}
	n.post(func() {
		b.mu.Lock()
		data := b.data
		b.data = nil
		b.mu.Unlock()
		if tc := n.terminalBySess[id]; tc != nil && !tc.tab.closed {
			tc.writeOutput(data)
		}
	})
}
