package mcp

import (
	"strings"
	"testing"
	"time"
)

type devicePty struct {
	fakePty
	vendor, shell string
}

func (p *devicePty) RemoteDistro() string    { return p.vendor }
func (p *devicePty) ForegroundShell() string { return p.shell }

func TestNetworkCLIPrompts(t *testing.T) {
	for _, tc := range []struct {
		vendor, line string
		want         bool
	}{
		{"huawei", "[Export_FW_USG6000F-S180-policy-pbr]", true},
		{"huawei", "[~SW-GigabitEthernet0/0/1]", true},
		{"h3c", "<SW>", true},
		{"cisco", "Router(config-if)#", true},
		{"fortinet", "FortiGate (root) # ", true},
		{"juniper", "admin@router>", true},
		{"mikrotik", "[admin@Router] /ip address> ", true},
		{"huawei", " [Y/N]", false},
		{"huawei", "[confirm]", false},
		{"huawei", "[OK]", false},
		{"huawei", "<FW>display version", false},
		{"cisco", "output ending in #", false},
		{"cisco", "--More--", false},
	} {
		n := newNetworkCLI(&devicePty{vendor: tc.vendor})
		n.init(nil)
		now := time.Now()
		n.screen.Feed([]byte(tc.line))
		n.updated(now)
		if n.complete(now.Add(299*time.Millisecond)) || n.complete(now.Add(300*time.Millisecond)) != tc.want {
			t.Errorf("%s prompt %q, want %v after settling", tc.vendor, tc.line, tc.want)
		}
	}
}

func TestNetworkCLIJob(t *testing.T) {
	r := NewRegistry()
	p := &devicePty{fakePty: fakePty{alive: true}, vendor: "huawei"}
	j, err := r.StartWithScreen(p, "s", "return", "\r", 5*time.Second, 0, 100, 24,
		ScreenSeed{Line: "[FW-policy-pbr]", X: 15})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Interrupt(j.ID)
	if len(p.wrote) != 1 || p.wrote[0] != "return\r" {
		t.Fatalf("unexpected writes: %q", p.wrote)
	}
	p.emit("\x1b[0m")
	assertRunning := func() {
		t.Helper()
		select {
		case <-j.done:
			t.Fatal("premature completion")
		case <-time.After(500 * time.Millisecond):
		}
	}
	assertRunning()
	p.emit("return\r\n---- More ----")
	assertRunning()
	p.emit("\r\x1b[KContinue? [Y/N]")
	assertRunning()
	p.emit("\r\nError: failed\r\n\x1b[32m<FW")
	p.emit(">\x1b[0m")
	waitDone(t, j, 2*time.Second)
	out, _, code, state, err := j.Snapshot()
	if err != nil || state != StateExited || code != -1 || !strings.Contains(string(out), "Error: failed") {
		t.Fatalf("out=%q state=%s code=%d err=%v", out, state, code, err)
	}
	next, err := r.Start(p, "s", "display version", "\n", time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Interrupt(next.ID)
	p.emit("version\r\n<FW>")
	waitDone(t, next, 2*time.Second)
}

func TestNetworkCLIKeepShellWrapper(t *testing.T) {
	for _, tc := range []struct{ vendor, shell, want string }{
		{"huawei", "bash", "eval "},
		{"linux", "", "echo __UT_"},
		{"", "", "echo __UT_"},
	} {
		p := &devicePty{fakePty: fakePty{alive: true}, vendor: tc.vendor, shell: tc.shell}
		r := NewRegistry()
		j, err := r.Start(p, "s", "cmd", "\n", time.Second, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(p.wrote[0], tc.want) {
			t.Errorf("%+v: %q", tc, p.wrote)
		}
		r.Interrupt(j.ID)
	}
}
