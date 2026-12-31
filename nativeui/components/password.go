//go:build fluidui && !server && !android

package components

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func PasswordInput(id string, p *fluidui.Property[string]) fluidui.Element {
	e := fluidui.Input().ID(id).BindValue(p)
	e.Widget.Password = true
	return e
}
