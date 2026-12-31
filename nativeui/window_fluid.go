//go:build fluidui && !server && !android

package nativeui

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"
	desktopapp "github.com/ys-ll/uniterm/nativeui/app"
	"github.com/ys-ll/uniterm/nativeui/services"
)

type Host = services.Host

var ConfigureResources = desktopapp.ConfigureResources

func NewWindow(w3app *application.App, app *Host, o WindowOptions) *application.WebviewWindow {
	// On macOS, use native titled window with MacTitleBarHiddenInset so AppKit
	// preserves native rounded corners, window shadow, and real traffic lights
	// inside our 42px full-size header; on Windows/Linux use frameless.
	frameless := !o.SystemTitleBar
	var macOpts application.MacWindow
	if runtime.GOOS == "darwin" && !o.SystemTitleBar {
		frameless = false
		macOpts = application.MacWindow{
			TitleBar:   application.MacTitleBarHiddenInset,
			CornerType: application.MacWindowCornerTypeRounded,
		}
	}

	title := "uniTerm"
	if app.Preview {
		title += " · FluidUI Preview"
	}
	return w3app.Window.NewFluidUIWindow(application.FluidUIWindowOptions{
		Title:            title,
		Width:            o.Width,
		Height:           o.Height,
		X:                o.X,
		Y:                o.Y,
		InitialPosition:  o.Position,
		StartState:       o.State,
		MinWidth:         500,
		MinHeight:        450,
		Hidden:           o.Hidden,
		Frameless:        frameless,
		BackgroundColour: o.Background,
		EnableFileDrop:   true,
		Mac:              macOpts,
		Content:          window.Retained(desktopapp.Content(w3app, app, o.Settings, frameless, o.SystemTitleBar)),
	})
}
