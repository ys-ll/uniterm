// Package nativeui owns the desktop window and native view controllers.
package nativeui

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/store"
)

type WindowOptions struct {
	Settings               store.AppSettings
	Width, Height, X, Y    int
	Position               application.WindowStartPosition
	State                  application.WindowState
	Hidden, SystemTitleBar bool
	Background             application.RGBA
	Configure              func(application.WebviewWindowOptions) application.WebviewWindowOptions
}
