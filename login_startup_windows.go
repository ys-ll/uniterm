//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const (
	loginStartupKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	loginStartupName = "uniTerm"
)

func (a *App) GetLoginStartup() (LoginStartupSettings, error) {
	if serverMode {
		return LoginStartupSettings{}, errLoginStartupUnavailable
	}
	return readLoginStartup(registry.CURRENT_USER, loginStartupKey)
}

func (a *App) SetLoginStartup(enabled, startInTray bool) error {
	if serverMode {
		return errLoginStartupUnavailable
	}
	var executable string
	if enabled {
		var err error
		executable, err = os.Executable()
		if err != nil {
			return fmt.Errorf("get uniTerm executable path: %w", err)
		}
	}
	return writeLoginStartup(registry.CURRENT_USER, loginStartupKey, executable, enabled, startInTray)
}

func readLoginStartup(root registry.Key, keyPath string) (LoginStartupSettings, error) {
	key, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return LoginStartupSettings{}, nil
	}
	if err != nil {
		return LoginStartupSettings{}, fmt.Errorf("open Windows startup settings: %w", err)
	}
	defer key.Close()
	command, _, err := key.GetStringValue(loginStartupName)
	if errors.Is(err, registry.ErrNotExist) {
		return LoginStartupSettings{}, nil
	}
	if err != nil {
		return LoginStartupSettings{}, fmt.Errorf("read uniTerm startup entry: %w", err)
	}
	return LoginStartupSettings{
		Enabled:     strings.TrimSpace(command) != "",
		StartInTray: strings.HasSuffix(command, " --tray"),
	}, nil
}

func writeLoginStartup(root registry.Key, keyPath, executable string, enabled, startInTray bool) error {
	if !enabled {
		key, err := registry.OpenKey(root, keyPath, registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("open Windows startup settings: %w", err)
		}
		defer key.Close()
		if err := key.DeleteValue(loginStartupName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("remove uniTerm startup entry: %w", err)
		}
		return nil
	}

	key, _, err := registry.CreateKey(root, keyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Windows startup settings: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(loginStartupName, loginStartupCommand(executable, startInTray)); err != nil {
		return fmt.Errorf("write uniTerm startup entry: %w", err)
	}
	return nil
}

func loginStartupCommand(executable string, startInTray bool) string {
	command := syscall.EscapeArg(executable)
	if startInTray {
		command += " --tray"
	}
	return command
}
