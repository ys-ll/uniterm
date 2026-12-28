package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseLaunchArgs_MobaXtermFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want LaunchOptions
	}{
		{
			name: "newtab ssh command",
			args: []string{"-newtab", "ssh user@10.0.0.1"},
			want: LaunchOptions{
				NewTabCommands: []string{"ssh user@10.0.0.1"},
			},
		},
		{
			name: "exec forces new instance",
			args: []string{"-exec", "ssh -l root 10.0.0.2 -p 2222"},
			want: LaunchOptions{
				ExecCommands:     []string{"ssh -l root 10.0.0.2 -p 2222"},
				ForceNewInstance: true,
			},
		},
		{
			name: "bookmark alone reuses existing instance",
			args: []string{"-bookmark", "Prod Bastion"},
			want: LaunchOptions{
				Bookmarks: []string{"Prod Bastion"},
			},
		},
		{
			name: "bookmark with exitwhendone forces dedicated instance",
			args: []string{"-bookmark", "Prod Bastion", "-exitwhendone"},
			want: LaunchOptions{
				Bookmarks:        []string{"Prod Bastion"},
				ExitWhenDone:     true,
				ForceNewInstance: true,
			},
		},
		{
			name: "hideterm alias and installprotohandler",
			args: []string{"-HIDETERM", "-installprotohandler"},
			want: LaunchOptions{
				StartInTray:         true,
				InstallProtoHandler: true,
			},
		},
		{
			name: "double dash and equals syntax",
			args: []string{"--newtab=ssh ops@db.internal", "--bookmark=Staging", "--hideterm"},
			want: LaunchOptions{
				StartInTray:    true,
				NewTabCommands: []string{"ssh ops@db.internal"},
				Bookmarks:      []string{"Staging"},
			},
		},
		{
			name: "missing value for -newtab does not panic",
			args: []string{"-newtab"},
			want: LaunchOptions{},
		},
		{
			name: "coexists with existing uniterm and telnet links",
			args: []string{"--mcp", "-newtab", "ssh root@1.2.3.4", "uniterm://settings/mcp", "telnet://10.0.0.9:23"},
			want: LaunchOptions{
				StartMCP:       true,
				DeepLinkURL:    "uniterm://settings/mcp",
				TelnetURLs:     []string{"telnet://10.0.0.9:23"},
				NewTabCommands: []string{"ssh root@1.2.3.4"},
			},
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

func TestParseCLICommand_SSH(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want CLISSHConfig
	}{
		{
			name: "user@host",
			raw:  "ssh user@192.168.1.10",
			want: CLISSHConfig{Host: "192.168.1.10", Port: 22, User: "user"},
		},
		{
			name: "flags before and after host",
			raw:  "ssh -l admin 10.0.0.5 -p 2222",
			want: CLISSHConfig{Host: "10.0.0.5", Port: 2222, User: "admin"},
		},
		{
			name: "compact flags with key path and X11",
			raw:  `ssh -p2200 -lops -i "C:\Users\me\.ssh\id_ed25519" -X prod.example.com`,
			want: CLISSHConfig{
				Host:      "prod.example.com",
				Port:      2200,
				User:      "ops",
				KeyPath:   filepath.Clean(`C:\Users\me\.ssh\id_ed25519`),
				EnableX11: true,
			},
		},
		{
			name: "host only",
			raw:  "ssh.exe bastion.internal",
			want: CLISSHConfig{Host: "bastion.internal", Port: 22},
		},
		{
			name: "ipv6 literal",
			raw:  "ssh root@[::1] -p 2222",
			want: CLISSHConfig{Host: "::1", Port: 2222, User: "root"},
		},
		{
			name: "ssh url without password",
			raw:  "ssh ssh://deploy@10.1.2.3:2202",
			want: CLISSHConfig{Host: "10.1.2.3", Port: 2202, User: "deploy"},
		},
		{
			name: "remote command flags preserved verbatim",
			raw:  "ssh user@10.0.0.1 -p 2222 ls -la /var/log",
			want: CLISSHConfig{
				Host:          "10.0.0.1",
				Port:          2222,
				User:          "user",
				RemoteCommand: "ls -la /var/log",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseCLICommand(tc.raw)
			if err != nil {
				t.Fatalf("parseCLICommand(%q) unexpected error: %v", tc.raw, err)
			}
			if got.Action != "cli-ssh" {
				t.Fatalf("action = %q, want cli-ssh", got.Action)
			}
			if got.SSH == nil || *got.SSH != tc.want {
				t.Fatalf("SSH = %+v, want %+v", got.SSH, tc.want)
			}
		})
	}
}

func TestParseCLICommand_Telnet(t *testing.T) {
	got, err := parseCLICommand("telnet 10.0.0.8 2323")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Action != "telnet-open" || got.Telnet == nil || got.Telnet.Host != "10.0.0.8" || got.Telnet.Port != 2323 {
		t.Fatalf("got = %+v, want telnet-open 10.0.0.8:2323", got)
	}

	gotDefault, err := parseCLICommand("telnet switch-01.lab")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotDefault.Action != "telnet-open" || gotDefault.Telnet == nil || gotDefault.Telnet.Port != 23 {
		t.Fatalf("got = %+v, want default port 23", gotDefault)
	}
}

func TestParseCLICommand_FallbackToLocal(t *testing.T) {
	cases := []string{
		"ping 1.1.1.1",
		"powershell -NoLogo",
		"ssh -L 8080:127.0.0.1:80 user@bastion",
		"ssh -o StrictHostKeyChecking=no user@10.0.0.1",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			got, err := parseCLICommand(raw)
			if err != nil {
				t.Fatalf("parseCLICommand(%q) unexpected error: %v", raw, err)
			}
			if got.Action != "cli-local" || got.Local == nil || got.Local.Command != raw {
				t.Fatalf("got = %+v, want cli-local with %q", got, raw)
			}
		})
	}
}

func TestParseCLICommand_RejectsPasswordsOnArgv(t *testing.T) {
	cases := []string{
		"ssh root:secret@10.0.0.1",
		"ssh ssh://root:secret@10.0.0.1:22",
		"ssh -l root:secret 10.0.0.1",
		"ssh --password secret root@10.0.0.1",
		"ssh -pw=secret root@10.0.0.1",
		"ssh -o BatchMode=yes --password secret root@10.0.0.1",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			got, err := parseCLICommand(raw)
			if !errors.Is(err, errCLIPasswordForbidden) {
				t.Fatalf("parseCLICommand(%q) = (%+v, %v), want errCLIPasswordForbidden", raw, got, err)
			}
		})
	}
}

func TestApplyLaunchOptions_CLIActions(t *testing.T) {
	t.Run("exec with exitwhendone queues native ssh action", func(t *testing.T) {
		a := NewApp("")
		opts := parseLaunchArgs([]string{"-exec", "ssh -l ops 10.2.3.4 -p 2222", "-exitwhendone"})
		a.applyLaunchOptions(opts)

		if len(a.pendingDeepLinks) != 1 {
			t.Fatalf("pendingDeepLinks = %+v, want 1 entry", a.pendingDeepLinks)
		}
		act := a.pendingDeepLinks[0]
		if act.Action != "cli-ssh" || !act.ExitWhenDone {
			t.Fatalf("action = %+v, want cli-ssh with ExitWhenDone=true", act)
		}
		if act.SSH == nil || act.SSH.Host != "10.2.3.4" || act.SSH.Port != 2222 || act.SSH.User != "ops" {
			t.Fatalf("SSH = %+v", act.SSH)
		}
	})

	t.Run("newtab with hideterm respects tray flag", func(t *testing.T) {
		a := NewApp("")
		opts := parseLaunchArgs([]string{"-hideterm", "-newtab", "ssh user@10.0.0.1"})
		a.applyLaunchOptions(opts)

		if !a.startHidden {
			t.Fatal("expected startHidden=true when -hideterm is passed")
		}
		if len(a.pendingDeepLinks) != 1 || a.pendingDeepLinks[0].Action != "cli-ssh" {
			t.Fatalf("pendingDeepLinks = %+v, want cli-ssh", a.pendingDeepLinks)
		}
		if a.pendingDeepLinks[0].ExitWhenDone {
			t.Fatal("newtab must not set ExitWhenDone")
		}
	})

	t.Run("second instance queues newtab and bookmark", func(t *testing.T) {
		a := NewApp("")
		a.handleSecondInstance([]string{"-newtab", "ssh root@10.0.0.9", "-bookmark", "MyServer"})
		if len(a.pendingDeepLinks) != 2 {
			t.Fatalf("pendingDeepLinks = %+v, want 2 entries", a.pendingDeepLinks)
		}
		if a.pendingDeepLinks[0].Action != "cli-ssh" || a.pendingDeepLinks[0].SSH.Host != "10.0.0.9" {
			t.Fatalf("first = %+v", a.pendingDeepLinks[0])
		}
		if a.pendingDeepLinks[1].Action != "bookmark" || a.pendingDeepLinks[1].BookmarkName != "MyServer" {
			t.Fatalf("second = %+v", a.pendingDeepLinks[1])
		}
	})
}
