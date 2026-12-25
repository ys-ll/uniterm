package session

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/crypto/ssh"
)

func TestWindowsServiceStateMapping(t *testing.T) {
	cases := []struct {
		state string
		want  string
	}{
		{"Running", "active"},
		{"Stopped", "inactive"},
		{"Paused", "paused"},
	}
	for _, tc := range cases {
		if got := windowsServiceActive(tc.state); got != tc.want {
			t.Errorf("windowsServiceActive(%q) = %q, want %q", tc.state, got, tc.want)
		}
	}
	modeCases := []struct {
		mode string
		want string
	}{
		{"Auto", "enabled"},
		{"Disabled", "disabled"},
		{"Manual", "manual"},
	}
	for _, tc := range modeCases {
		if got := windowsServiceEnabled(tc.mode); got != tc.want {
			t.Errorf("windowsServiceEnabled(%q) = %q, want %q", tc.mode, got, tc.want)
		}
	}
}

func TestWindowsDeviceCategory(t *testing.T) {
	cases := map[string]string{
		"net":        "network",
		"Bluetooth":  "network",
		"DiskDrive":  "storage",
		"volume":     "storage",
		"Display":    "display",
		"Processor":  "processor",
		"USB":        "bus",
		"UnknownCls": "other",
	}
	for class, want := range cases {
		if got := windowsDeviceCategory(class); got != want {
			t.Errorf("windowsDeviceCategory(%q) = %q, want %q", class, got, want)
		}
	}
}

func TestIsIPv6AddrPort(t *testing.T) {
	if !isIPv6AddrPort("[::]:22") {
		t.Error("[::]:22 should be detected as IPv6")
	}
	if isIPv6AddrPort("0.0.0.0:22") {
		t.Error("0.0.0.0:22 should not be detected as IPv6")
	}
}

func TestEncodePSCommandUTF16(t *testing.T) {
	script := "Write-Output '你好'"
	encoded := encodePSCommand(script)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("UTF-16 byte length must be even, got %d", len(raw))
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = uint16(raw[i*2]) | uint16(raw[i*2+1])<<8
	}
	decoded := string(utf16.Decode(u))
	if !strings.HasPrefix(decoded, psPreamble) || !strings.HasSuffix(decoded, script) {
		t.Errorf("decoded script mismatch: %q", decoded)
	}
}

func TestBuildWindowsPerformanceScript(t *testing.T) {
	all := buildWindowsPerformanceScript(true, true, true, true, true, true)
	for _, marker := range []string{"---S:CPU---", "---CORE---", "---S:MEM---", "---S:DISK---", "---S:NET---", "---NETCARDS---"} {
		if !strings.Contains(all, marker) {
			t.Errorf("full script missing %s", marker)
		}
	}
	// No backticks: PowerShell escape character would be mangled inside Go raw strings.
	if strings.ContainsRune(all, '`') {
		t.Error("script must not contain backticks")
	}
	// Uses only formatted (not raw) perf counters, which are reliable on old
	// servers such as Windows Server 2008 where raw-counter enumeration can hang.
	if strings.Contains(all, "PerfRawData") {
		t.Error("script must use formatted perf counters (PerfFormattedData), not raw")
	}
	if !strings.Contains(all, "PerfFormattedData_PerfOS_Processor") {
		t.Error("script must query the formatted processor class")
	}

	summaryOnly := buildWindowsPerformanceScript(true, false, false, false, false, false)
	if strings.Contains(summaryOnly, "---S:MEM---") || strings.Contains(summaryOnly, "---CORE---") {
		t.Error("disabled sections should not be emitted")
	}
}

func TestNormalizeWindowsPSResult(t *testing.T) {
	t.Run("strips UTF-8 BOM", func(t *testing.T) {
		out, err := normalizeWindowsPSResult([]byte{0xEF, 0xBB, 0xBF, 'o', 's', '=', 'x'}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(out) != "os=x" {
			t.Fatalf("out = %q, want os=x", out)
		}
	})

	t.Run("keeps output when exit status is missing", func(t *testing.T) {
		out, err := normalizeWindowsPSResult([]byte("os=x\r\n"), &ssh.ExitMissingError{})
		if err != nil {
			t.Fatalf("ExitMissingError with output should be ignored: %v", err)
		}
		if string(out) != "os=x\r\n" {
			t.Fatalf("out = %q", out)
		}
	})

	t.Run("keeps error when exit status is missing without output", func(t *testing.T) {
		if _, err := normalizeWindowsPSResult(nil, &ssh.ExitMissingError{}); err == nil {
			t.Fatal("empty output with ExitMissingError should still fail")
		}
	})

	t.Run("keeps other errors when output present", func(t *testing.T) {
		// Win32-OpenSSH on hosts whose default shell is cmd (e.g. Windows
		// Server 2008) can close the channel with a non-ExitMissing error even
		// after powershell already produced valid output. As long as output was
		// captured it is kept; only empty output surfaces the error.
		out, err := normalizeWindowsPSResult([]byte("os=x\r\n"), errors.New("boom"))
		if err != nil {
			t.Fatalf("output should be kept despite error: %v", err)
		}
		if string(out) != "os=x\r\n" {
			t.Fatalf("out = %q", out)
		}
	})

	t.Run("propagates errors when no output at all", func(t *testing.T) {
		sentinel := errors.New("boom")
		if _, err := normalizeWindowsPSResult(nil, sentinel); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want boom", err)
		}
	})
}

func TestPSPreambleGuardsConsoleEncoding(t *testing.T) {
	if !strings.Contains(psPreamble, "try { [Console]::OutputEncoding") || !strings.Contains(psPreamble, "} catch {}") {
		t.Fatalf("OutputEncoding assignment must be guarded for non-interactive channels: %q", psPreamble)
	}
}
