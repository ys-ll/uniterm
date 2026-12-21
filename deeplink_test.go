package main

import (
	"reflect"
	"testing"
)

func TestParseLaunchArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want LaunchOptions
	}{
		{
			name: "empty",
			args: nil,
			want: LaunchOptions{},
		},
		{
			name: "tray and mcp flags",
			args: []string{"--tray", "--start-mcp"},
			want: LaunchOptions{StartInTray: true, StartMCP: true},
		},
		{
			name: "minimized and mcp aliases case-insensitive",
			args: []string{"--MINIMIZED", "--MCP"},
			want: LaunchOptions{StartInTray: true, StartMCP: true},
		},
		{
			name: "deep link url with unrelated args",
			args: []string{"--unknown", "uniterm://mcp/start?tray=1", "uniterm://open?id=second"},
			want: LaunchOptions{DeepLinkURL: "uniterm://mcp/start?tray=1"},
		},
		{
			name: "uppercase scheme preserved",
			args: []string{"UNITERM://open?id=abc"},
			want: LaunchOptions{DeepLinkURL: "UNITERM://open?id=abc"},
		},
		{
			name: "console links collected in order",
			args: []string{"telnet://10.0.0.1:32768", "--tray", "TELNET://10.0.0.2:32769"},
			want: LaunchOptions{StartInTray: true, TelnetURLs: []string{"telnet://10.0.0.1:32768", "TELNET://10.0.0.2:32769"}},
		},
		{
			name: "console link does not consume the uniterm action",
			args: []string{"gns3+telnet://127.0.0.1:5000?name=R1", "uniterm://open?id=c9"},
			want: LaunchOptions{DeepLinkURL: "uniterm://open?id=c9", TelnetURLs: []string{"gns3+telnet://127.0.0.1:5000?name=R1"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseLaunchArgs(tc.args)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseLaunchArgs(%q) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

func TestParseDeepLink(t *testing.T) {
	valid := []struct {
		raw  string
		want DeepLinkAction
	}{
		{"uniterm://", DeepLinkAction{Action: "start"}},
		{"uniterm://start", DeepLinkAction{Action: "start"}},
		{"uniterm://start?tray=1", DeepLinkAction{Action: "start", Tray: true}},
		{"uniterm://show?minimized=true", DeepLinkAction{Action: "start", Tray: true}},
		{"uniterm://mcp", DeepLinkAction{Action: "mcp-start"}},
		{"uniterm://mcp/start", DeepLinkAction{Action: "mcp-start"}},
		{"uniterm://mcp/start?tray=1", DeepLinkAction{Action: "mcp-start", Tray: true}},
		{"uniterm://mcp/settings", DeepLinkAction{Action: "settings", Section: "mcp"}},
		{"uniterm://open?id=conn-123", DeepLinkAction{Action: "open", ConnectionID: "conn-123"}},
		{"uniterm://open/conn-456", DeepLinkAction{Action: "open", ConnectionID: "conn-456"}},
		{"uniterm://connect?id=conn-789", DeepLinkAction{Action: "open", ConnectionID: "conn-789"}},
		{"uniterm://connect/conn-000", DeepLinkAction{Action: "open", ConnectionID: "conn-000"}},
		{"uniterm://settings", DeepLinkAction{Action: "settings"}},
		{"uniterm://settings/mcp", DeepLinkAction{Action: "settings", Section: "mcp"}},
		{"uniterm://settings?section=about", DeepLinkAction{Action: "settings", Section: "about"}},
		{"UNITERM://MCP/START?minimized=yes", DeepLinkAction{Action: "mcp-start", Tray: true}},
	}
	for _, tc := range valid {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := parseDeepLink(tc.raw)
			if err != nil {
				t.Fatalf("parseDeepLink(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("parseDeepLink(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}

	invalid := []string{
		"",
		"https://example.com",
		"ssh://root@127.0.0.1",
		"uniterm://open",
		"uniterm://connect",
		"uniterm://exec?cmd=whoami",
		"uniterm://mcp/exec",
		"uniterm://unknown/path",
	}
	for _, raw := range invalid {
		t.Run("invalid_"+raw, func(t *testing.T) {
			if got, err := parseDeepLink(raw); err == nil {
				t.Fatalf("parseDeepLink(%q) = %+v, want error", raw, got)
			}
		})
	}
}

func TestParseTelnetConsole(t *testing.T) {
	valid := []struct {
		raw  string
		want TelnetConsole
	}{
		{"telnet://192.168.1.103:32769", TelnetConsole{Host: "192.168.1.103", Port: 32769}},
		{"telnet://192.168.1.103", TelnetConsole{Host: "192.168.1.103", Port: 23}},
		{"TELNET://Switch-01.lab:2001", TelnetConsole{Host: "Switch-01.lab", Port: 2001}},
		{"gns3+telnet://127.0.0.1:5000?name=R1", TelnetConsole{Host: "127.0.0.1", Port: 5000, Name: "R1"}},
		{"gns3+telnet://127.0.0.1:5000?title=Core%20SW", TelnetConsole{Host: "127.0.0.1", Port: 5000, Name: "Core SW"}},
		{"telnet://[::1]:2000", TelnetConsole{Host: "::1", Port: 2000}},
		// Path, userinfo and unknown query keys never reach the session.
		{"telnet://root:pw@10.0.0.1:23/console?name=R2&cmd=reboot", TelnetConsole{Host: "10.0.0.1", Port: 23, Name: "R2"}},
	}
	for _, tc := range valid {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := parseTelnetConsole(tc.raw)
			if err != nil {
				t.Fatalf("parseTelnetConsole(%q) unexpected error: %v", tc.raw, err)
			}
			if got.Action != "telnet-open" {
				t.Fatalf("action = %q, want telnet-open", got.Action)
			}
			if got.Telnet == nil || *got.Telnet != tc.want {
				t.Fatalf("parseTelnetConsole(%q) = %+v, want %+v", tc.raw, got.Telnet, tc.want)
			}
		})
	}

	invalid := []string{
		"",
		"telnet://",
		"telnet://:23",
		"telnet://host:0",
		"telnet://host:65536",
		"telnet://host:abc",
		"telnet://bad host:23",
		"telnet://../../etc/passwd",
		"https://example.com",
		"ssh://root@127.0.0.1",
		"uniterm://open?id=c1",
		"telnet://10.0.0.1:23/" + string(make([]byte, maxConsoleURLLen)),
	}
	for _, raw := range invalid {
		t.Run("invalid_"+raw, func(t *testing.T) {
			if got, err := parseTelnetConsole(raw); err == nil {
				t.Fatalf("parseTelnetConsole(%q) = %+v, want error", raw, got)
			}
		})
	}
}

func TestSanitizeConsoleName(t *testing.T) {
	cases := map[string]string{
		"":                            "",
		"  R1  ":                      "R1",
		"Core\x00 SW\n":               "Core SW",
		"多  空格   名称":                   "多 空格 名称",
		"0123456789012345678901234567890123456789012345678901234567890123456789": "0123456789012345678901234567890123456789012345678901234567890123",
	}
	for in, want := range cases {
		if got := sanitizeConsoleName(in); got != want {
			t.Fatalf("sanitizeConsoleName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestArgvURLEchoIsIgnored(t *testing.T) {
	a := NewApp("")
	a.applyLaunchOptions(parseLaunchArgs([]string{"telnet://10.0.0.9:32768"}))
	if len(a.pendingDeepLinks) != 1 {
		t.Fatalf("pendingDeepLinks = %+v, want 1 entry from argv", a.pendingDeepLinks)
	}
	// Windows/Linux re-deliver a single URL argument as
	// ApplicationLaunchedWithUrl; that echo must not open a second tab.
	a.handleDeepLinkURL("telnet://10.0.0.9:32768")
	if len(a.pendingDeepLinks) != 1 {
		t.Fatalf("echo queued a duplicate: %+v", a.pendingDeepLinks)
	}
	// Once the frontend is ready the echo set is dropped, so a real second
	// click on the same device still reaches the window.
	a.markDeepLinkReady()
	if a.isArgvEcho("telnet://10.0.0.9:32768") {
		t.Fatal("stale argv echo survived markDeepLinkReady")
	}
}

func TestApplyLaunchOptions(t *testing.T) {
	t.Run("mcp start in tray", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{"uniterm://mcp/start?tray=1"}))
		if !a.startHidden || !a.forceStartMCP {
			t.Fatalf("got startHidden=%v forceStartMCP=%v, want true/true", a.startHidden, a.forceStartMCP)
		}
		if len(a.pendingDeepLinks) != 0 {
			t.Fatalf("unexpected pendingDeepLinks: %+v", a.pendingDeepLinks)
		}
	})

	t.Run("open connection overrides tray and queues pending action", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{"--tray", "uniterm://open?id=c1"}))
		if a.startHidden {
			t.Fatal("open deep link should show main window")
		}
		if len(a.pendingDeepLinks) != 1 || a.pendingDeepLinks[0].Action != "open" || a.pendingDeepLinks[0].ConnectionID != "c1" {
			t.Fatalf("pendingDeepLinks = %+v, want open c1", a.pendingDeepLinks)
		}
	})

	t.Run("cli tray and mcp flags", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{"--minimized", "--start-mcp"}))
		if !a.startHidden || !a.forceStartMCP {
			t.Fatalf("got startHidden=%v forceStartMCP=%v, want true/true", a.startHidden, a.forceStartMCP)
		}
	})

	t.Run("console links override tray and queue in order", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{
			"--tray",
			"telnet://10.0.0.1:32768",
			"gns3+telnet://10.0.0.2:32769?name=R2",
		}))
		if a.startHidden {
			t.Fatal("console link should show main window")
		}
		if len(a.pendingDeepLinks) != 2 {
			t.Fatalf("pendingDeepLinks = %+v, want 2 entries", a.pendingDeepLinks)
		}
		if got := a.pendingDeepLinks[0].Telnet; got == nil || got.Host != "10.0.0.1" || got.Port != 32768 {
			t.Fatalf("first queued console = %+v", got)
		}
		if got := a.pendingDeepLinks[1].Telnet; got == nil || got.Host != "10.0.0.2" || got.Name != "R2" {
			t.Fatalf("second queued console = %+v", got)
		}
	})

	t.Run("invalid console links are dropped without affecting the rest", func(t *testing.T) {
		a := NewApp("")
		a.applyLaunchOptions(parseLaunchArgs([]string{
			"telnet://",
			"telnet://host:99999",
			"telnet://10.0.0.3:23",
		}))
		if len(a.pendingDeepLinks) != 1 {
			t.Fatalf("pendingDeepLinks = %+v, want only the valid link", a.pendingDeepLinks)
		}
		if got := a.pendingDeepLinks[0].Telnet; got == nil || got.Host != "10.0.0.3" {
			t.Fatalf("queued console = %+v", got)
		}
	})
}

func TestDeepLinkQueueAndFlush(t *testing.T) {
	a := NewApp("")
	// Before frontend signals ready, dispatch queues the action.
	a.dispatchDeepLinkToFrontend(DeepLinkAction{Action: "open", ConnectionID: "c42"})
	if len(a.pendingDeepLinks) != 1 || a.pendingDeepLinks[0].ConnectionID != "c42" {
		t.Fatalf("expected queued action c42, got %+v", a.pendingDeepLinks)
	}
	// markDeepLinkReady flips ready=true and drains pendingDeepLinks.
	a.markDeepLinkReady()
	if !a.deepLinkReady {
		t.Fatal("expected deepLinkReady=true")
	}
	if len(a.pendingDeepLinks) != 0 {
		t.Fatalf("expected pendingDeepLinks drained, got %+v", a.pendingDeepLinks)
	}
}

func TestConsoleQueueIsBounded(t *testing.T) {
	a := NewApp("")
	for i := 0; i < maxPendingDeepLinks+10; i++ {
		a.dispatchDeepLinkToFrontend(DeepLinkAction{
			Action: "telnet-open",
			Telnet: &TelnetConsole{Host: "10.0.0.1", Port: 32768 + i},
		})
	}
	if len(a.pendingDeepLinks) != maxPendingDeepLinks {
		t.Fatalf("queued %d actions, want the %d-entry cap", len(a.pendingDeepLinks), maxPendingDeepLinks)
	}
	// The oldest entries were dropped, the newest survived.
	last := a.pendingDeepLinks[len(a.pendingDeepLinks)-1].Telnet
	if last == nil || last.Port != 32768+maxPendingDeepLinks+9 {
		t.Fatalf("newest queued console = %+v, want port %d", last, 32768+maxPendingDeepLinks+9)
	}
}
