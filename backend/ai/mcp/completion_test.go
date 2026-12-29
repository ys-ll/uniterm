package mcp

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCompletionScannerEveryReadBoundary(t *testing.T) {
	const token = "fg-test"
	prefix := "__UT_" + token + ";"
	wire := "中文 output\r\n" + prefix + "23__$ next prompt"
	for split := 0; split <= len(wire); split++ {
		sc := completionScanner{prefix: []byte(prefix)}
		a, code, done := sc.feed([]byte(wire[:split]))
		if !done {
			b, status, finished := sc.feed([]byte(wire[split:]))
			a = append(a, b...)
			code, done = status, finished
		}
		if string(a) != "中文 output\r\n" || !done || code != 23 {
			t.Fatalf("split %d: %q %d %v", split, a, code, done)
		}
	}
}

func TestCompletionCommandsInRealShells(t *testing.T) {
	for _, shell := range []string{"bash", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if runtime.GOOS == "windows" && shell == "bash" {
				gitBash := `C:\Program Files\Git\bin\bash.exe`
				if _, statErr := os.Stat(gitBash); statErr == nil {
					path, err = gitBash, nil
				}
			}
			if err != nil {
				t.Skip("shell unavailable")
			}
			const token = "fg-test-real-shell"
			command := "printf '%s\\n' \"a'b\"; sleep 0.15; printf 'last line\\n'; (exit 7)"
			if shell == "powershell" {
				command = `Write-Output "a'b"; Start-Sleep -Milliseconds 150; Get-Item .; Write-Output 'last line'; cmd /c exit 7`
			}
			wrapped, _, ok := CompletionCommand(command, shell, "", token, "\n")
			if !ok {
				t.Fatal("supported shell rejected")
			}
			var cmd *exec.Cmd
			if shell == "bash" {
				cmd = exec.Command(path, "--noprofile", "--norc", "-c", wrapped)
			} else {
				cmd = exec.Command(path, "-NoProfile", "-NonInteractive", "-Command", wrapped)
			}
			started := time.Now()
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("wrapper failed: %v %q", err, out)
			}
			sc := completionScanner{prefix: []byte("__UT_" + token + ";")}
			cleaned, code, done := sc.feed(out)
			if !done || code != 7 || !strings.Contains(string(cleaned), "a'b") || !strings.Contains(string(cleaned), "last line") {
				t.Fatalf("missing output/exit: %q code=%d done=%v", out, code, done)
			}
			if time.Since(started) < 150*time.Millisecond {
				t.Fatal("returned before command finished")
			}
		})
	}
}

// The GBK filter path (see session.LocalSession.ExecFilterEncoding) runs the
// command's output through a fifo + Perl line filter inside the real shell.
func TestCompletionCommandGBKFilter(t *testing.T) {
	bashPath, err := exec.LookPath("bash")
	if runtime.GOOS == "windows" {
		gitBash := `C:\Program Files\Git\bin\bash.exe`
		if _, statErr := os.Stat(gitBash); statErr == nil {
			bashPath, err = gitBash, nil
		}
	}
	if err != nil {
		t.Skip("bash unavailable")
	}
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl unavailable: filter degrades to passthrough")
	}
	const token = "fg-test-gbk"
	// Emit raw GBK bytes via printf \xHH escapes (\xB2\xE2\xCA\xD4 is GBK for
	// "测试") instead of shelling out to iconv, which is not shipped with Git
	// Bash and broke the test on Windows. The filter must re-encode the invalid
	// UTF-8 line from cp936, while the UTF-8 echo passes through untouched.
	command := `printf '\xB2\xE2\xCA\xD4\n'; echo 中文直出`
	wrapped, _, ok := CompletionCommand(command, "bash", "cp936", token, "\n")
	if !ok {
		t.Fatal("supported shell rejected")
	}
	out, err := exec.Command(bashPath, "--noprofile", "--norc", "-c", wrapped).CombinedOutput()
	if err != nil {
		t.Fatalf("wrapper failed: %v %q", err, out)
	}
	sc := completionScanner{prefix: []byte("__UT_" + token + ";")}
	cleaned, code, done := sc.feed(out)
	if !done || code != 0 {
		t.Fatalf("missing completion: %q", cleaned)
	}
	if !strings.Contains(string(cleaned), "测试") || !strings.Contains(string(cleaned), "中文直出") {
		t.Fatalf("filter output wrong: %q", cleaned)
	}
}

func TestTimeoutKeepsPartialLineAndOriginalSessionLock(t *testing.T) {
	r := NewRegistry()
	p := &fakePty{alive: true}
	j, err := r.StartWithScreen(p, "s", "read", "\n", 40*time.Millisecond, 0, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	p.emit("partial")
	waitState(t, j, StateTimeout)
	out, _, _, _, _ := j.Snapshot()
	if string(out) != "partial" {
		t.Fatalf("partial output lost: %q", out)
	}
	// The wait timeout keeps the session lock, but a NEW command supersedes
	// the timed-out job (see TestTakeOverSupersedesTimedOutJob); this test
	// exercises the no-new-command path: the tap stays installed, so output
	// emitted after the timeout is still collected when Collect resumes.
	p.emit(" continued\r\nlate line\r\n")
	if resumed, ok := r.Collect("s", time.Second); !ok || resumed != j {
		t.Fatal("did not resume original job")
	}
	p.complete(j, 0)
	waitDone(t, j, time.Second)
	out, _, _, _, _ = j.Snapshot()
	if string(out) != "partial continued\nlate line\n" {
		t.Fatalf("lost/duplicated partial line: %q", out)
	}
	// Completion frees the lock immediately, without depending on watcher scheduling.
	next, err := r.Start(p, "s", "next", "\n", time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	p.complete(next, 0)
}

// The echo fallback for shells outside the known list: the acknowledgement is
// two echo lines after the command (`echo ""` + `echo __UT_<token>__`). Passing
// an explicit empty string instead of a bare `echo` avoids PowerShell's
// interactive `Write-Output` `InputObject[0]:` prompt (#1852). Detection must
// anchor on line start so the terminal echo of the typed marker line (preceded
// by "echo ") can never impersonate it, must tolerate the command's own output
// ending without a trailing newline (the filler echo guarantees the marker's
// leading newline), and reports no exit code.
func TestEchoFallbackCompletionForUnknownShell(t *testing.T) {
	wire, sc, ok := CompletionCommand("uname -a", "", "", "fg-x", "\n")
	if !ok || sc == nil || !sc.plain {
		t.Fatalf("unknown shell must get the plain echo fallback: ok=%v sc=%v", ok, sc)
	}
	if want := "uname -a\necho \"\"\necho __UT_fg-x__"; wire != want {
		t.Fatalf("wire=%q want %q", wire, want)
	}

	// The terminal echo of the typed lines must not complete the job.
	if _, _, done := sc.feed([]byte("$ uname -a\r\necho \"\"\r\necho __UT_fg-x__\r\n")); done {
		t.Fatal("typed echo impersonated the acknowledgement")
	}
	// A marker appearing directly after a newline is indistinguishable from a
	// genuine acknowledgement — and that is fine: only the typed echo carries
	// "echo " before the token, which the line-start anchor excludes.

	// Real acknowledgement: command output ends without a trailing newline,
	// the filler echo re-establishes the line boundary before the marker.
	sc = &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
	cleaned, code, done := sc.feed([]byte("partial"))
	if done {
		t.Fatal("completed on keep-back chunk")
	}
	b, code, done := sc.feed([]byte(" output\r\n\"\"\r\n__UT_fg-x__\r\n$ "))
	cleaned = append(cleaned, b...)
	if !done || code != -1 {
		t.Fatalf("done=%v code=%d", done, code)
	}
	// The next prompt after the marker is intentionally not part of the result.
	if string(cleaned) != "partial output\r\n\"\"\r\n" {
		t.Fatalf("marker not stripped from output: %q", cleaned)
	}

	// Arbitrary read boundaries, like the eval-mode scanner.
	wire = "out\r\n" + "\n__UT_fg-x__\r\n$ "
	for split := 0; split <= len(wire); split++ {
		sc := &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
		a, code, done := sc.feed([]byte(wire[:split]))
		if !done {
			b, status, finished := sc.feed([]byte(wire[split:]))
			a = append(a, b...)
			code, done = status, finished
		}
		if !done || code != -1 || string(a) != "out\r\n\n" {
			t.Fatalf("split %d: %q %d %v", split, a, code, done)
		}
	}
}

// Exercises the unknown-shell echo fallback against real shells (POSIX + PowerShell
// when installed), including a command whose output omits a trailing newline.
// In PowerShell, a bare `echo` would prompt for InputObject[0] and fail/hang.
func TestEchoFallbackInRealShells(t *testing.T) {
	for _, tc := range []struct {
		name    string
		bin     string
		args    []string
		command string
	}{
		{"sh", "sh", []string{"-s"}, `printf 'partial-out'`},
		{"bash", "bash", []string{"--noprofile", "--norc", "-s"}, `printf 'partial-out'`},
		{"zsh", "zsh", []string{"-f", "-s"}, `printf 'partial-out'`},
		{"powershell", "powershell", []string{"-NoProfile", "-NonInteractive", "-Command", "-"}, `[Console]::Write('partial-out')`},
		{"pwsh", "pwsh", []string{"-NoProfile", "-NonInteractive", "-Command", "-"}, `[Console]::Write('partial-out')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, err := exec.LookPath(tc.bin)
			if err != nil {
				t.Skipf("%s unavailable", tc.bin)
			}
			const token = "fg-fallback-real"
			wire, sc, ok := CompletionCommand(tc.command, "", "", token, "\n")
			if !ok || sc == nil || !sc.plain {
				t.Fatalf("expected plain echo fallback: ok=%v sc=%v", ok, sc)
			}
			cmd := exec.Command(path, tc.args...)
			cmd.Stdin = strings.NewReader(wire + "\n")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("fallback failed in %s: %v out=%q", tc.name, err, out)
			}
			cleaned, code, done := sc.feed(out)
			if !done || code != -1 || !strings.Contains(string(cleaned), "partial-out") {
				t.Fatalf("unexpected fallback result in %s: out=%q cleaned=%q code=%d done=%v", tc.name, out, cleaned, code, done)
			}
		})
	}
}

func TestUnknownShellWaitsForTimeoutDespitePromptAndForeignMarker(t *testing.T) {
	r := NewRegistry()
	p := &fakePty{alive: true}
	// The interface wrapper intentionally omits ForegroundShell.
	j, err := r.Start(struct{ Pty }{p}, "s", "cmd", "\n", 150*time.Millisecond, 0)
	if err != nil {
		t.Fatal(err)
	}
	p.emit(fmt.Sprintf("$ done?\r\n__UT_%s;0__", j.ID))
	time.Sleep(50 * time.Millisecond)
	_, _, _, state, _ := j.Snapshot()
	if state != StateRunning {
		t.Fatalf("unverified completion: %s", state)
	}
	waitState(t, j, StateTimeout)
	_ = r.Interrupt(j.ID)
}

// Bash 5.1+ ends bracketed paste with ESC[?2004l CR after Enter, and systemd's
// shell integration (Ubuntu 25.04+) emits an OSC 3008 context sequence before
// each command's output, so the marker line does not start right after the
// newline. Bytes captured from an SSH session to Ubuntu (bash 5.3).
func TestEchoFallbackToleratesControlSequencesAtLineStart(t *testing.T) {
	osc := "\x1b]3008;start=359178d1;type=command;user=envuser;cwd=/home/envuser\x1b\\"
	wire := "$ echo __UT_fg-x__\r\n\x1b[?2004l\r" + osc + "__UT_fg-x__\r\n\x1b[?2004h$ "
	for split := 0; split <= len(wire); split++ {
		sc := &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
		a, code, done := sc.feed([]byte(wire[:split]))
		if !done {
			b, status, finished := sc.feed([]byte(wire[split:]))
			a = append(a, b...)
			code, done = status, finished
		}
		if !done || code != -1 || string(a) != "$ echo __UT_fg-x__\r\n" {
			t.Fatalf("split %d: %q %d %v", split, a, code, done)
		}
	}
	// BEL-terminated OSC and a charset designation are skipped too.
	sc := &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
	if _, _, done := sc.feed([]byte("out\n\x1b]0;title\x07\x1b(B__UT_fg-x__\r\n")); !done {
		t.Fatal("BEL OSC / ESC ( B not skipped")
	}
	// Visible text between the newline and the marker disqualifies the line,
	// even behind control sequences: the typed echo never completes the job.
	sc = &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
	out, _, done := sc.feed([]byte("x\n\x1b[?2004h\x1b[01;32m$\x1b[0m echo __UT_fg-x__\r\nmore"))
	if done || string(out) != "x\n\x1b[?2004h\x1b[01;32m$\x1b[0m echo __UT_fg-x__\r\nmore" {
		t.Fatalf("typed echo: done=%v out=%q", done, out)
	}
	// An endless escape sequence is not held back forever.
	sc = &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
	junk := "\n\x1b]" + strings.Repeat("a", plainLineMax+10)
	out, _, done = sc.feed([]byte(junk))
	if done || string(out) != junk {
		t.Fatalf("unbounded hold-back: done=%v len=%d", done, len(out))
	}
	// A malformed CSI or an unterminated OSC must not swallow the newline that
	// starts the marker line; the scanner resyncs on the next line.
	for _, wire := range []string{
		"x\n\x1b[12\n__UT_fg-x__\r\n",
		"x\n\x1b]0;title\n__UT_fg-x__\r\n",
		"x\n\x1b]0;ti\x1btle\n__UT_fg-x__\r\n",
	} {
		sc = &completionScanner{prefix: []byte("\n__UT_fg-x__"), plain: true}
		out, _, done = sc.feed([]byte(wire))
		if !done {
			t.Fatalf("malformed control sequence blocked completion: %q", wire)
		}
	}
}

func TestWinRMCompletionFrame(t *testing.T) {
	cmd := strings.Repeat("# 中文\n", 25000) + "Write-Output 'ok'"
	wire, sc, ok := CompletionCommand(cmd, "winrm-powershell", "", "fg-test", "\n")
	if !ok || strings.ContainsAny(wire, "\r\n") {
		t.Fatal("not a single line")
	}
	parts := strings.SplitN(wire, ":", 4)
	if len(parts) != 4 || parts[0] != "__UE_JOB__" || parts[1] != "fg-test" || parts[2] != fmt.Sprint(len(parts[3])) {
		t.Fatal("invalid header")
	}
	encoded := parts[3]
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || string(data) != cmd {
		t.Fatal("script changed")
	}
	a, _, done := sc.feed([]byte("ok\r\n__UT_fg-"))
	if done {
		t.Fatal("early completion")
	}
	b, code, done := sc.feed([]byte("test;0__\r\n"))
	if !done || code != 0 || string(a)+string(b) != "ok\r\n" {
		t.Fatal("lost output")
	}
}
