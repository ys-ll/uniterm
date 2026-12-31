package nativeui

import "github.com/wailsapp/wails/v3/pkg/application"

func NewWebview(w3app *application.App, o WindowOptions) *application.WebviewWindow {
	return w3app.Window.NewWithOptions(o.Configure(application.WebviewWindowOptions{
		Title:                  "uniTerm",
		Width:                  o.Width,
		Height:                 o.Height,
		X:                      o.X,
		Y:                      o.Y,
		InitialPosition:        o.Position,
		StartState:             o.State,
		MinWidth:               500,
		MinHeight:              450,
		Hidden:                 o.Hidden,
		Frameless:              !o.SystemTitleBar,
		BackgroundColour:       o.Background,
		EnableFileDrop:         true,
		OpenInspectorOnStartup: true,
	}))
}
