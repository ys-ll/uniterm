package session

import (
	"fmt"
	"os"
	"testing"
)

// TestMain points HOME (and USERPROFILE on Windows) at a throwaway directory
// for the whole package. Many tests dial in-process SSH servers on random
// 127.0.0.1 ports; without this, each run appended their host keys to the
// developer's real ~/.uniterm/known_hosts. Tests that need a specific home
// still override it with t.Setenv.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "session-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "session tests: create temp home:", err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
