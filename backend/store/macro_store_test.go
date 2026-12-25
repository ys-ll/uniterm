package store

import "testing"

func TestMacroStoreLoadDefault(t *testing.T) {
	s := NewMacroStore(t.TempDir())
	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Version != 1 || got.Macros == nil || len(got.Macros) != 0 {
		t.Fatalf("unexpected default: %+v", got)
	}
}

func TestMacroStoreRoundTrip(t *testing.T) {
	s := NewMacroStore(t.TempDir())
	seed := MacroData{
		Version: 1,
		Macros: []Macro{{
			ID:   "m1",
			Name: "login",
			Steps: []MacroStep{
				{Type: "expect", Pattern: "login:", TimeoutMs: 5000},
				{Type: "text", Text: "admin\r"},
				{Type: "sleep", Ms: 300},
				{Type: "key", Key: "tab"},
			},
			Shortcut:  &MacroShortcut{Ctrl: true, Shift: true, Key: "m"},
			SortOrder: 2,
		}},
	}
	if err := s.Save(seed); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := NewMacroStore(s.configDir).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Macros) != 1 || got.Macros[0].Name != "login" || len(got.Macros[0].Steps) != 4 {
		t.Fatalf("macro lost: %+v", got)
	}
	sc := got.Macros[0].Shortcut
	if sc == nil || !sc.Ctrl || !sc.Shift || sc.Key != "m" {
		t.Fatalf("shortcut lost: %+v", sc)
	}
	if got.Macros[0].Steps[0].Pattern != "login:" || got.Macros[0].Steps[0].TimeoutMs != 5000 {
		t.Fatalf("expect step lost: %+v", got.Macros[0].Steps[0])
	}
}

// TestMacroStoreSyncRoundTrip pins the sync exchange contract for
// macros.json, including the Version/Macros backfill ImportPlain applies.
func TestMacroStoreSyncRoundTrip(t *testing.T) {
	a := NewMacroStore(t.TempDir())
	seed := MacroData{
		Version: 1,
		Macros: []Macro{{
			ID:        "m1",
			Name:      "login",
			Steps:     []MacroStep{{Type: "text", Text: "admin"}},
			Shortcut:  &MacroShortcut{Ctrl: true, Key: "m"},
			SortOrder: 1,
		}},
	}
	if err := a.Save(seed); err != nil {
		t.Fatalf("Save: %v", err)
	}
	plain, err := a.ExportPlain()
	if err != nil {
		t.Fatalf("ExportPlain: %v", err)
	}
	b := NewMacroStore(t.TempDir())
	if err := b.ImportPlain([]byte(`{"macros":[{"id":"m2","name":"n","steps":[{"type":"key","key":"enter"}]}]}`)); err != nil {
		t.Fatalf("ImportPlain: %v", err)
	}
	backfilled, err := b.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if backfilled.Version != 1 || len(backfilled.Macros) != 1 {
		t.Fatalf("backfill lost: %+v", backfilled)
	}
	c := NewMacroStore(t.TempDir())
	if err := c.ImportPlain(plain); err != nil {
		t.Fatalf("ImportPlain(plain): %v", err)
	}
	got, err := c.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Macros) != 1 || got.Macros[0].Name != "login" || got.Macros[0].Shortcut == nil || !got.Macros[0].Shortcut.Ctrl {
		t.Fatalf("macros lost: %+v", got)
	}
}
