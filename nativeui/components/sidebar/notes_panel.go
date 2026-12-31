//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/store"
)

func (n *Panels) BuildNotesPanel() fluidui.Element {
	p := n.Palette
	data, err := n.App.LoadNotes()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	activeIdx := 0
	if n.ActiveNoteID != "" {
		for i, nt := range data.Notes {
			if nt.ID == n.ActiveNoteID {
				activeIdx = i
				break
			}
		}
	}
	var curID, curTitle, curContent string
	if len(data.Notes) > 0 {
		curID = data.Notes[activeIdx].ID
		curTitle = data.Notes[activeIdx].Title
		curContent = data.Notes[activeIdx].Content
		n.ActiveNoteID = curID
	}

	var noteOpts []fluidui.SelectOption
	for _, nt := range data.Notes {
		lbl := nt.Title
		if lbl == "" {
			lbl = "Untitled"
		}
		noteOpts = append(noteOpts, fluidui.SelectOption{Value: nt.ID, Label: lbl})
	}

	topControls := []fluidui.Element{}
	if len(noteOpts) > 0 {
		topControls = append(topControls, fluidui.NewSelect(fluidui.SelectProps{
			Value:   curID,
			Options: noteOpts,
			OnChange: func(v string) {
				n.ActiveNoteID = v
				n.RenderSidebar()
			},
		}).ID("notes-selector").Grow(1).Height(fluidui.Px(28)))
	} else {
		topControls = append(topControls, fluidui.Text(n.T("notes.notesTab")).FontSize(12).Color(p.TextSecondary).Grow(1))
	}
	topControls = append(topControls,
		n.Metrics().IconButton("notes-add-btn", lucide.Plus, 14, 24, p.TextSecondary, func() {
			go func() {
				n.StoreWrite.Lock()
				defer n.StoreWrite.Unlock()
				d, _ := n.App.LoadNotes()
				newID := uuid.NewString()
				d.Notes = append([]store.Note{{ID: newID, Title: fmt.Sprintf("Note %d", len(d.Notes)+1), Content: ""}}, d.Notes...)
				if err := n.App.SaveNotes(d); err != nil {
					n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
					return
				}
				n.Post(func() {
					n.ActiveNoteID = newID
					n.RenderSidebar()
				})
			}()
		}),
	)
	if curID != "" {
		delID, delTitle := curID, curTitle
		topControls = append(topControls, n.Metrics().IconButton("notes-del-btn", lucide.Trash, 13, 24, p.Error, func() {
			n.ConfirmAction(n.T("common.delete"), delTitle, func() {
				go func() {
					n.StoreWrite.Lock()
					defer n.StoreWrite.Unlock()
					d, err := n.App.LoadNotes()
					if err != nil {
						return
					}
					var kept []store.Note
					for _, x := range d.Notes {
						if x.ID != delID {
							kept = append(kept, x)
						}
					}
					d.Notes = kept
					_ = n.App.SaveNotes(d)
					n.Post(func() {
						n.ActiveNoteID = ""
						n.RenderSidebar()
					})
				}()
			})
		}))
	}

	titleProp := fluidui.NewProperty(curTitle)
	noteProp := fluidui.NewProperty(curContent)
	return fluidui.FlexColumn(
		fluidui.FlexRow(topControls...).Gap(4).Align(fluidui.AlignCenter).NoShrink(),
		fluidui.Input().ID("notes-title-input").BindValue(titleProp).Placeholder("Title").Height(fluidui.Px(28)).NoShrink(),
		fluidui.Textarea().ID("notes-area").BindValue(noteProp).Placeholder(n.T("notes.notesTab")).Grow(1).Fill(),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				ttl := strings.TrimSpace(titleProp.Get())
				if ttl == "" {
					ttl = "Notes"
				}
				txt := noteProp.Get()
				targetID := curID
				go func() {
					n.StoreWrite.Lock()
					defer n.StoreWrite.Unlock()
					d, err := n.App.LoadNotes()
					if err != nil {
						n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						return
					}
					found := false
					for i := range d.Notes {
						if d.Notes[i].ID == targetID {
							d.Notes[i].Title = ttl
							d.Notes[i].Content = txt
							found = true
							break
						}
					}
					if !found {
						newID := uuid.NewString()
						d.Notes = append(d.Notes, store.Note{ID: newID, Title: ttl, Content: txt})
						targetID = newID
					}
					if err := n.App.SaveNotes(d); err != nil {
						n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						return
					}
					n.Toast(n.T("common.save"), "", fluidui.Default)
					n.Post(func() {
						n.ActiveNoteID = targetID
						n.RenderSidebar()
					})
				}()
			},
		}).ID("notes-save-btn").Height(fluidui.Px(28)),
	).Gap(6).Padding(8).Grow(1).Fill().Background(fluidui.Solid(p.BgTitlebar))
}
