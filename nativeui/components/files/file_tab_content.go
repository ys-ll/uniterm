//go:build fluidui && !server && !android

package files

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Tab struct {
	registerSidebar     func(string, *Tab)
	remoteGen, localGen uint64
	nui                 *workspace.Page

	SessionID   string
	CWD         string
	Files       []session.FileItem
	localCwd    string
	LocalFiles  []session.FileItem
	dualPane    bool
	sidebarMode bool
	showHidden  bool
	editingPath bool
	history     []string
	histIdx     int
	sortBy      string // "name" | "size" | "modTime"
	sortDesc    bool
	filter      string
	Loading     bool
	ErrMsg      string
}

func New(nui *workspace.Page) *Tab {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "/"
	}
	return &Tab{
		nui: nui,

		CWD:      "/",
		localCwd: home,
		dualPane: true,
		Loading:  true,
	}
}

func NewSidebar(page *workspace.Page, register func(string, *Tab)) *Tab {
	st := New(page)
	st.dualPane = false
	st.sidebarMode = true
	st.registerSidebar = register
	return st
}

func (st *Tab) RefreshUI() {
	if st.sidebarMode {
		st.nui.RenderSidebar()
		return
	}
	if st.nui.ActiveTabID == st.nui.Tab.ID {
		st.nui.RenderActiveTab()
	}
}

func (st *Tab) Reconnect() {
	st.remoteGen++
	st.Loading = true
	st.SessionID, st.ErrMsg = "", ""
	go st.Connect()
}

func (st *Tab) Connect() {
	if st.nui.Tab.Conn == nil {
		return
	}
	cfg := *st.nui.Tab.Conn
	sessType := cfg.Type
	if st.sidebarMode {
		sessType = "sftp"
		if cfg.FileTransferProto == "scp" {
			sessType = "scp"
		}
		cfg.Type = sessType
	} else if sessType == "" {
		sessType = "sftp"
	}
	info, err := st.nui.App.CreateSession(sessType, cfg)
	if err != nil {
		st.nui.Post(func() {
			if st.nui.Tab.Closed {
				return
			}
			st.Loading = false
			st.ErrMsg = err.Error()
			if !st.sidebarMode {
				st.nui.Tab.Status = session.StatusError
				st.nui.RenderHeader()
			}
			st.RefreshUI()
		})
		return
	}
	st.nui.Post(func() {
		if st.nui.Tab.Closed {
			go func(id string) { _ = st.nui.App.CloseSession(id) }(info.ID)
			return
		}
		st.SessionID = info.ID
		if st.sidebarMode {
			st.registerSidebar(info.ID, st)
			if live, ok := st.nui.App.Sessions().Get(info.ID); ok {
				switch live.Status() {
				case session.StatusConnected:
					st.ListDir("")
				case session.StatusError:
					st.Loading = false
					st.ErrMsg = st.nui.T("sftp.error")
				}
			}
			st.RefreshUI()
			return
		}
		if !st.nui.AttachSession(info) {
			return
		}
		st.nui.RenderHeader()
	})
}

func (st *Tab) ListLocal(dir string) {
	if st.SessionID == "" || st.nui.Tab.Closed {
		return
	}
	st.localGen++
	gen := st.localGen
	go func() {
		res, err := st.nui.App.SftpListLocal(st.SessionID, dir)
		st.nui.Post(func() {
			if st.nui.Tab.Closed || gen != st.localGen {
				return
			}
			if err != nil {
				st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
				return
			}
			if res.Dir != "" {
				st.localCwd = res.Dir
			}
			st.LocalFiles = res.Files
			if st.nui.ActiveTabID == st.nui.Tab.ID {
				st.nui.RenderActiveTab()
			}
		})
	}()
}

func (st *Tab) ListDir(dir string) {
	st.listDirHist(dir, true)
}

func (st *Tab) listDirHist(dir string, recordHistory bool) {
	if st.SessionID == "" || st.nui.Tab.Closed {
		return
	}
	st.remoteGen++
	gen := st.remoteGen
	st.Loading = true
	st.ErrMsg = ""
	go func() {
		res, err := st.nui.App.SftpListRemote(st.SessionID, dir)
		st.nui.Post(func() {
			if st.nui.Tab.Closed || gen != st.remoteGen {
				return
			}
			st.Loading = false
			if err != nil {
				st.ErrMsg = err.Error()
			} else {
				if res.Dir != "" {
					st.CWD = res.Dir
					if recordHistory {
						if len(st.history) == 0 || st.history[st.histIdx] != res.Dir {
							if st.histIdx+1 < len(st.history) {
								st.history = st.history[:st.histIdx+1]
							}
							st.history = append(st.history, res.Dir)
							st.histIdx = len(st.history) - 1
						}
					}
				}
				st.Files = res.Files
			}
			st.RefreshUI()
		})
	}()
}
