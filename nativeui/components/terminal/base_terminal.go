//go:build fluidui && !server && !android

package terminal

import (
	"math"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

func (tc *Tab) UpdateStatus(status session.SessionStatus, errMsg string) {
	tc.status = status
	tc.errMsg = errMsg
	label := string(status)
	switch status {
	case session.StatusConnected:
		// A split may change dimensions while the PTY is being created.
		// Publish the current size only once the session can receive it.
		if tc.SessionID != "" && tc.Cols > 0 && tc.Rows > 0 {
			go tc.nui.App.SessionResize(tc.SessionID, tc.Cols, tc.Rows)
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

func (tc *Tab) UpdateCWD(cwd string) {
	tc.cwd = cwd
	tc.cwdProp.Set(cwd)
}

func (tc *Tab) SendCommand(cmd string) {
	if tc.SessionID == "" || cmd == "" {
		return
	}
	sid := tc.SessionID
	prev := tc.writeDone
	done := make(chan struct{})
	tc.writeDone = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		_ = tc.nui.App.SessionWrite(sid, cmd)
	}()
}

// Present in the preview built by scripts/fluidgo. Stock Wails builds
// continue using their own fixed line height for both fit and gutter.
type terminalMetrics interface {
	SetUniTermMetrics(font, height float64) error
}

func (tc *Tab) displayFont() float64 {
	font := float64(tc.nui.Settings.Terminal.FontSize)
	if font < 7 {
		font = 14
	}
	return min(40, max(8, font+tc.Zoom))
}

func gutterWidth(font float64) float64 {
	return math.Max(24, math.Ceil(5*fluidui.TerminalCellWidth(font))+8)
}

func (tc *Tab) ApplyMetrics() bool {
	font := tc.displayFont()
	metrics, ok := any(tc.Term).(terminalMetrics)
	if tc.Term == nil || !ok {
		return font == tc.CellFont
	}
	height := math.Round(font * 1.15)
	if font == tc.CellFont && height == tc.CellHeight {
		return true
	}
	if metrics.SetUniTermMetrics(font, height) != nil {
		return false
	}
	tc.CellFont, tc.CellHeight = font, height
	if w, ok := tc.nui.UI.Lookup("term-gutter-" + tc.Tab.ID); ok {
		w.Flex.Width = fluidui.Px(gutterWidth(font))
	}
	return true
}

func (tc *Tab) Build() fluidui.Element {
	p := tc.nui.Palette
	fontSize := tc.displayFont()
	tc.CellFont, tc.CellHeight = fontSize, math.Ceil(fontSize*1.55)
	scrollback := tc.nui.Settings.Terminal.MaxHistoryLines
	if scrollback <= 0 {
		scrollback = 5000
	}
	termTheme := uitheme.Terminal(tc.nui.Settings.Terminal.Theme, p)

	tc.Mounted = false
	tc.Gutter = nil
	tc.MountID++
	mountID := tc.MountID
	resizeSession := func(cols, rows int) {
		if cols <= 0 || rows <= 0 {
			return
		}
		tc.Cols, tc.Rows = cols, rows
		if tc.Gutter != nil {
			tc.Gutter.Resize(cols, rows)
		}
		if tc.SessionID != "" && tc.status == session.StatusConnected {
			go tc.nui.App.SessionResize(tc.SessionID, cols, rows)
		}
	}
	termEl := fluidui.NewTerminal(fluidui.TerminalOptions{
		Columns:    tc.Cols,
		Rows:       tc.Rows,
		Scrollback: scrollback,
		FontSize:   fontSize,
		Theme:      &termTheme,
		OnInput: func(data string) {
			if tc.SessionID != "" {
				tc.SendCommand(data)
				tc.events.Broadcast(tc, data)
			}
		},
		OnResponse: func(resp string) {
			if !tc.Mounted {
				return
			}
			if tc.SessionID != "" {
				tc.SendCommand(resp)
			}
		},
		OnResize: resizeSession,
		OnTitle: func(title string) {
			if title != "" {
				tc.Tab.Title = title
				tc.nui.RenderHeader()
			}
		},
	}).ID("term-widget-" + tc.Tab.ID).Grow(1).Fill().Into(&tc.Term)

	// Match discrete terminal scrollback. Do not ease past the first row.
	termEl.Widget.ScrollArea.Behavior = fluidui.ScrollInstant
	fit := func(w *fluidui.Widget) bool {
		// FluidUI's OnResize only handles terminal escape sequences. Track actual
		// pane geometry too, including Dock changes, font changes and splits.
		if tc.MountID == mountID && tc.Term != nil && tc.CellHeight > 0 {
			cols := int((w.Bounds.W - 16) / fluidui.TerminalCellWidth(tc.CellFont))
			rows := int((w.Bounds.H - 16) / tc.CellHeight)
			if cols > 0 && rows > 0 && (cols != tc.Cols || rows != tc.Rows) {
				if err := tc.Term.Resize(cols, rows); err == nil {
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
		if ui.Focused() == w.ID {
			tc.events.Focus(tc)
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
		{Value: "log", Label: tc.nui.T("settings.sessionLogSection"), Icons: fluidui.IconSlots{Leading: lucide.FileText}, Checked: tc.LoggingEnabled},
		{Value: "newtab", Label: tc.nui.T("startTab.defaultName"), Icons: fluidui.IconSlots{Leading: lucide.Plus}},
	}
	if tc.Tab.Conn != nil && tc.Tab.Conn.Type == "ssh" {
		ctxOpts = append(ctxOpts,
			fluidui.SelectOption{Value: "sftp", Label: tc.nui.T("sidebar.connectSftp"), Icons: fluidui.IconSlots{Leading: lucide.FolderOpen}},
			fluidui.SelectOption{Value: "monitor", Label: tc.nui.T("header.monitor"), Icons: fluidui.IconSlots{Leading: lucide.Activity}},
		)
	}
	// Track row history even when numbers are hidden so toggling is lossless.
	numbers := tc.nui.Settings.Terminal.ShowLineNumbers
	tc.Gutter = NewRows(tc.Cols, tc.Rows, scrollback)
	tc.Gutter.WriteChunk(tc.ReplayBuf.Bytes())
	gutter := tc.buildLineNumberGutter(fontSize, termTheme.Background)
	gutter.Widget.Hidden = numbers == nil || !*numbers
	termBody := fluidui.FlexRow(gutter, termEl).ID("term-row-" + tc.Tab.ID).Grow(1).Fill()
	termWithMenu := fluidui.NewContextMenu(fluidui.ContextMenuProps{
		Options: ctxOpts,
		OnAction: func(val string) {
			switch val {
			case "copy":
				if tc.Term != nil {
					tc.Term.CopySelection()
				}
			case "paste":
				tc.showMultilinePasteDialog()
			case "search":
				tc.SearchOpen = !tc.SearchOpen
				tc.nui.RenderActiveTab()
			case "clear":
				tc.ClearBuffer()
			case "reconnect":
				tc.Reconnect()
			case "log":
				tc.ToggleLogging()
			case "newtab":
				tc.events.OpenStartTab()
			case "sftp":
				if tc.Tab.Conn != nil {
					cfg := *tc.Tab.Conn
					cfg.Type = "sftp"
					tc.nui.OpenConnection(cfg)
				}
			case "monitor":
				if tc.Tab.Conn != nil {
					cfg := *tc.Tab.Conn
					cfg.Type = "monitor"
					tc.nui.OpenConnection(cfg)
				}
			}
		},
	}, termBody).ID("term-ctx-" + tc.Tab.ID).Grow(1).Fill()

	// Into binds only when AddChildTree mounts the widget. Replay after mount
	// and suppress terminal replies to old control sequences during replay.
	tc.nui.Post(func() {
		if tc.Tab.Closed || tc.MountID != mountID || tc.Term == nil {
			return
		}
		root, ok := tc.nui.UI.Lookup("term-widget-" + tc.Tab.ID)
		if !ok || root != tc.Term.Root() {
			return
		}
		tc.ApplyMetrics()
		fit(root)
		if prefix := tc.ReplayBuf.Bytes(); len(prefix) > 0 {
			_, _ = tc.Term.Write(prefix)
		}
		tc.Mounted = true
		if tc.nui.UI.Visible(root.ID) {
			tc.nui.UI.RestoreFocus(root.ID)
		}
	})
	var children []fluidui.Element
	searchBar := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       tc.searchQuery,
			Placeholder: tc.nui.T("sidebar.searchPlaceholder"),
			OnChange:    tc.runSearch,
		}).ID("term-search-input-"+tc.Tab.ID).Width(fluidui.Px(240)).Height(fluidui.Px(26)),
		fluidui.Text("").BindText(tc.searchResProp).FontSize(11).Color(p.TextMuted).Grow(1),
		tc.nui.Metrics().IconButton("term-search-close-"+tc.Tab.ID, lucide.X, 14, 24, p.TextMuted, func() {
			tc.SearchOpen = false
			tc.nui.RenderActiveTab()
		}),
	).Gap(8).Padding(4, 10, 4, 10).Align(fluidui.AlignCenter).Height(fluidui.Px(32)).Background(fluidui.Solid(p.BgSurface)).NoShrink()
	searchBar = searchBar.ID("term-search-bar-" + tc.Tab.ID)
	searchBar.Widget.Hidden = !tc.SearchOpen
	children = append(children, searchBar)
	children = append(children, termWithMenu)

	return fluidui.FlexColumn(children...).
		ID("term-tab-root-" + tc.Tab.ID).
		Grow(1).Fill().
		Background(fluidui.Solid(termTheme.Background))
}
