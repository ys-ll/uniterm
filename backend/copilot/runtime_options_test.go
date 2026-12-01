package copilot

import (
	"testing"

	sdk "github.com/microsoft/copilot-sdk/go/v2"
)

func TestCopilotClientOptionsKeepKeychainEnabled(t *testing.T) {
	options := copilotClientOptions("C:/Users/test/.copilot")
	if options.Mode != sdk.ModeCodingAgent {
		t.Fatalf("Copilot runtime mode = %q, want %q so SDK does not disable OS keychain storage", options.Mode, sdk.ModeCodingAgent)
	}
}
