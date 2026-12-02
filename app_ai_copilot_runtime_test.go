package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	backendCopilot "github.com/ys-ll/uniterm/backend/copilot"
)

func TestCopilotRuntimeSmoke(t *testing.T) {
	if os.Getenv("COPILOT_RUNTIME_SMOKE_CHILD") == "1" {
		manager := backendCopilot.NewManager(nil)
		defer func() {
			if err := manager.Close(); err != nil {
				t.Errorf("stop Copilot runtime: %v", err)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := manager.Accounts(ctx); err != nil {
			t.Fatalf("start embedded Copilot runtime and list empty-profile accounts: %v", err)
		}
		return
	}
	if os.Getenv("COPILOT_RUNTIME_SMOKE") != "1" {
		t.Skip("set COPILOT_RUNTIME_SMOKE=1 to exercise the embedded runtime")
	}

	home, err := os.MkdirTemp("", "uniterm-copilot-smoke-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.RemoveAll(home); err != nil {
			t.Errorf("remove temporary Copilot profile: %v", err)
		}
	}()

	cmd := exec.Command(os.Args[0], "-test.run=^TestCopilotRuntimeSmoke$")
	cmd.Env = filteredCopilotSmokeEnv(os.Environ())
	cmd.Env = append(cmd.Env,
		"COPILOT_RUNTIME_SMOKE_CHILD=1",
		"COPILOT_HOME="+home,
		"COPILOT_CLI_PATH=",
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("embedded Copilot runtime smoke failed: %v\n%s", err, output)
	}
}

func filteredCopilotSmokeEnv(env []string) []string {
	filtered := make([]string, 0, len(env))
	for _, item := range env {
		if strings.HasPrefix(item, "COPILOT_HOME=") || strings.HasPrefix(item, "COPILOT_CLI_PATH=") || strings.HasPrefix(item, "COPILOT_RUNTIME_SMOKE=") || strings.HasPrefix(item, "COPILOT_RUNTIME_SMOKE_CHILD=") {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}
