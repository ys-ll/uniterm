package main

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/platform"
	"github.com/ys-ll/uniterm/backend/session"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

func (a *App) EncodeVNCClipboardText(text, charset string) (string, error) {
	var codec encoding.Encoding
	switch charset {
	case "gbk", "gb2312":
		codec = simplifiedchinese.GBK
	case "gb18030":
		codec = simplifiedchinese.GB18030
	case "big5":
		codec = traditionalchinese.Big5
	case "shift-jis":
		codec = japanese.ShiftJIS
	case "euc-jp":
		codec = japanese.EUCJP
	case "euc-kr":
		codec = korean.EUCKR
	default:
		return "", fmt.Errorf("unsupported VNC clipboard encoding: %q", charset)
	}
	data, err := codec.NewEncoder().Bytes([]byte(text))
	if err != nil {
		return "", fmt.Errorf("encode VNC clipboard as %s: %w", charset, err)
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// X11DesktopConnect starts an x11-desktop session: looks up the saved
// connection config (which carries its own SSH credentials), opens an
// SSH connection with X11 forwarding, and runs the chosen desktop
// command on the remote host. connectionID and sessionID are distinct
// UUIDs (the connection is the user's saved record; the session is the
// live runtime object created via CreateSession).
func (a *App) X11DesktopConnect(connectionID string, sessionID string) error {
	if a.connectionStore == nil || a.sessionManager == nil {
		return fmt.Errorf("connection store or session manager not initialized")
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return err
	}
	var cfg *session.ConnectionConfig
	for i := range data.Connections {
		if data.Connections[i].ID == connectionID {
			cfg = &data.Connections[i]
			break
		}
	}
	if cfg == nil {
		return fmt.Errorf("connection not found: %s", connectionID)
	}
	if cfg.Type != "x11-desktop" {
		return fmt.Errorf("connection %s is not an x11-desktop", connectionID)
	}

	// Resolve an identity reference into a concrete password/key config
	// before handing the connection to the X11 dialer.
	if cfg.AuthType == "identity" {
		m, err := a.materializeIdentity(*cfg)
		if err != nil {
			return err
		}
		cfg = &m
	}

	sess, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	x11Sess, ok := sess.(*session.X11DesktopSession)
	if !ok {
		return fmt.Errorf("session %s is not x11-desktop", sessionID)
	}
	if err := x11Sess.ConnectX11Desktop(*cfg); err != nil {
		return err
	}
	return nil
}

type ClipboardFileInfo struct {
	ID string `json:"id,omitempty"`
	// Basename shown to the remote (the full path never leaves the machine).
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	LastModified int64  `json:"lastModified"` // unix milliseconds
}

type clipboardTransfer struct {
	dir      string
	files    []ClipboardFileInfo
	paths    []string
	received []int64
}

var clipboardTransfers = struct {
	sync.Mutex
	items map[string]*clipboardTransfer
}{items: make(map[string]*clipboardTransfer)}

// ClipboardBeginFileTransfer stages remote clipboard files in a private temp
// directory. The renderer only receives an opaque token, never a writable path.
func (a *App) ClipboardBeginFileTransfer(files []ClipboardFileInfo) (string, error) {
	if len(files) == 0 || len(files) > 10000 {
		return "", fmt.Errorf("invalid clipboard file count")
	}
	seen := make(map[string]bool, len(files))
	for _, file := range files {
		key := strings.ToLower(file.Name)
		if file.Size < 0 || file.Size > 9007199254740991 || file.Name == "." || file.Name == ".." ||
			!filepath.IsLocal(file.Name) || strings.ContainsAny(file.Name, "/\\:\x00") || seen[key] {
			return "", fmt.Errorf("invalid or duplicate clipboard file name %q", file.Name)
		}
		seen[key] = true
	}
	dir, err := os.MkdirTemp("", "uniterm-clipboard-")
	if err != nil {
		return "", err
	}
	transfer := &clipboardTransfer{dir: dir, files: files, received: make([]int64, len(files))}
	for _, file := range files {
		path := filepath.Join(dir, file.Name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			os.RemoveAll(dir)
			return "", err
		}
		f.Close()
		transfer.paths = append(transfer.paths, path)
	}
	id := uuid.NewString()
	clipboardTransfers.Lock()
	clipboardTransfers.items[id] = transfer
	clipboardTransfers.Unlock()
	return id, nil
}

func (a *App) ClipboardWriteFileChunk(id string, index int, offset int64, encoded string) error {
	if len(encoded) > base64.StdEncoding.EncodedLen(8*1024*1024) {
		return fmt.Errorf("clipboard chunk too large")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return err
	}
	clipboardTransfers.Lock()
	defer clipboardTransfers.Unlock()
	t := clipboardTransfers.items[id]
	if t == nil || index < 0 || index >= len(t.files) {
		return fmt.Errorf("unknown clipboard transfer or file")
	}
	if offset != t.received[index] || int64(len(data)) > t.files[index].Size-offset {
		return fmt.Errorf("invalid clipboard chunk offset or size")
	}
	f, err := os.OpenFile(t.paths[index], os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := f.WriteAt(data, offset)
	t.received[index] += int64(n)
	return err
}

func (a *App) ClipboardFinishFileTransfer(id string) error {
	return finishClipboardTransfer(id, a.setClipboardFiles)
}

func finishClipboardTransfer(id string, publish func([]string) error) error {
	clipboardTransfers.Lock()
	defer clipboardTransfers.Unlock()
	t := clipboardTransfers.items[id]
	if t == nil {
		return fmt.Errorf("unknown clipboard transfer")
	}
	for i, file := range t.files {
		if t.received[i] != file.Size {
			return fmt.Errorf("clipboard file %q is incomplete", file.Name)
		}
		if file.LastModified > 0 {
			mtime := time.UnixMilli(file.LastModified)
			if err := os.Chtimes(t.paths[i], mtime, mtime); err != nil {
				return err
			}
		}
	}
	if err := publish(t.paths); err != nil {
		return err
	}
	// Keep the completed files: Explorer may paste them after disconnection.
	// Their enclosing directory lives in the operating system's temp directory.
	delete(clipboardTransfers.items, id)
	return nil
}

func (a *App) ClipboardAbortFileTransfer(id string) error {
	clipboardTransfers.Lock()
	defer clipboardTransfers.Unlock()
	if t := clipboardTransfers.items[id]; t != nil {
		delete(clipboardTransfers.items, id)
		return os.RemoveAll(t.dir)
	}
	return nil
}

var (
	clipboardFilesMu    sync.Mutex
	clipboardFilesPaths []string // full paths of the last advertised list, indexed by lindex
	clipboardFilesByID  = make(map[string]string)
)

// ClipboardGetFiles returns the regular files currently on the local clipboard
// and remembers their full paths for ClipboardReadFileChunk /
// ClipboardReadFileChunkByID. Directories are skipped in v1.
func (a *App) ClipboardGetFiles() []ClipboardFileInfo {
	clipboardFilesMu.Lock()
	defer clipboardFilesMu.Unlock()

	paths, err := readClipboardFiles()
	if err != nil {
		// Most common case: the clipboard holds no file list (or another
		// process holds it open). Not worth logging at volume.
		return []ClipboardFileInfo{}
	}

	out := make([]ClipboardFileInfo, 0, len(paths))
	var advertisedPaths []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		out = append(out, ClipboardFileInfo{
			ID:           fmt.Sprintf("%x", sha256.Sum256([]byte(p))),
			Name:         filepath.Base(p),
			Size:         st.Size(),
			LastModified: st.ModTime().UnixMilli(),
		})
		advertisedPaths = append(advertisedPaths, p)
		clipboardFilesByID[out[len(out)-1].ID] = p
	}
	clipboardFilesPaths = advertisedPaths
	return out
}

// ClipboardReadFileChunk reads up to `size` bytes of the advertised file at
// `index` starting at `offset` (the remote's FileContentsRequest flow) and
// returns it base64-encoded.
func (a *App) ClipboardReadFileChunk(index int, offset int64, size int) (string, error) {
	clipboardFilesMu.Lock()
	if index < 0 || index >= len(clipboardFilesPaths) {
		count := len(clipboardFilesPaths)
		clipboardFilesMu.Unlock()
		return "", fmt.Errorf("clipboard file index %d out of range (%d advertised)", index, count)
	}
	path := clipboardFilesPaths[index]
	clipboardFilesMu.Unlock()
	return readClipboardFileChunk(path, offset, size)
}

// ClipboardReadFileChunkByID keeps an advertised file bound to its original
// path even when polling discovers a new file list during a transfer.
func (a *App) ClipboardReadFileChunkByID(id string, offset int64, size int) (string, error) {
	clipboardFilesMu.Lock()
	path, ok := clipboardFilesByID[id]
	clipboardFilesMu.Unlock()
	if !ok {
		return "", fmt.Errorf("unknown clipboard file")
	}
	return readClipboardFileChunk(path, offset, size)
}

func readClipboardFileChunk(path string, offset int64, size int) (string, error) {
	if offset < 0 || size < 0 || size > 8*1024*1024 {
		return "", fmt.Errorf("invalid clipboard file range")
	}

	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open clipboard file: %w", err)
	}
	defer f.Close()

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return "", fmt.Errorf("seek clipboard file: %w", err)
		}
	}
	buf := make([]byte, size)
	n, err := io.ReadFull(f, buf)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		buf = buf[:n]
	} else if err != nil {
		return "", fmt.Errorf("read clipboard file: %w", err)
	} else {
		buf = buf[:n]
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// SetRDPKeyboardCapture is enabled only while the connected WASM desktop has
// focus. The capture token also identifies events queued before a focus change.
// SetVNCKeyboardCapture and SetSPICEKeyboardCapture take a fullscreen flag:
// in fullscreen the browser consumes Escape before the page sees it, so the
// native hook must swallow Escape too and forward it to the remote desktop.
func (a *App) SetRDPKeyboardCapture(sessionID, captureID string, enabled bool) (bool, error) {
	return a.setDesktopKeyboardCapture(sessionID, captureID, enabled, "rdp", false)
}

func (a *App) SetVNCKeyboardCapture(sessionID, captureID string, enabled, fullscreen bool) (bool, error) {
	return a.setDesktopKeyboardCapture(sessionID, captureID, enabled, "vnc", fullscreen)
}

func (a *App) SetSPICEKeyboardCapture(sessionID, captureID string, enabled, fullscreen bool) (bool, error) {
	return a.setDesktopKeyboardCapture(sessionID, captureID, enabled, "spice", fullscreen)
}

func (a *App) setDesktopKeyboardCapture(sessionID, captureID string, enabled bool, sessionType string, fullscreen bool) (bool, error) {
	if !enabled {
		a.rdpKeyboardMu.Lock()
		capture := a.rdpKeyboard
		a.rdpKeyboardMu.Unlock()
		if capture != nil {
			capture.Release(captureID)
		}
		return false, nil
	}
	a.appLock.Lock()
	defer a.appLock.Unlock()
	if a.appLock.locked {
		return false, nil
	}
	if captureID == "" || a.sessionManager == nil {
		return false, fmt.Errorf("%s session unavailable", strings.ToUpper(sessionType))
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return false, fmt.Errorf("%s session unavailable", strings.ToUpper(sessionType))
	}
	if s.Type() != sessionType || s.Status() != session.StatusConnected {
		return false, fmt.Errorf("%s session is not connected", strings.ToUpper(sessionType))
	}
	a.rdpKeyboardMu.Lock()
	if a.rdpKeyboard == nil {
		capture, err := platform.NewRDPKeyboardCapture(func(event platform.RDPKeyEvent) {
			if a.app != nil {
				a.app.Event.Emit("remote-desktop:keyboard", event)
			}
		}, application.InvokeSync)
		if err != nil {
			a.rdpKeyboardMu.Unlock()
			return false, err
		}
		a.rdpKeyboard = capture
	}
	capture := a.rdpKeyboard
	a.rdpCaptureID = captureID
	a.rdpKeyboardMu.Unlock()
	hwnd := a.ensureMainWindowHwnd()
	if sessionType == "vnc" || sessionType == "spice" {
		return capture.SetShortcutCapture(captureID, hwnd, fullscreen), nil
	}
	return capture.SetCapture(captureID, hwnd), nil
}

func (a *App) closeRDPKeyboard() {
	a.rdpKeyboardMu.Lock()
	capture := a.rdpKeyboard
	a.rdpKeyboardMu.Unlock()
	if capture != nil {
		capture.Close()
	}
}
