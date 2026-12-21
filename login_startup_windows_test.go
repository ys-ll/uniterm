package main

import (
	"reflect"
	"testing"

	"golang.org/x/sys/windows"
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
