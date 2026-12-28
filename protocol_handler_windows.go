//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const protocolHandlerBaseKey = `Software\Classes\` + deepLinkScheme

// installProtocolHandler registers the uniterm:// URL protocol handler for the
// current user (HKCU\Software\Classes\uniterm), mirroring the NSIS installer's
// HKCR\uniterm keys without requiring administrator privileges.
func installProtocolHandler() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("get uniTerm executable path: %w", err)
	}
	return writeProtocolHandler(registry.CURRENT_USER, protocolHandlerBaseKey, exe)
}

func writeProtocolHandler(root registry.Key, baseKeyPath, executable string) error {
	baseKey, _, err := registry.CreateKey(root, baseKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create protocol registry key: %w", err)
	}
	defer baseKey.Close()

	if err := baseKey.SetStringValue("", "URL:uniTerm Protocol"); err != nil {
		return fmt.Errorf("set protocol description: %w", err)
	}
	if err := baseKey.SetStringValue("URL Protocol", ""); err != nil {
		return fmt.Errorf("set URL Protocol marker: %w", err)
	}

	iconKey, _, err := registry.CreateKey(root, baseKeyPath+`\DefaultIcon`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create protocol DefaultIcon key: %w", err)
	}
	defer iconKey.Close()
	if err := iconKey.SetStringValue("", fmt.Sprintf(`"%s",0`, executable)); err != nil {
		return fmt.Errorf("set protocol DefaultIcon: %w", err)
	}

	cmdKey, _, err := registry.CreateKey(root, baseKeyPath+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create protocol command key: %w", err)
	}
	defer cmdKey.Close()
	if err := cmdKey.SetStringValue("", fmt.Sprintf(`"%s" "%%1"`, executable)); err != nil {
		return fmt.Errorf("set protocol command: %w", err)
	}
	return nil
}
