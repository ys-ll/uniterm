//go:build windows

package platform

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/UserExistsError/conpty"
	"golang.org/x/sys/windows"
)

// HideConsoleWindow must set SysProcAttr.HideWindow (CREATE_NO_WINDOW) so
// console-subsystem children spawned from uniterm's GUI process do not get a
// visible conhost window. Every wsl.exe / cmd.exe spawn site is expected to
// go through this helper; this test pins the behavior it promises.
func TestHideConsoleWindow(t *testing.T) {
	cmd := exec.Command("wsl.exe", "-l", "-q")
	HideConsoleWindow(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideConsoleWindow must set SysProcAttr.HideWindow")
	}
}

// Recreate the updater -> desktop -> ConPTY child inheritance chain without
// changing console handling in the main test process.
func TestRestoreCtrlC(t *testing.T) {
	const role = "UNITERM_TEST_CTRL_C_ROLE"
	const run = "-test.run=^TestRestoreCtrlC$"
	switch os.Getenv(role) {
	case "shell":
		interrupt := make(chan os.Signal, 1)
		signal.Notify(interrupt, os.Interrupt)
		defer signal.Stop(interrupt)
		fmt.Print("READY!")
		select {
		case <-interrupt:
		case <-time.After(5 * time.Second):
			t.Fatal("ConPTY child ignored Ctrl+C")
		}
	case "desktop":
		if err := RestoreCtrlC(); err != nil {
			t.Fatal(err)
		}
		t.Setenv(role, "shell")
		pty, err := conpty.Start(fmt.Sprintf(`"%s" %s`, os.Args[0], run))
		if err != nil {
			t.Fatal(err)
		}
		defer pty.Close()
		reader := bufio.NewReader(pty)
		// ConPTY may emit title and cursor escapes before the child is ready.
		for {
			out, err := reader.ReadString('!')
			if err != nil {
				t.Fatalf("waiting for child: %v", err)
			}
			if strings.HasSuffix(out, "READY!") {
				break
			}
		}
		go io.Copy(io.Discard, reader)
		if _, err := pty.Write([]byte{3}); err != nil {
			t.Fatal(err)
		}
		code, err := pty.Wait(t.Context())
		if err != nil || code != 0 {
			t.Fatalf("Ctrl+C did not reach child (exit %d, err %v)", code, err)
		}
	default:
		if !conpty.IsConPtyAvailable() {
			t.Skip("ConPTY unavailable")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], run)
		cmd.Env = append(os.Environ(), role+"=desktop")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP, HideWindow: true}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("desktop helper: %v\n%s", err, out)
		}
	}
}
