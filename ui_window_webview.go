package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/store"
)

func createVueWindow(
	w3app *application.App,
	app *App,
	savedSettings store.AppSettings,
	winW, winH, savedX, savedY int,
	startPos application.WindowStartPosition,
	startState application.WindowState,
	startHidden, systemTitleBar bool,
) *application.WebviewWindow {
	return w3app.Window.NewWithOptions(additionalWindowOptions(application.WebviewWindowOptions{
		Title:                  "uniTerm",
		Width:                  winW,
		Height:                 winH,
		X:                      savedX,
		Y:                      savedY,
		InitialPosition:        startPos,
		StartState:             startState,
		MinWidth:               500,
		MinHeight:              450,
		Hidden:                 startHidden,
		Frameless:              !systemTitleBar,
		BackgroundColour:       windowBackgroundColour(savedSettings.Theme),
		EnableFileDrop:         true,
		OpenInspectorOnStartup: true,
	}))
}
