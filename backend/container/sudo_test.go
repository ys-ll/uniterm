package container

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestJoinSSHCommandWithSudo(t *testing.T) {
	got := joinSSHCommandWithSudo([]string{"docker", "ps", "-a"}, true)
	want := `PATH=$PATH:/usr/local/bin:/usr/local/sbin:/opt/bin sudo -n env PATH="$PATH:/usr/local/bin:/usr/local/sbin:/opt/bin" docker ps -a`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	plain := joinSSHCommand([]string{"docker", "ps"})
	if plain != "PATH=$PATH:/usr/local/bin:/usr/local/sbin:/opt/bin docker ps" {
		t.Fatalf("plain command = %q", plain)
	}
	r := &SSHRunner{mode: RunModeSudo}
	wantPS := `PATH=$PATH:/usr/local/bin:/usr/local/sbin:/opt/bin sudo -n env PATH="$PATH:/usr/local/bin:/usr/local/sbin:/opt/bin" docker ps`
	if r.command([]string{"docker", "ps"}) != wantPS {
		t.Fatalf("runner command = %q", r.command([]string{"docker", "ps"}))
	}
}

func TestAnnotateRuntimeError(t *testing.T) {
	raw := "permission denied while trying to connect to the docker API at unix:///var/run/docker.sock"
	got := annotateRuntimeError(raw)
	if !strings.Contains(got, raw) || !strings.Contains(got, "docker group") || !strings.Contains(got, "run mode") {
		t.Fatalf("annotated error = %q", got)
	}
	if annotateRuntimeError("boom") != "boom" {
		t.Fatal("unrelated error must not be annotated")
	}
}

func TestSudoFailureMessage(t *testing.T) {
	cases := []struct {
		err  string
		want string
	}{
		{"sudo: a password is required", "passwordless sudo"},
		{"sudo: a terminal is required to read the password", "passwordless sudo"},
		{"sh: 1: sudo: not found", "sudo is not available"},
		{"exec: \"sudo\": executable file not found in $PATH", "sudo is not available"},
		{"some other error", ""},
	}
	for _, tc := range cases {
		got := sudoFailureMessage(errors.New(tc.err))
		if tc.want == "" {
			if got != "" {
				t.Fatalf("%q mapped to %q", tc.err, got)
			}
			continue
		}
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%q mapped to %q, want %q", tc.err, got, tc.want)
		}
	}
	if sudoFailureMessage(nil) != "" {
		t.Fatal("nil error must map to empty")
	}
}

func TestLocalPrepareArgvShellUnaffectedBySudo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix shell only")
	}
	r := NewLocalRunnerWithMode(RunModeSudo)
	got, err := r.prepareArgv([]string{"sh", "-c", "command -v docker"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "sh" {
		t.Fatalf("shell argv rewritten: %q", got)
	}
}

func TestParseRunMode(t *testing.T) {
	for raw, want := range map[string]RunMode{"": RunModeUser, "user": RunModeUser, "sudo": RunModeSudo} {
		got, err := ParseRunMode(raw)
		if err != nil || got != want {
			t.Fatalf("ParseRunMode(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := ParseRunMode("bogus"); err == nil {
		t.Fatal("unknown run mode must be rejected")
	}
	if !RunModeSudo.UsesSudo() || RunModeUser.UsesSudo() {
		t.Fatal("UsesSudo mismatch")
	}
}
