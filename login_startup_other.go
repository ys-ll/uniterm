//go:build !windows

package main

func (a *App) GetLoginStartup() (LoginStartupSettings, error) {
	return LoginStartupSettings{}, errLoginStartupUnavailable
}

func (a *App) SetLoginStartup(enabled, startInTray bool) error {
	return errLoginStartupUnavailable
}
