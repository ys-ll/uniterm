//go:build windows

package platform

import (
	"testing"
	"time"
)

func TestRDPKeyboardHookLifecycle(t *testing.T) {
	// Install a real hook with capture disabled. No user input is intercepted.
	capture, err := NewRDPKeyboardCapture(func(RDPKeyEvent) {})
	if err != nil {
		t.Fatal(err)
	}
	if capture.SetCapture("inactive", 0) {
		t.Fatal("zero HWND must never capture")
	}
	capture.Release("stale")
	capture.Close()
	capture.Close()
	if capture.SetCapture("closed", 1) {
		t.Fatal("closed hook must never capture")
	}
}

func TestRDPKeyboardHookLeaseAndStaleRelease(t *testing.T) {
	// A fabricated HWND cannot match the user's foreground window. Exercise
	// renewal and ownership without capturing any real desktop input.
	c := &RDPKeyboardCapture{wake: make(chan struct{}, 1)}
	if !c.SetCapture("first", 1) {
		t.Fatal("capture not activated")
	}
	c.state.key(0x38, true, true, false)
	c.expires = time.Now().Add(-time.Second)
	if !c.SetCapture("first", 1) || !c.expires.After(time.Now()) {
		t.Fatal("lease was not renewed")
	}
	if event, _ := c.state.key(0x0f, true, true, false); event.CaptureID != "first" {
		t.Fatal("renewal lost modifier state")
	}
	if len(c.queue) != 0 {
		t.Fatal("renewal must not release held keys")
	}
	c.SetCapture("second", 1)
	c.Release("first")
	if c.state.captureID != "second" {
		t.Fatal("stale blur disabled newly focused panel")
	}
	if len(c.queue) != 1 || !c.queue[0].Reset || c.queue[0].CaptureID != "first" {
		t.Fatal("panel change must release old remote inputs")
	}
}

func TestRDPKeyboardHookFullscreenEscapeFlagRefresh(t *testing.T) {
	c := &RDPKeyboardCapture{wake: make(chan struct{}, 1)}
	if !c.SetShortcutCapture("vnc", 1, true) {
		t.Fatal("capture not activated")
	}
	if !c.escCapture {
		t.Fatal("fullscreen Escape capture was not enabled")
	}
	if !c.SetShortcutCapture("vnc", 1, false) {
		t.Fatal("flag refresh failed")
	}
	if c.escCapture {
		t.Fatal("flag refresh did not clear fullscreen Escape capture")
	}
	if len(c.queue) != 0 || c.state.captureID != "vnc" {
		t.Fatal("flag refresh must keep the capture without releasing keys")
	}
}

func TestNormalizeScanStripsShiftE0Prefix(t *testing.T) {
	// Keyboards reporting Shift with an E0 prefix must still reach the remote
	// as plain set-1 Shift; 0xE02A/0xE036 are invalid on the wire.
	for _, tc := range []struct{ in, want uint16 }{
		{0xe036, 0x36}, {0xe02a, 0x2a}, // E0-prefixed Shift, both sides
		{0x2a, 0x2a}, {0x36, 0x36}, // ordinary Shift passes through
		{0xe01d, 0xe01d}, {0xe053, 0xe053}, {0x2f, 0x2f}, // real extended keys untouched
		{0x00, 0x00},
	} {
		if got := normalizeScan(tc.in); got != tc.want {
			t.Fatalf("normalizeScan(%#x) = %#x, want %#x", tc.in, got, tc.want)
		}
	}
}

func TestRDPKeyboardHookReinstallsAtHeadOnFocusAndUnhooksOnRelease(t *testing.T) {
	var installs, unhooks int
	var nextHook uintptr = 100
	var fg uintptr = 42
	ops := winKeyboardHookOps{
		setHook: func(cb uintptr) (uintptr, error) {
			installs++
			nextHook++
			return nextHook, nil
		},
		unhook:     func(h uintptr) { unhooks++ },
		foreground: func() uintptr { return fg },
		setTimer:   func(uint32) uintptr { return 1 },
		killTimer:  func(uintptr) {},
	}
	var events []RDPKeyEvent
	capture, err := newRDPKeyboardCaptureWithOps(func(ev RDPKeyEvent) {
		events = append(events, ev)
	}, ops)
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()

	// Hook must not sit installed while no remote desktop is focused.
	if installs != 0 {
		t.Fatalf("expected 0 hook installs before capture, got %d", installs)
	}

	// First activation installs hook.
	if !capture.SetCapture("cap-1", fg) {
		t.Fatal("first SetCapture failed")
	}
	if installs != 1 || unhooks != 0 {
		t.Fatalf("after first capture: installs=%d unhooks=%d, want 1/0", installs, unhooks)
	}

	// Heartbeat renewal with same captureID keeps hook without churning.
	if !capture.SetCapture("cap-1", fg) {
		t.Fatal("renewal SetCapture failed")
	}
	if installs != 1 || unhooks != 0 {
		t.Fatalf("renewal should not reinstall hook: installs=%d unhooks=%d", installs, unhooks)
	}

	// Alt+A (local/remote overlapping shortcut) must be swallowed while focused.
	if !capture.handleKey(0xA4, 0x38, 0x20) {
		t.Fatal("Alt down was not swallowed")
	}
	if !capture.handleKey(0x41, 0x1E, 0x20) {
		t.Fatal("A down (with Alt held) was not swallowed")
	}
	if !capture.handleKey(0x41, 0x1E, 0x80|0x20) {
		t.Fatal("A up was not swallowed")
	}
	if !capture.handleKey(0xA4, 0x38, 0x80) {
		t.Fatal("Alt up was not swallowed")
	}

	// Release with no held keys unhooks immediately.
	capture.Release("cap-1")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		capture.mu.Lock()
		active := capture.hookActive
		capture.mu.Unlock()
		if !active {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if unhooks != 1 {
		t.Fatalf("expected unhook on Release, got unhooks=%d", unhooks)
	}

	// Focusing again with a new captureID reinstalls at the head of Windows' LIFO hook chain.
	if !capture.SetCapture("cap-2", fg) {
		t.Fatal("second SetCapture failed")
	}
	if installs != 2 {
		t.Fatalf("expected fresh hook install on focus regain, got installs=%d", installs)
	}
}

func TestRDPKeyboardHookDefersUnhookUntilHeldKeyReleased(t *testing.T) {
	var installs, unhooks int
	var fg uintptr = 99
	ops := winKeyboardHookOps{
		setHook: func(cb uintptr) (uintptr, error) {
			installs++
			return uintptr(installs), nil
		},
		unhook:     func(h uintptr) { unhooks++ },
		foreground: func() uintptr { return fg },
		setTimer:   func(uint32) uintptr { return 1 },
		killTimer:  func(uintptr) {},
	}
	capture, err := newRDPKeyboardCaptureWithOps(func(RDPKeyEvent) {}, ops)
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()

	if !capture.SetCapture("cap-1", fg) {
		t.Fatal("SetCapture failed")
	}
	// Hold Left Win while focused, then lose focus before releasing it.
	if !capture.handleKey(0x5B, 0x5B, 0x01) {
		t.Fatal("Left Win down not swallowed")
	}
	capture.Release("cap-1")
	// Hook must stay alive while Win is still physically held.
	capture.mu.Lock()
	stillActive := capture.hookActive
	capture.mu.Unlock()
	if !stillActive || unhooks != 0 {
		t.Fatalf("hook unhooked prematurely while key held: active=%v unhooks=%d", stillActive, unhooks)
	}
	// Win release is swallowed (does not open local Start menu), then hook unhooks.
	if !capture.handleKey(0x5B, 0x5B, 0x80|0x01) {
		t.Fatal("Left Win release after blur was not swallowed")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		capture.mu.Lock()
		active := capture.hookActive
		capture.mu.Unlock()
		if !active {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if unhooks != 1 {
		t.Fatalf("expected deferred unhook after held key release, got unhooks=%d", unhooks)
	}
}

func TestRDPKeyboardHookSwallowsAltAInOwnedForegroundWindow(t *testing.T) {
	const (
		mainHwnd  = uintptr(0x1001)
		ownedHwnd = uintptr(0x2002)
	)
	var emitted []RDPKeyEvent
	c := &RDPKeyboardCapture{
		wake: make(chan struct{}, 1),
		ops: winKeyboardHookOps{
			foreground: func() uintptr { return ownedHwnd },
			rootOwner:  func(hwnd uintptr) uintptr {
				if hwnd == ownedHwnd {
					return mainHwnd
				}
				return hwnd
			},
		},
		emit: func(ev RDPKeyEvent) { emitted = append(emitted, ev) },
	}
	if !c.SetCapture("cap-alt-a", mainHwnd) {
		t.Fatal("capture not activated")
	}
	// Left Alt down (scan 0x38, LLKHF_ALTDOWN=0x20) + 'A' down (scan 0x1e, VK_A=0x41)
	if !c.handleKey(0xA4, 0x38, 0x20) {
		t.Fatal("Left Alt down must be swallowed when owned window is foreground")
	}
	if !c.handleKey(0x41, 0x1E, 0x20) {
		t.Fatal("Alt+A must be swallowed so local screenshot hotkey does not fire")
	}
}
