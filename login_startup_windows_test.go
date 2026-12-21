//go:build windows

package main

import (
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestLoginStartupCommand(t *testing.T) {
	for _, executable := range []string{`C:\uniTerm\uniTerm.exe`, `C:\Program Files\uniTerm\uniTerm.exe`} {
		for _, startInTray := range []bool{false, true} {
			args, err := windows.DecomposeCommandLine(loginStartupCommand(executable, startInTray))
			if err != nil {
				t.Fatal(err)
			}
			want := []string{executable}
			if startInTray {
				want = append(want, "--tray")
			}
			if !reflect.DeepEqual(args, want) {
				t.Errorf("startup arguments = %q, want %q", args, want)
			}
		}
	}
}

func TestLoginStartupRegistryRoundTrip(t *testing.T) {
	keyPath := fmt.Sprintf(`Software\uniTerm-startup-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, keyPath)
	})

	assertState := func(want LoginStartupSettings) {
		t.Helper()
		got, err := readLoginStartup(registry.CURRENT_USER, keyPath)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("login startup state = %+v, want %+v", got, want)
		}
	}

	assertState(LoginStartupSettings{})

	executable := `C:\Program Files\uniTerm\uniTerm.exe`
	if err := writeLoginStartup(registry.CURRENT_USER, keyPath, executable, true, true); err != nil {
		t.Fatal(err)
	}
	assertState(LoginStartupSettings{Enabled: true, StartInTray: true})

	if err := writeLoginStartup(registry.CURRENT_USER, keyPath, executable, true, false); err != nil {
		t.Fatal(err)
	}
	assertState(LoginStartupSettings{Enabled: true, StartInTray: false})

	if err := writeLoginStartup(registry.CURRENT_USER, keyPath, "", false, false); err != nil {
		t.Fatal(err)
	}
	assertState(LoginStartupSettings{})

	if err := registry.DeleteKey(registry.CURRENT_USER, keyPath); err != nil {
		t.Fatal(err)
	}
	if err := writeLoginStartup(registry.CURRENT_USER, keyPath, "", false, false); err != nil {
		t.Fatalf("disabling a missing startup key should be a no-op: %v", err)
	}
}
