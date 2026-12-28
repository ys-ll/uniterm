package session

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func collectWinRMOutput(s *WinRMSession) *bytes.Buffer {
	var buf bytes.Buffer
	s.SetOnDataCallback(func(data []byte) {
		buf.Write(data)
	})
	return &buf
}

func TestWinRMConsumeOutputSplitMarker(t *testing.T) {
	s := NewWinRMSession("winrm-1")
	out := collectWinRMOutput(s)

	stream := []byte("hello\r\n" + winrmSentinel + `C:\Temp` + "\n")
	// Split in the middle of the sentinel and again inside the prompt path.
	s.consumeOutput(stream[:10])
	s.consumeOutput(stream[10:20])
	s.consumeOutput(stream[20:])

	got := out.String()
	if !strings.HasPrefix(got, "hello\r\n") {
		t.Fatalf("output prefix mismatch: %q", got)
	}
	if strings.Contains(got, "__UE_DONE__") {
		t.Fatalf("sentinel leaked into terminal output: %q", got)
	}
	if !strings.Contains(got, `PS C:\Temp>`) {
		t.Fatalf("prompt with cwd missing: %q", got)
	}
	s.promptMu.Lock()
	prompt := s.prompt
	s.promptMu.Unlock()
	if prompt != `C:\Temp` {
		t.Fatalf("prompt path = %q, want %q", prompt, `C:\Temp`)
	}
}

func TestWinRMConsumeOutputAddsNewlineWhenMissing(t *testing.T) {
	s := NewWinRMSession("winrm-2")
	out := collectWinRMOutput(s)

	s.consumeOutput([]byte("partial" + winrmSentinel + `C:\` + "\n"))
	got := out.String()
	if !strings.HasPrefix(got, "partial\r\n") {
		t.Fatalf("expected CRLF after partial output, got %q", got)
	}
}

func TestWinRMWriteLineEditingAndSubmit(t *testing.T) {
	s := NewWinRMSession("winrm-3")
	out := collectWinRMOutput(s)

	_ = s.Write([]byte("ab"))
	_ = s.Write([]byte("\x7f"))
	_ = s.Write([]byte("c\r"))

	if got := out.String(); got != "ab\b \bc\r\n" {
		t.Fatalf("echo = %q", got)
	}
	select {
	case line := <-s.inputCh:
		if line != "ac" {
			t.Fatalf("submitted line = %q, want ac", line)
		}
	case <-time.After(time.Second):
		t.Fatal("line was not submitted")
	}

	// Up-arrow recalls the previous line and resubmits it.
	_ = s.Write([]byte("\x1b[A"))
	if got := out.String(); !strings.Contains(got, "ac") {
		t.Fatalf("history recall not rendered: %q", got)
	}
	_ = s.Write([]byte("\r"))
	select {
	case line := <-s.inputCh:
		if line != "ac" {
			t.Fatalf("recalled line = %q, want ac", line)
		}
	case <-time.After(time.Second):
		t.Fatal("recalled line was not submitted")
	}
}

func TestWinRMWriteIgnoresUnknownCSI(t *testing.T) {
	s := NewWinRMSession("winrm-4")
	out := collectWinRMOutput(s)

	_ = s.Write([]byte("\x1b[1;5C\x1b[200~xy\x1b[201~"))
	if got, want := out.String(), "xy"; got != want {
		t.Fatalf("echo = %q, want %q", got, want)
	}
	_ = s.Write([]byte("\r"))
	select {
	case line := <-s.inputCh:
		if line != "xy" {
			t.Fatalf("line = %q, want xy", line)
		}
	default:
		t.Fatal("line was not submitted")
	}
}

func TestWinRMEmptyLineRepromptsLocally(t *testing.T) {
	s := NewWinRMSession("winrm-5")
	out := collectWinRMOutput(s)

	_ = s.Write([]byte("\r"))
	got := out.String()
	if !strings.Contains(got, "PS>") {
		t.Fatalf("expected local prompt, got %q", got)
	}
	select {
	case line := <-s.inputCh:
		t.Fatalf("empty line must not be sent, got %q", line)
	default:
	}
}

func TestWinRMExitSendsAgentExitMarker(t *testing.T) {
	s := NewWinRMSession("winrm-6")
	collectWinRMOutput(s)

	_ = s.Write([]byte("exit\r"))
	select {
	case line := <-s.inputCh:
		if line != winrmExitAgent {
			t.Fatalf("submitted %q, want exit marker", line)
		}
	default:
		t.Fatal("exit marker was not queued")
	}
	// Further input after exit is ignored.
	_ = s.Write([]byte("abc\r"))
	select {
	case line := <-s.inputCh:
		t.Fatalf("input accepted after exit: %q", line)
	default:
	}
}

func TestWinRMCtrlCWhileExecuting(t *testing.T) {
	s := NewWinRMSession("winrm-7")
	out := collectWinRMOutput(s)

	s.inMu.Lock()
	s.executing = true
	s.inMu.Unlock()
	_ = s.Write([]byte("abc\x03"))
	got := out.String()
	if !strings.Contains(got, "^C") {
		t.Fatalf("missing ^C echo: %q", got)
	}
	if strings.Contains(got, "PS>") {
		t.Fatalf("prompt must not be printed while executing: %q", got)
	}
}

func TestWinRMDecodeStderrCLIXML(t *testing.T) {
	s := NewWinRMSession("winrm-8")
	in := []byte(`#< CLIXML` + "\r\n" + `<Objs Version="1.1.0.1" xmlns="http://schemas.microsoft.com/powershell/2004/04"><S S="Error">boom_x000D__x000A_</S></Objs>`)
	got := string(s.decodeStderr(in))
	if !strings.Contains(got, "boom\r\n") {
		t.Fatalf("decoded stderr = %q", got)
	}
	if strings.Contains(got, "<Objs") {
		t.Fatalf("xml envelope leaked: %q", got)
	}
}

func TestWinRMAuthMechanism(t *testing.T) {
	cases := []struct {
		name    string
		cfg     ConnectionConfig
		want    string
		wantErr bool
	}{
		{"default", ConnectionConfig{}, "ntlm", false},
		{"password", ConnectionConfig{AuthType: "password"}, "ntlm", false},
		{"identity-basic", ConnectionConfig{AuthType: "identity", WinRMAuthType: "basic"}, "basic", false},
		{"identity-ntlm", ConnectionConfig{AuthType: "identity", WinRMAuthType: "ntlm"}, "ntlm", false},
		{"kerberos-wins", ConnectionConfig{AuthType: "kerberos", WinRMAuthType: "basic"}, "kerberos", false},
		{"unknown", ConnectionConfig{AuthType: "password", WinRMAuthType: "digest"}, "", true},
	}
	for _, tc := range cases {
		got, err := winrmAuthMechanism(tc.cfg)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%s: expected error, got %q", tc.name, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%s: got (%q, %v), want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestWinRMClientRejectsUnknownAuth(t *testing.T) {
	cfg := ConnectionConfig{Type: "winrm", Host: "localhost", WinRMAuthType: "digest"}
	if _, _, err := newWinRMClient(cfg, 5985, false); err == nil {
		t.Fatal("expected error for unsupported auth type")
	}
}

// TestWinRMIntegrationLive runs against a real WinRM endpoint. Enable with:
//
//	UNITRM_WINRM_TEST_HOST=localhost UNITRM_WINRM_TEST_USER=... UNITRM_WINRM_TEST_PASS=... go test ./backend/session -run TestWinRMIntegrationLive -v
func TestWinRMIntegrationLive(t *testing.T) {
	host := os.Getenv("UNITRM_WINRM_TEST_HOST")
	if host == "" {
		t.Skip("set UNITRM_WINRM_TEST_HOST to run the live WinRM test")
	}
	port := 5985
	if p := os.Getenv("UNITRM_WINRM_TEST_PORT"); p != "" {
		port, _ = strconv.Atoi(p)
	}
	cfg := ConnectionConfig{
		Type:          "winrm",
		Host:          host,
		Port:          port,
		User:          os.Getenv("UNITRM_WINRM_TEST_USER"),
		Password:      os.Getenv("UNITRM_WINRM_TEST_PASS"),
		AuthType:      "password",
		WinRMAuthType: os.Getenv("UNITRM_WINRM_TEST_AUTH"),
	}

	s := NewWinRMSession("winrm-live")
	var mu sync.Mutex
	var buf bytes.Buffer
	s.SetOnDataCallback(func(data []byte) {
		mu.Lock()
		buf.Write(data)
		mu.Unlock()
	})
	waitFor := func(substr string, timeout time.Duration) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			mu.Lock()
			got := buf.String()
			mu.Unlock()
			if strings.Contains(got, substr) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("timed out waiting for %q; output so far:\n%s", substr, buf.String())
	}

	if err := s.Connect(cfg); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer s.Disconnect()

	waitFor("PS ", 20*time.Second)

	_ = s.Write([]byte("$x = 41\r"))
	time.Sleep(1500 * time.Millisecond)
	_ = s.Write([]byte("$x + 1\r"))
	waitFor("42\r\n", 15*time.Second)

	_ = s.Write([]byte("cd C:\\Windows\r"))
	waitFor(`PS C:\Windows>`, 15*time.Second)

	_ = s.Write([]byte("Write-Output \"中文测试\"\r"))
	waitFor("中文测试", 15*time.Second)
}

func TestWinRMForegroundShell(t *testing.T) {
	if got := NewWinRMSession("test").ForegroundShell(); got != "powershell" {
		t.Fatalf("unexpected WinRM shell: %q", got)
	}
}

type winrmTestWriter struct {
	bytes.Buffer
	short    bool
	maxWrite int
}

func (w *winrmTestWriter) Write(b []byte) (int, error) {
	w.maxWrite = max(w.maxWrite, len(b))
	if w.short || len(b) > winrmInputChunk {
		return len(b) - 1, nil
	}
	return w.Buffer.Write(b)
}
func TestWinRMInputChunks(t *testing.T) {
	for _, line := range []string{"short", strings.Repeat("x", winrmInputChunk-1), strings.Repeat("中文abc", 30000)} {
		var w winrmTestWriter
		if err := writeWinRMLine(&w, line); err != nil || w.String() != line+"\r\n" {
			t.Fatalf("bad transport for %d bytes: %v", len(line), err)
		}
	}
	if err := writeWinRMLine(&winrmTestWriter{short: true}, "short"); err != io.ErrShortWrite {
		t.Fatal("missed short write")
	}
}

func TestWinRMForegroundLine(t *testing.T) {
	s := NewWinRMSession("local-test")
	out := collectWinRMOutput(s)
	body := strings.Repeat("abcd", 45000)
	line := "__UE_JOB__:fg-test:180000:" + body
	if err := s.WriteForegroundLine(line); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(<-s.inputCh, "\r\n")
	if parts[0] != "__UE_JOB__:fg-test:180000" || parts[len(parts)-1] != "." || strings.Join(parts[1:len(parts)-1], "") != body || out.String() != "\r\n" {
		t.Fatal("unexpected echo or truncated command")
	}
	s.line = []rune("unfinished")
	if s.WriteForegroundLine(line) == nil || string(s.line) != "unfinished" {
		t.Fatal("pending input not protected")
	}
}

func TestWinRMFrameBoundaries(t *testing.T) {
	for _, n := range []int{0, 4, 636, 640, 644, 1024, 32768, 260000} {
		body := strings.Repeat("A", n)
		frame, err := frameWinRMJob("__UE_JOB__:fg-test:" + strconv.Itoa(n) + ":" + body)
		if err != nil {
			t.Fatal(err)
		}
		var w winrmTestWriter
		if err := writeWinRMLine(&w, frame); err != nil {
			t.Fatal(err)
		}
		if w.maxWrite > 642 {
			t.Fatalf("overlong write: %d", w.maxWrite)
		}
		lines := strings.Split(w.String(), "\r\n")
		for _, line := range lines {
			if len(line) > 640 {
				t.Fatal("overlong line")
			}
		}
		if strings.Join(lines[1:len(lines)-2], "") != body || lines[len(lines)-2] != "." {
			t.Fatalf("broken frame for %d", n)
		}
	}
	for _, bad := range []string{"__UE_JOB__:fg-test:8:AAAA", "__UE_JOB__:fg-test:4:A\r\n.", "bad"} {
		if _, err := frameWinRMJob(bad); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestWinRMTextSplitBoundaries(t *testing.T) {
	const input = "\ufeffHOST-中文\n\ufeffCONSOLE\r\n中\ufeff文\rprogress\n\n"
	const want = "HOST-中文\r\nCONSOLE\r\n中\ufeff文\rprogress\r\n\r\n"
	for i := 0; i <= len(input); i++ {
		var norm winRMText
		got := string(norm.normalize([]byte(input[:i]))) + string(norm.normalize([]byte(input[i:])))
		if got != want {
			t.Fatalf("split %d: %q", i, got)
		}
	}
}
func TestWinRMTextPromptBoundary(t *testing.T) {
	s := NewWinRMSession("split")
	out := collectWinRMOutput(s)
	for _, c := range []byte("HOST\n\ufeff中文\r\nEND" + winrmSentinel + "C:\\Temp\n") {
		s.consumeOutput([]byte{c})
	}
	if out.String() != "HOST\r\n中文\r\nEND\r\n"+s.promptText() || !strings.Contains(out.String(), `PS C:\Temp>`) {
		t.Fatalf("unexpected output %q", out.String())
	}
}

func TestWinRMStartupVersion(t *testing.T) {
	for _, v := range []string{"2.0", "5.1", "", "invalid", "5.1 extra"} {
		s := NewWinRMSession("version")
		out := collectWinRMOutput(s)
		var versions []string
		s.SetVersionCallback(func(v string) { versions = append(versions, v) })
		for _, b := range []byte(winrmSentinel + "PSVER=" + v + "\tC:\\Temp\n" + winrmSentinel + "C:\\Next\n") {
			s.consumeOutput([]byte{b})
		}
		if strings.Contains(out.String(), "PSVER") || !strings.Contains(out.String(), `PS C:\Temp>`) || !strings.Contains(out.String(), `PS C:\Next>`) {
			t.Fatal(out.String())
		}
		if v == "2.0" || v == "5.1" {
			if len(versions) != 1 || versions[0] != v {
				t.Fatal(versions)
			}
		} else if len(versions) != 0 {
			t.Fatal(versions)
		}
	}
}
