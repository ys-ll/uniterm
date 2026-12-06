package session

import (
	"strings"
	"testing"
)

func TestParseTmuxListOutput(t *testing.T) {
	out := "main\t3\t1\t1700000000\nwork stuff\t1\t0\t1700000123\n\nbad-line\nx\tnotint\t0\t0\n"
	sessions := ParseTmuxListOutput(out)
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d: %+v", len(sessions), sessions)
	}
	first := sessions[0]
	if first.Name != "main" || first.Windows != 3 || first.Attached != 1 || first.Created != 1700000000 {
		t.Fatalf("unexpected first session: %+v", first)
	}
	if sessions[1].Name != "work stuff" || sessions[1].Attached != 0 {
		t.Fatalf("unexpected second session: %+v", sessions[1])
	}
}

func TestParseTmuxListOutputEmpty(t *testing.T) {
	if got := ParseTmuxListOutput(""); got != nil {
		t.Fatalf("expected nil for empty output, got %+v", got)
	}
	if got := ParseTmuxListOutput("\n"); got != nil {
		t.Fatalf("expected nil for blank output, got %+v", got)
	}
}

func TestTmuxSessionNameValid(t *testing.T) {
	for _, ok := range []string{"main", "work-stuff", "a"} {
		if !TmuxSessionNameValid(ok) {
			t.Errorf("expected %q valid", ok)
		}
	}
	for _, bad := range []string{"", "with:colon", "with.dot", "with space is fine but: no"} {
		if bad == "with space is fine but: no" {
			continue // covered by the colon case
		}
		if TmuxSessionNameValid(bad) {
			t.Errorf("expected %q invalid", bad)
		}
	}
}

func TestBuildTmuxCommandsEscapeNames(t *testing.T) {
	if got := BuildTmuxNewSessionCommand("it's", "vim 'file'"); !strings.Contains(got, `'it'\''s'`) || !strings.Contains(got, `'vim '\''file'\'''`) {
		t.Fatalf("new-session command not escaped: %s", got)
	}
	if got := BuildTmuxKillSessionCommand("a b"); !strings.Contains(got, `'a b'`) {
		t.Fatalf("kill command not quoted: %s", got)
	}
	if got := BuildTmuxRenameSessionCommand("old", "new'x"); !strings.Contains(got, `'old'`) || !strings.Contains(got, `'new'\''x'`) {
		t.Fatalf("rename command not escaped: %s", got)
	}
}

func TestBuildTmuxListCommandSwallowsNoServerError(t *testing.T) {
	cmd := BuildTmuxListCommand()
	if !strings.Contains(cmd, "|| true") || !strings.Contains(cmd, "session_name") {
		t.Fatalf("unexpected list command: %s", cmd)
	}
	// The separator must be a real tab — tmux does not expand \t escapes in
	// format strings (literal backslash-t comes out), which parses as no rows.
	if !strings.ContainsRune(cmd, '\t') {
		t.Fatalf("list command has no real tab separator: %q", cmd)
	}
}

func TestBuildTmuxAttachScript(t *testing.T) {
	if got := BuildTmuxAttachScript("main"); got != `tmux attach -t 'main'` {
		t.Fatalf("unexpected attach script: %s", got)
	}
	if got := BuildTmuxAttachScript("it's"); got != `tmux attach -t 'it'\''s'` {
		t.Fatalf("attach script not escaped: %s", got)
	}
}

// Compile-time interface assertion: the session type the tmux bindings
// primarily target must satisfy OneShotCommandRunner.
var _ OneShotCommandRunner = (*SSHSession)(nil)

func TestParseTmuxKeyBindings(t *testing.T) {
	// tmux ≥2.9 format with flags, note and table.
	out := "bind-key -r -T prefix C-n next-window\n" +
		"bind-key -T prefix C-b send-prefix\n" +
		"bind-key -T prefix C-] kill-pane\n" +
		"bind-key -N note text here -T prefix M-1 select-layout even-horizontal\n" +
		"garbage line\n"
	keys := ParseTmuxKeyBindings(out)
	if len(keys) != 4 {
		t.Fatalf("expected 4 bindings, got %d: %+v", len(keys), keys)
	}
	if keys[0].Key != "C-n" || keys[0].Command != "next-window" || keys[0].Table != "prefix" {
		t.Fatalf("unexpected binding 0: %+v", keys[0])
	}
	if keys[2].Key != "C-]" || keys[2].Command != "kill-pane" {
		t.Fatalf("unexpected binding 2: %+v", keys[2])
	}
	if keys[3].Key != "M-1" || keys[3].Command != "select-layout even-horizontal" {
		t.Fatalf("unexpected binding 3: %+v", keys[3])
	}
	// Legacy format (tmux <2.9): no -T, prefix implied.
	legacy := ParseTmuxKeyBindings("bind-key -r C-c next-window\n")
	if len(legacy) != 1 || legacy[0].Table != "prefix" || legacy[0].Key != "C-c" {
		t.Fatalf("unexpected legacy binding: %+v", legacy)
	}
	// tmux ≥3.4 escapes special characters in key names.
	escaped := ParseTmuxKeyBindings("bind-key -T prefix \\\" split-window\n" +
		"bind-key -T prefix \\# command-prompt\n" +
		"bind-key -T prefix C-\\\\ next-window\n")
	if len(escaped) != 3 {
		t.Fatalf("expected 3 escaped bindings, got %d: %+v", len(escaped), escaped)
	}
	if escaped[0].Key != "\"" {
		t.Fatalf("expected unescaped quote key, got %q", escaped[0].Key)
	}
	if escaped[1].Key != "#" {
		t.Fatalf("expected unescaped hash key, got %q", escaped[1].Key)
	}
	if escaped[2].Key != "C-\\" {
		t.Fatalf("expected C-\\ key, got %q", escaped[2].Key)
	}
	if _, ok := DecodeTmuxKey(escaped[0].Key); !ok {
		t.Fatalf("unescaped quote key should decode")
	}
}

func TestDecodeTmuxKey(t *testing.T) {
	cases := map[string][]byte{
		"C-b":     {0x02},
		"C-A":     {0x01},
		"C-Space": {0x00},
		"C-[":     {0x1b},
		"C-?":     {0x7f},
		"M-1":     {0x1b, '1'},
		"M-C-b":   {0x1b, 0x02},
		"Enter":   {'\r'},
		"Tab":     {'\t'},
		"BSpace":  {0x7f},
		"Space":   {' '},
		"Up":      {'\x1b', '[', 'A'},
		"F5":      {'\x1b', '[', '1', '5', '~'},
		"a":       {'a'},
		"1":       {'1'},
	}
	for name, want := range cases {
		got, ok := DecodeTmuxKey(name)
		if !ok || string(got) != string(want) {
			t.Errorf("DecodeTmuxKey(%q) = %v, %v; want %v", name, got, ok, want)
		}
	}
	for _, bad := range []string{"", "F13", "WheelUp", "ab"} {
		if _, ok := DecodeTmuxKey(bad); ok {
			t.Errorf("DecodeTmuxKey(%q) unexpectedly succeeded", bad)
		}
	}
}
