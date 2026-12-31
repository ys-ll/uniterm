//go:build fluidui && !server && !android

package terminal

import (
	"fmt"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

// Tab manages a single native GPU-rendered FluidUI terminal session.
// Events connects a terminal to the owning window and its session registry.
type Events struct {
	OnConnect      func(string, *Tab)
	OnDisconnect   func(string)
	RefreshMonitor func()
	Broadcast      func(*Tab, string)
	Focus          func(*Tab)
	OpenStartTab   func()
}

type Tab struct {
	events               Events
	nui                  *workspace.Context
	Tab                  *workspace.Tab
	Term                 *fluidui.Terminal
	writeDone            chan struct{}
	Mounted              bool
	MountID              uint64
	SessionID            string
	Zoom                 float64
	CellFont, CellHeight float64
	Cast                 string
	Cols                 int
	Rows                 int

	mu             sync.Mutex
	outputRevision uint64
	Gutter         *Rows
	ReplayBuf      Replay
	plainHistory   []string // rolling plain-text lines for instant in-terminal search
	cwd            string
	status         session.SessionStatus
	errMsg         string
	SearchOpen     bool
	searchQuery    string
	LoggingEnabled bool
	logPath        string

	cwdProp       *fluidui.Property[string]
	statusProp    *fluidui.Property[string]
	searchResProp *fluidui.Property[string]
}

func New(nui *workspace.Context, tab *workspace.Tab, events Events) *Tab {
	return &Tab{events: events,
		nui:           nui,
		Tab:           tab,
		Cols:          120,
		Rows:          36,
		status:        session.StatusConnecting,
		cwdProp:       fluidui.NewProperty(""),
		statusProp:    fluidui.NewProperty(nui.T("companion.connecting")),
		searchResProp: fluidui.NewProperty(""),
	}
}

func (tc *Tab) Connect() { tc.ConnectFrom("") }
func (tc *Tab) ConnectFrom(source string) {
	if tc.Tab.Conn == nil {
		return
	}
	cfg := *tc.Tab.Conn
	cfg.InitialCols = tc.Cols
	cfg.InitialRows = tc.Rows

	sessType := cfg.Type
	if sessType == "" {
		sessType = "local"
	}

	tc.Tab.Generation++
	gen := tc.Tab.Generation
	go func() {
		var info *session.SessionInfo
		var err error
		if source != "" {
			info, err = tc.nui.App.DuplicateSSHChannel(source, cfg)
		} else {
			info, err = tc.nui.App.CreateDeferredSession(sessType, cfg, true)
		}
		tc.nui.Post(func() {
			if tc.Tab.Closed || gen != tc.Tab.Generation {
				if err == nil {
					go tc.nui.App.CloseSession(info.ID)
				}
				return
			}
			if err != nil {
				tc.UpdateStatus(session.StatusError, err.Error())
				tc.WriteOutput([]byte(err.Error() + "\r\n"))
				return
			}
			tc.SessionID, tc.Tab.SessionID = info.ID, info.ID
			tc.events.OnConnect(info.ID, tc)
			tc.nui.App.RegisterSessionForPanel(info.ID, tc.Tab.ID)
			tc.nui.RenderHeader()
			cfg.InitialCols, cfg.InitialRows = tc.Cols, tc.Rows
			if err := tc.nui.App.SessionStart(info.ID, cfg); err != nil {
				tc.UpdateStatus(session.StatusError, err.Error())
				tc.WriteOutput([]byte(err.Error() + "\r\n"))
			}
		})
	}()
}

func (tc *Tab) Reconnect() {
	tc.StopCast()
	tc.Tab.Broadcast = false
	if tc.SessionID != "" {
		old := tc.SessionID
		tc.events.OnDisconnect(old)
		go func() { _ = tc.nui.App.CloseSession(old) }()
		tc.SessionID = ""
		tc.Tab.SessionID = ""
		tc.events.RefreshMonitor()
	}
	tc.UpdateStatus(session.StatusConnecting, "")
	if tc.Term != nil {
		_ = tc.Term.Clear()
	}
	tc.outputRevision++
	tc.ReplayBuf = Replay{}
	tc.resetGutter()
	tc.plainHistory = nil
	tc.Connect()
}

func (tc *Tab) WriteOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	if tc.Cast != "" {
		if err := tc.nui.App.RecorderWriteData(tc.Cast, string(data)); err != nil {
			tc.StopCast()
			tc.nui.Toast(tc.nui.T("record.menu"), err.Error(), fluidui.Destructive)
		}
	}
	// Record plain lines for terminal search (keep last 2000 lines)
	tc.mu.Lock()
	tc.outputRevision++
	tc.ReplayBuf.Push(data)
	if tc.Gutter == nil {
		history := tc.nui.Settings.Terminal.MaxHistoryLines
		if history <= 0 {
			history = 5000
		}
		tc.Gutter = NewRows(tc.Cols, tc.Rows, history)
	}
	tc.Gutter.WriteChunk(data)
	for _, line := range strings.Split(string(data), "\n") {
		clean := strings.TrimRight(line, "\r")
		if clean != "" {
			tc.plainHistory = append(tc.plainHistory, clean)
		}
	}
	if len(tc.plainHistory) > 2000 {
		tc.plainHistory = tc.plainHistory[len(tc.plainHistory)-2000:]
	}
	if tc.Term == nil || !tc.Mounted {
		tc.mu.Unlock()
		return
	}
	tc.mu.Unlock()
	_, _ = tc.Term.Write(data)
}

func (tc *Tab) HistoryText() string {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return strings.Join(tc.plainHistory, " ")
}

func (tc *Tab) runSearch(q string) {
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
func (tc *Tab) SyncLogMenu() {
	if w, ok := tc.nui.UI.Lookup("term-ctx-" + tc.Tab.ID); ok {
		for i, opt := range w.Options {
			if opt.Value == "log" {
				w.Options[i].Checked = tc.LoggingEnabled
				return
			}
		}
	}
}

func (tc *Tab) ToggleLogging() {
	if tc.LoggingEnabled {
		go func() {
			_ = tc.nui.App.DisableSessionOutputLog(tc.Tab.ID)
			tc.nui.Post(func() { tc.LoggingEnabled = false; tc.logPath = ""; tc.SyncLogMenu(); tc.nui.RenderHeader() })
			tc.nui.Toast("Session Log", "Stopped", fluidui.Default)
		}()
		return
	}
	go func() {
		p, err := tc.nui.App.EnableSessionOutputLog(tc.Tab.ID, "")
		if err != nil {
			tc.nui.Toast(tc.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		tc.nui.Post(func() {
			if tc.Tab.Closed {
				go tc.nui.App.DisableSessionOutputLog(tc.Tab.ID)
				return
			}
			tc.LoggingEnabled = true
			tc.logPath = p
			tc.SyncLogMenu()
			tc.nui.RenderHeader()
		})
		tc.nui.Toast("Session Log", p, fluidui.Default)
	}()
}
