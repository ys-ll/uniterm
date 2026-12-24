package session

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf16"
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
	// The net card lines are tab-delimited so adapter names with spaces survive.
	if !strings.Contains(all, "[string][char]9") {
		t.Error("NETCARDS should be tab-delimited")
	}

	summaryOnly := buildWindowsPerformanceScript(true, false, false, false, false, false)
	if strings.Contains(summaryOnly, "---S:MEM---") || strings.Contains(summaryOnly, "---CORE---") {
		t.Error("disabled sections should not be emitted")
	}
}
