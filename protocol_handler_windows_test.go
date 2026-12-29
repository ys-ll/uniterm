//go:build windows

package main

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestWriteProtocolHandler(t *testing.T) {
	testKeyPath := fmt.Sprintf(`Software\uniTermTest\ProtocolHandler-%d`, os.Getpid())
	defer func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, testKeyPath+`\shell\open\command`)
		_ = registry.DeleteKey(registry.CURRENT_USER, testKeyPath+`\shell\open`)
		_ = registry.DeleteKey(registry.CURRENT_USER, testKeyPath+`\shell`)
		_ = registry.DeleteKey(registry.CURRENT_USER, testKeyPath+`\DefaultIcon`)
		_ = registry.DeleteKey(registry.CURRENT_USER, testKeyPath)
	}()

	exe := `C:\Program Files\uniTerm\uniTerm.exe`
	if err := writeProtocolHandler(registry.CURRENT_USER, testKeyPath, exe); err != nil {
		t.Fatalf("writeProtocolHandler failed: %v", err)
	}

	k, err := registry.OpenKey(registry.CURRENT_USER, testKeyPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open base key: %v", err)
	}
	defer k.Close()

	if desc, _, err := k.GetStringValue(""); err != nil || desc != "URL:uniTerm Protocol" {
		t.Fatalf("description = (%q, %v), want URL:uniTerm Protocol", desc, err)
	}
	if marker, _, err := k.GetStringValue("URL Protocol"); err != nil || marker != "" {
		t.Fatalf("URL Protocol = (%q, %v), want empty string", marker, err)
	}

	cmdKey, err := registry.OpenKey(registry.CURRENT_USER, testKeyPath+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open command key: %v", err)
	}
	defer cmdKey.Close()
	wantCmd := `"C:\Program Files\uniTerm\uniTerm.exe" "%1"`
	if gotCmd, _, err := cmdKey.GetStringValue(""); err != nil || gotCmd != wantCmd {
		t.Fatalf("command = (%q, %v), want %q", gotCmd, err, wantCmd)
	}
}
