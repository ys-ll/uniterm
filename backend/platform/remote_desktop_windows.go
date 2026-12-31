//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var rdpKeyboardUser32 = windows.NewLazySystemDLL("user32.dll")
var rdpSetKeyboardHook = rdpKeyboardUser32.NewProc("SetWindowsHookExW")
var rdpUnhookKeyboard = rdpKeyboardUser32.NewProc("UnhookWindowsHookEx")
var rdpNextKeyboardHook = rdpKeyboardUser32.NewProc("CallNextHookEx")
var rdpGetMessage = rdpKeyboardUser32.NewProc("GetMessageW")
var rdpPeekMessage = rdpKeyboardUser32.NewProc("PeekMessageW")
var rdpPostThreadMessage = rdpKeyboardUser32.NewProc("PostThreadMessageW")
var rdpGetForegroundWindow = rdpKeyboardUser32.NewProc("GetForegroundWindow")
var rdpGetAncestor = rdpKeyboardUser32.NewProc("GetAncestor")
var rdpGetAsyncKeyState = rdpKeyboardUser32.NewProc("GetAsyncKeyState")
var rdpSetTimer = rdpKeyboardUser32.NewProc("SetTimer")
var rdpKillTimer = rdpKeyboardUser32.NewProc("KillTimer")

const (
	rdpHookMsgSync  = 0x8000 + 1 // WM_APP + 1: install/reinstall/unhook WH_KEYBOARD_LL
	rdpHookMsgTimer = 0x0113     // WM_TIMER
	rdpHookMsgQuit  = 0x0012     // WM_QUIT
	rdpHookLeaseMs  = 250
)

// keyDown reports whether the given virtual key is currently held according
// to the OS, including modifiers pressed before the desktop gained focus.
func keyDown(vk uint32) bool {
	r, _, _ := rdpGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

type rdpKeyboardData struct {
	VKCode, ScanCode, Flags, Time uint32
	ExtraInfo                     uintptr
}

type rdpKeyboardMessage struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type winKeyboardHookOps struct {
	setHook    func(callback uintptr) (uintptr, error)
	unhook     func(hook uintptr)
	foreground func() uintptr
	rootOwner  func(hwnd uintptr) uintptr
	setTimer   func(elapseMs uint32) uintptr
	killTimer  func(timerID uintptr)
}

func defaultWinKeyboardHookOps() winKeyboardHookOps {
	return winKeyboardHookOps{
		setHook: func(callback uintptr) (uintptr, error) {
			hook, _, err := rdpSetKeyboardHook.Call(13, callback, 0, 0) // WH_KEYBOARD_LL
			if hook == 0 {
				return 0, fmt.Errorf("install RDP keyboard hook: %w", err)
			}
			return hook, nil
		},
		unhook: func(hook uintptr) {
			rdpUnhookKeyboard.Call(hook)
		},
		foreground: func() uintptr {
			fg, _, _ := rdpGetForegroundWindow.Call()
			return fg
		},
		rootOwner: func(hwnd uintptr) uintptr {
			if hwnd == 0 {
				return 0
			}
			const gaRootOwner = 3
			owner, _, _ := rdpGetAncestor.Call(hwnd, gaRootOwner)
			return owner
		},
		setTimer: func(elapseMs uint32) uintptr {
			id, _, _ := rdpSetTimer.Call(0, 0, uintptr(elapseMs), 0)
			return id
		},
		killTimer: func(timerID uintptr) {
			rdpKillTimer.Call(0, timerID)
		},
	}
}

// The hook runs on a dedicated Windows message thread. Its callback only
// updates state and enqueues events; Wails dispatch never blocks the hook.
//
// WH_KEYBOARD_LL hooks execute in LIFO order on Windows (last installed runs
// first) and may be silently evicted by the OS after LowLevelHooksTimeout.
// Installing the hook freshly when a remote desktop gains focus and unhooking
// when focus leaves (like mstsc.exe) keeps uniTerm at the head of the hook
// chain ahead of local global-hotkey tools (e.g. screenshot apps using Alt+A)
// and avoids leaving an idle global hook installed.
type RDPKeyboardCapture struct {
	opsMu         sync.Mutex
	mu            sync.Mutex
	state         rdpKeyboardState
	hwnd          uintptr
	threadID      uint32
	callback      uintptr
	closed        bool
	shortcutsOnly bool
	// escCapture additionally swallows Escape while active: in fullscreen the
	// browser consumes Escape to leave fullscreen before the page sees it, so
	// VNC/SPICE need it captured like a shortcut and forwarded to the remote.
	escCapture    bool
	expires       time.Time
	hookActive    bool
	reinstallHook bool
	syncReply     chan bool
	ops           winKeyboardHookOps
	queue         []RDPKeyEvent
	wake          chan struct{}
	done          chan struct{}
	emit          func(RDPKeyEvent)
}

func NewRDPKeyboardCapture(emit func(RDPKeyEvent), _ ...func(func())) (*RDPKeyboardCapture, error) {
	return newRDPKeyboardCaptureWithOps(emit, defaultWinKeyboardHookOps())
}

func newRDPKeyboardCaptureWithOps(emit func(RDPKeyEvent), ops winKeyboardHookOps) (*RDPKeyboardCapture, error) {
	c := &RDPKeyboardCapture{
		ops:  ops,
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
		emit: emit,
	}
	ready := make(chan error, 1)
	go c.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	go c.dispatch()
	return c, nil
}

func (c *RDPKeyboardCapture) enqueue(event RDPKeyEvent) {
	c.queue = append(c.queue, event)
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *RDPKeyboardCapture) reset() {
	if c.state.captureID != "" {
		c.enqueue(RDPKeyEvent{CaptureID: c.state.captureID, Reset: true})
	}
	c.state.activate("")
}

func (c *RDPKeyboardCapture) SetCapture(id string, hwnd uintptr) bool {
	return c.setCapture(id, hwnd, false, false)
}

func (c *RDPKeyboardCapture) SetShortcutCapture(id string, hwnd uintptr, fullscreenEsc bool) bool {
	return c.setCapture(id, hwnd, true, fullscreenEsc)
}

func (c *RDPKeyboardCapture) setCapture(id string, hwnd uintptr, shortcutsOnly, escCapture bool) bool {
	c.opsMu.Lock()
	defer c.opsMu.Unlock()

	c.mu.Lock()
	if c.closed || hwnd == 0 || id == "" {
		c.mu.Unlock()
		return false
	}
	// A crashed/reloaded WebView must not keep swallowing local input.
	c.expires = time.Now().Add(3 * time.Second)
	sameCapture := c.state.captureID == id && c.hwnd == hwnd
	if sameCapture {
		// Flag-only refreshes (e.g. fullscreen toggling) and 1s lease renewals
		// must not reset the capture or churn an already-installed hook.
		c.shortcutsOnly, c.escCapture = shortcutsOnly, escCapture
		if c.threadID == 0 || c.hookActive {
			c.mu.Unlock()
			return true
		}
	} else {
		c.reset()
		c.hwnd = hwnd
		c.shortcutsOnly = shortcutsOnly
		c.escCapture = escCapture
		c.state.activate(id)
	}
	if c.threadID == 0 {
		c.mu.Unlock()
		return true
	}
	reply := make(chan bool, 1)
	c.reinstallHook = true
	c.syncReply = reply
	threadID := c.threadID
	c.mu.Unlock()

	rdpPostThreadMessage.Call(uintptr(threadID), rdpHookMsgSync, 0, 0)
	select {
	case ok := <-reply:
		return ok
	case <-c.done:
		return false
	}
}

func (c *RDPKeyboardCapture) Release(id string) {
	c.opsMu.Lock()
	defer c.opsMu.Unlock()

	c.mu.Lock()
	if c.state.captureID != id || id == "" {
		c.mu.Unlock()
		return
	}
	c.reset()
	// If swallowed keys (e.g. Win/Alt) are still physically held when focus
	// leaves, keep the hook alive briefly so their key-up is swallowed instead
	// of triggering the local Start menu; otherwise unhook immediately.
	if len(c.state.pressed) > 0 {
		grace := time.Now().Add(time.Second)
		if c.expires.After(grace) {
			c.expires = grace
		}
		c.mu.Unlock()
		return
	}
	threadID := c.threadID
	c.mu.Unlock()
	if threadID != 0 {
		rdpPostThreadMessage.Call(uintptr(threadID), rdpHookMsgSync, 0, 0)
	}
}

func (c *RDPKeyboardCapture) Close() {
	c.opsMu.Lock()
	defer c.opsMu.Unlock()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.reset()
	c.state.pressed = nil
	threadID := c.threadID
	c.mu.Unlock()
	if threadID != 0 {
		rdpPostThreadMessage.Call(uintptr(threadID), rdpHookMsgQuit, 0, 0)
		<-c.done
	}
}

func (c *RDPKeyboardCapture) dispatch() {
	for {
		select {
		case <-c.done:
			return
		case <-c.wake:
		}
		c.mu.Lock()
		batch := c.queue
		c.queue = nil
		c.mu.Unlock()
		for _, event := range batch {
			c.emit(event)
		}
	}
}

// normalizeScan maps non-standard scancodes to their XT set-1 equivalents.
// Some USB keyboards report Shift with an E0 prefix; set-1 defines no
// extended Shift and remote servers reject 0xE02A/0xE036, which killed
// Shift (and every Shift chord) for users of such keyboards.
func normalizeScan(scan uint16) uint16 {
	if scan == 0xe02a || scan == 0xe036 {
		return scan & 0xff
	}
	return scan
}

// hookStructPtr reinterprets a hook-provided uintptr as a pointer. lParam in a
// low-level keyboard hook already IS a KBDLLHOOKSTRUCT pointer handed over by
// Windows, so the conversion is sound at runtime; going through the variable's
// address instead of a direct uintptr→unsafe.Pointer conversion keeps
// `go vet`'s unsafeptr check from flagging provenance it cannot see.
func hookStructPtr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// isLockOrPauseVK reports VK_PAUSE, VK_CAPITAL, VK_NUMLOCK and VK_SCROLL.
func isLockOrPauseVK(vk uint32) bool {
	return vk == 0x13 || vk == 0x14 || vk == 0x90 || vk == 0x91
}

// handleKey processes one low-level keyboard event and reports whether the
// hook should swallow it. Extracted for direct unit testing.
func (c *RDPKeyboardCapture) handleKey(vk, scanCode, flags uint32) bool {
	scan := uint16(scanCode & 0xff)
	if scan != 0 && flags&1 != 0 {
		scan |= 0xe000
	}
	scan = normalizeScan(scan)
	down := flags&0x80 == 0
	var foreground uintptr
	if c.ops.foreground != nil {
		foreground = c.ops.foreground()
	} else {
		foreground, _, _ = rdpGetForegroundWindow.Call()
	}
	isForeground := foreground != 0 && foreground == c.hwnd
	if !isForeground && foreground != 0 && c.hwnd != 0 {
		var owner uintptr
		if c.ops.rootOwner != nil {
			owner = c.ops.rootOwner(foreground)
		} else {
			const gaRootOwner = 3
			owner, _, _ = rdpGetAncestor.Call(foreground, gaRootOwner)
		}
		isForeground = owner == c.hwnd
	}

	c.mu.Lock()
	active := !c.closed && isForeground && time.Now().Before(c.expires)
	if !active {
		c.reset()
	}
	// F12 stays local. Lock keys and Pause pass through too: the
	// lock state reaches the server as a synchronize event built from
	// the local LEDs (see RDPTabContent syncLockKeys). Forwarded as
	// scancodes they broke the numpad — the hook reports NumLock as
	// E0-extended (0xE045, ignored by servers) and Pause as plain
	// 0x45, which toggled the remote NumLock instead.
	local := vk == 0x7b || isLockOrPauseVK(vk)
	if c.shortcutsOnly && !(c.escCapture && scan == keyScanEscape) && !c.state.shortcutKey(scan, flags&0x20 != 0) {
		local = true
	}
	event, swallow := c.state.key(scan, down, active, local)
	if event.CaptureID != "" {
		// Merge OS modifier state so keys held before focus are not lost.
		// VK_CONTROL 0x11, VK_SHIFT 0x10, VK_LWIN 0x5B, VK_RWIN 0x5C.
		event = mergeRDPKeyModifiers(event,
			keyDown(0x11), keyDown(0x10), keyDown(0x5B) || keyDown(0x5C))
		event.VirtualKey = vk
		c.enqueue(event)
	}
	needUnhook := c.state.captureID == "" && len(c.state.pressed) == 0 && c.hookActive && c.threadID != 0
	threadID := c.threadID
	c.mu.Unlock()

	if needUnhook {
		rdpPostThreadMessage.Call(uintptr(threadID), rdpHookMsgSync, 0, 0)
	}
	return swallow
}

func (c *RDPKeyboardCapture) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.done)
	c.threadID = windows.GetCurrentThreadId()
	var message rdpKeyboardMessage
	// Create the thread message queue before Close/SetCapture can post messages.
	rdpPeekMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, 0)
	c.callback = windows.NewCallback(func(code int32, wParam, lParam uintptr) uintptr {
		if code >= 0 && (wParam == 0x100 || wParam == 0x101 || wParam == 0x104 || wParam == 0x105) {
			data := (*rdpKeyboardData)(hookStructPtr(lParam))
			if c.handleKey(data.VKCode, data.ScanCode, data.Flags) {
				return 1
			}
		}
		result, _, _ := rdpNextKeyboardHook.Call(0, uintptr(code), wParam, lParam)
		return result
	})

	var hook uintptr
	var timerID uintptr
	unhookNow := func() {
		if hook != 0 {
			c.ops.unhook(hook)
			hook = 0
		}
		if timerID != 0 {
			c.ops.killTimer(timerID)
			timerID = 0
		}
		c.mu.Lock()
		c.hookActive = false
		c.mu.Unlock()
	}
	defer unhookNow()

	syncHook := func() {
		c.mu.Lock()
		now := time.Now()
		expired := !now.Before(c.expires)
		if expired {
			c.reset()
			c.state.pressed = nil
		}
		shouldHook := !c.closed && !expired && (c.state.captureID != "" || len(c.state.pressed) > 0)
		reinstall := c.reinstallHook
		c.reinstallHook = false
		reply := c.syncReply
		c.syncReply = nil
		c.mu.Unlock()

		if shouldHook {
			if hook != 0 && reinstall {
				c.ops.unhook(hook)
				hook = 0
			}
			if hook == 0 {
				h, err := c.ops.setHook(c.callback)
				if err == nil {
					hook = h
				}
			}
			if hook != 0 && timerID == 0 {
				timerID = c.ops.setTimer(rdpHookLeaseMs)
			}
			c.mu.Lock()
			c.hookActive = hook != 0
			if !c.hookActive {
				c.reset()
			}
			c.mu.Unlock()
		} else {
			unhookNow()
		}

		if reply != nil {
			reply <- (hook != 0)
		}
	}

	ready <- nil
	for {
		result, _, _ := rdpGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		switch message.Message {
		case rdpHookMsgSync:
			syncHook()
		case rdpHookMsgTimer:
			c.mu.Lock()
			expired := c.closed || !time.Now().Before(c.expires) || (c.state.captureID == "" && len(c.state.pressed) == 0)
			if expired {
				c.reset()
				c.state.pressed = nil
			}
			c.mu.Unlock()
			if expired {
				unhookNow()
			}
		}
	}
}
