package main

import (
	"strings"
	"testing"
)

func TestParseDeepLinkQuickConnect(t *testing.T) {
	act, err := parseDeepLink("uniterm://quick?type=ssh&host=10.0.0.12&port=2222&user=ops&identity=prod-key&name=Web+01&password=leaked")
	if err != nil {
		t.Fatalf("parseDeepLink quick failed: %v", err)
	}
	if act.Action != "quick-connect" || act.Connection == nil {
		t.Fatalf("unexpected action: %+v", act)
	}
	c := act.Connection
	if c.Type != "ssh" || c.Host != "10.0.0.12" || c.Port != 2222 || c.User != "ops" || c.Identity != "prod-key" || c.Name != "Web 01" {
		t.Fatalf("unexpected quick connection: %+v", c)
	}

	// Alias uniterm://temp with default protocol/port
	act2, err := parseDeepLink("uniterm://temp?host=db.internal&identity_id=id-99")
	if err != nil {
		t.Fatalf("parseDeepLink temp failed: %v", err)
	}
	if act2.Action != "quick-connect" || act2.Connection.Type != "ssh" || act2.Connection.Port != 22 || act2.Connection.Identity != "id-99" {
		t.Fatalf("unexpected temp connection: %+v", act2)
	}
}

func TestParseDeepLinkNewConnection(t *testing.T) {
	act, err := parseDeepLink("uniterm://new?type=rdp&host=192.168.1.50&identity=win-admin&group=Prod&title=WinBox")
	if err != nil {
		t.Fatalf("parseDeepLink new failed: %v", err)
	}
	if act.Action != "new-connection" || act.Connection == nil {
		t.Fatalf("unexpected action: %+v", act)
	}
	c := act.Connection
	if c.Type != "rdp" || c.Host != "192.168.1.50" || c.Port != 3389 || c.Identity != "win-admin" || c.Group != "Prod" || c.Name != "WinBox" {
		t.Fatalf("unexpected new connection: %+v", c)
	}

	// uniterm://new allows empty host to pre-open the form with just type/group
	actEmpty, err := parseDeepLink("uniterm://new?type=vnc&group=Lab")
	if err != nil {
		t.Fatalf("parseDeepLink new without host failed: %v", err)
	}
	if actEmpty.Connection.Type != "vnc" || actEmpty.Connection.Port != 5900 || actEmpty.Connection.Group != "Lab" {
		t.Fatalf("unexpected new connection without host: %+v", actEmpty.Connection)
	}
}

func TestParseDeepLinkConnectionValidation(t *testing.T) {
	bad := []string{
		"uniterm://quick",
		"uniterm://quick?type=ssh&host=bad..host",
		"uniterm://quick?type=ssh&host=10.0.0.1&port=99999",
		"uniterm://quick?type=tcp&host=10.0.0.1",
		"uniterm://quick?type=exec&host=10.0.0.1",
		"uniterm://quick?host=" + strings.Repeat("a", 2100),
	}
	for _, raw := range bad {
		if _, err := parseDeepLink(raw); err == nil {
			t.Fatalf("expected error for %q", raw)
		}
	}
}

func TestApplyLaunchOptionsDispatchesQuickAndNew(t *testing.T) {
	cases := []struct {
		name       string
		rawURL     string
		wantAction string
		wantHost   string
	}{
		{
			name:       "quick-connect",
			rawURL:     "uniterm://quick?type=ssh&host=127.0.0.1&port=22&name=probe",
			wantAction: "quick-connect",
			wantHost:   "127.0.0.1",
		},
		{
			name:       "new-connection",
			rawURL:     "uniterm://new?type=rdp&host=192.168.1.50&name=WinBox",
			wantAction: "new-connection",
			wantHost:   "192.168.1.50",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{startHidden: true}
			app.applyLaunchOptions(LaunchOptions{
				StartInTray: true,
				DeepLinkURL: tc.rawURL,
			})
			if app.startHidden {
				t.Fatalf("expected startHidden=false for %s", tc.wantAction)
			}
			if len(app.pendingDeepLinks) != 1 {
				t.Fatalf("expected 1 pending deeplink, got %d", len(app.pendingDeepLinks))
			}
			got := app.pendingDeepLinks[0]
			if got.Action != tc.wantAction || got.Connection == nil || got.Connection.Host != tc.wantHost {
				t.Fatalf("unexpected queued action: %+v", got)
			}
		})
	}
}

func TestHandleDeepLinkURLDispatchesQuickAndNew(t *testing.T) {
	cases := []struct {
		name       string
		rawURL     string
		wantAction string
		wantHost   string
	}{
		{
			name:       "quick-connect",
			rawURL:     "uniterm://quick?type=ssh&host=10.0.0.12&port=2222",
			wantAction: "quick-connect",
			wantHost:   "10.0.0.12",
		},
		{
			name:       "new-connection",
			rawURL:     "uniterm://new?type=ssh&host=10.0.0.13",
			wantAction: "new-connection",
			wantHost:   "10.0.0.13",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{}
			app.handleDeepLinkURL(tc.rawURL)
			if len(app.pendingDeepLinks) != 1 {
				t.Fatalf("expected 1 dispatched/queued deeplink, got %d", len(app.pendingDeepLinks))
			}
			got := app.pendingDeepLinks[0]
			if got.Action != tc.wantAction || got.Connection == nil || got.Connection.Host != tc.wantHost {
				t.Fatalf("unexpected dispatched action: %+v", got)
			}
		})
	}
}
