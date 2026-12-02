package copilot

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	copilotSDK "github.com/microsoft/copilot-sdk/go/v2"
)

func TestBuildPromptPreservesConversationAndToolResults(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": "Find the current branch."},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "text", "text": "I will check."},
			map[string]any{"type": "tool_use", "id": "call-1", "name": "execute_command", "input": map[string]any{"command": "git branch --show-current"}},
		}},
		map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": "call-1", "content": "main"},
		}},
	}

	got, err := BuildPrompt(messages)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"User: Find the current branch.", "Assistant: I will check.", "execute_command", "git branch --show-current", "Tool result (call-1): main"} {
		if !strings.Contains(got, want) {
			t.Errorf("BuildPrompt() = %q, missing %q", got, want)
		}
	}
}

func TestBuildTerminalToolsReturnCapturedCallsWithoutRunningThem(t *testing.T) {
	var got []ToolCall
	definitions := []any{
		map[string]any{
			"name":        "execute_command",
			"description": "Run a command in uniTerm.",
			"input_schema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"command": map[string]any{"type": "string"}},
				"required":   []any{"command"},
			},
		},
	}

	tools := BuildTerminalTools(definitions, func(call ToolCall) { got = append(got, call) })
	if len(tools) != 1 {
		t.Fatalf("BuildTerminalTools() returned %d tools, want 1", len(tools))
	}
	tool := tools[0]
	if !tool.IsTerminal || !tool.SkipPermission {
		t.Fatalf("tool flags = IsTerminal:%v SkipPermission:%v", tool.IsTerminal, tool.SkipPermission)
	}
	if tool.Handler == nil {
		t.Fatal("terminal tool has no handler")
	}
	input := map[string]any{"command": "pwd"}
	if _, err := tool.Handler(copilotSDK.ToolInvocation{ToolCallID: "call-2", ToolName: tool.Name, Arguments: input}); err != nil {
		t.Fatalf("tool handler returned error: %v", err)
	}
	if len(got) != 1 || got[0].ID != "call-2" || got[0].Name != "execute_command" || !reflect.DeepEqual(got[0].Input, input) {
		t.Fatalf("captured tool call = %#v", got)
	}
}

func TestBuildPromptReportsMalformedToolInput(t *testing.T) {
	messages := []any{map[string]any{"role": "assistant", "content": []any{
		map[string]any{"type": "tool_use", "id": "call-1", "name": "run", "input": json.RawMessage("[")},
	}}}
	if _, err := BuildPrompt(messages); err == nil {
		t.Fatal("BuildPrompt() error = nil, want malformed tool input error")
	}
}
