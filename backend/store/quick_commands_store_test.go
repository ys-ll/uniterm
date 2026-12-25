package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestQuickCommandsStoreSyncRoundTrip pins the sync exchange contract for
// quickCommands.json, including the Version backfill ImportPlain applies.
func TestQuickCommandsStoreSyncRoundTrip(t *testing.T) {
	a := NewQuickCommandsStore(t.TempDir())
	seed := QuickCommandData{
		Version:  1,
		Groups:   []QuickCommandGroup{{ID: "qg1", Name: "g", SortOrder: 1}},
		Commands: []QuickCommand{{ID: "q1", Name: "n", Command: "ls -la", GroupID: "qg1"}},
	}
	if err := a.Save(seed); err != nil {
		t.Fatalf("Save: %v", err)
	}
	plain, err := a.ExportPlain()
	if err != nil {
		t.Fatalf("ExportPlain: %v", err)
	}
	b := NewQuickCommandsStore(t.TempDir())
	if err := b.ImportPlain(plain); err != nil {
		t.Fatalf("ImportPlain: %v", err)
	}
	got, err := b.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
		if len(got.Groups) != 1 || len(got.Commands) != 1 || got.Commands[0].Command != "ls -la" {
		t.Fatalf("quick commands lost: %+v", got)
	}
}

func TestQuickCommandCursorPosJSON(t *testing.T) {
	zero := 0
	mid := 4
	legacy, err := json.Marshal(QuickCommand{ID: "q1", Command: "ssh host"})
	if err != nil {
		t.Fatalf("Marshal legacy: %v", err)
	}
	if strings.Contains(string(legacy), "cursorPos") {
		t.Fatalf("unset CursorPos must be omitted: %s", legacy)
	}
	for _, tc := range []struct {
		name string
		pos  *int
		want int
	}{
		{"start", &zero, 0},
		{"middle", &mid, 4},
	} {
		blob, err := json.Marshal(QuickCommand{ID: "q", Command: "kubectl -n ns get pods", CursorPos: tc.pos})
		if err != nil {
			t.Fatalf("%s: Marshal: %v", tc.name, err)
		}
		var got QuickCommand
		if err := json.Unmarshal(blob, &got); err != nil {
			t.Fatalf("%s: Unmarshal: %v", tc.name, err)
		}
		if got.CursorPos == nil || *got.CursorPos != tc.want {
			t.Fatalf("%s: CursorPos = %v, want %d", tc.name, got.CursorPos, tc.want)
		}
	}
}
