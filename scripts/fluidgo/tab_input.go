package main

// Wails v3.2 polls the middle button but sends only primary and secondary
// presses to widgets. Its scroll areas also keep the physical wheel axis.
// Route these gestures on the tab strip in the disposable desktop build.
func adaptTabInput(local string) error {
	return applyAdaptations(local, []sourceEdit{
		{"pkg/fluidui/ui.go", [][2]string{
			{"type UI struct {", "type UI struct {\n unitermMiddleTab *Widget"},
		}, tabInputMethods},
		{"internal/fluidui/stage/stage.go", [][2]string{
			{"g.UI.ReportsSecondaryRelease = true", `g.UI.ReportsSecondaryRelease = true
			if real && inpututil.IsMouseButtonJustPressed(gpu.MouseButtonMiddle) {
				g.UI.UniTermMiddleButton(float64(x),float64(y),true)
				inputChanged = true
			}
			if real && inpututil.IsMouseButtonJustReleased(gpu.MouseButtonMiddle) {
				g.UI.UniTermMiddleButton(float64(x),float64(y),false)
				inputChanged = true
			}`},
		}, ""},
		{"pkg/fluidui/scroll_input.go", [][2]string{
			{"handled := ui.handleScroll(in)", `if in.DeltaX==0 && in.DeltaY!=0 && ui.unitermTabParent(in.X,in.Y,"header-tab-viewport")!=nil {
				in.DeltaX,in.DeltaY=in.DeltaY,0
			}
			handled := ui.handleScroll(in)`},
		}, ""},
	})
}

const tabInputMethods = `
func (ui *UI) unitermTabParent(x,y float64,id string)*Widget{
	if ui.selectMenu!=nil {return nil}
	v:=ui.byID["header-tab-viewport"]
	if v==nil || !ui.containsPoint(v,x,y) || !ui.available(v) { return nil }
	for w:=ui.hit(x,y);w!=nil;w=ui.byID[w.Parent]{
		if id!="" && w.ID==id || id=="" && w.DragType=="uniterm-tab" {return w}
	}
	return nil
}

func (ui *UI) UniTermMiddleButton(x,y float64,down bool){
	w:=ui.unitermTabParent(x,y,"")
	if down {ui.unitermMiddleTab=w;return}
	pressed:=ui.unitermMiddleTab
	ui.unitermMiddleTab=nil
	if pressed!=nil && w==pressed && ui.available(w) {ui.emit(w,"uniterm-middle-click",nil)}
}
`
