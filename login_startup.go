package main

import "errors"

type LoginStartupSettings struct {
	Enabled     bool `json:"enabled"`
	StartInTray bool `json:"startInTray"`
}

var errLoginStartupUnavailable = errors.New("login startup is only available in the Windows desktop app")
