package copilot

import (
	"strings"
	"testing"
)

func TestConvertMessagesSystemAndUser(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": "hello"},
	}
	converted, err := convertMessages(messages, "be brief")
	if err != nil {
		t.Fatalf("convertMessages failed: %v", err)
	}
	if len(converted) != 2 {
		t.Fatalf("expected system+user, got %d", len(converted))
	}
	if converted[0]["role"] != "system" || converted[0]["content"] != "be brief" {
		t.Fatalf("unexpected system entry: %+v", converted[0])
	}
	if converted[1]["role"] != "user" || converted[1]["content"] != "hello" {
		t.Fatalf("unexpected user entry: %+v", converted[1])
	}
}

func TestConvertMessagesToolUseAndResult(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": "run it"},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "text", "text": "calling"},
			map[string]any{"type": "tool_use", "id": "t1", "name": "run", "input": map[string]any{"cmd": "ls"}},
		}},
		map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": "t1", "content": "out"},
		}},
	}
	converted, err := convertMessages(messages, "")
	if err != nil {
		t.Fatalf("convertMessages failed: %v", err)
	}
	if len(converted) != 3 {
		t.Fatalf("expected user+assistant+tool, got %d", len(converted))
	}
	if converted[2]["role"] != "tool" || converted[2]["tool_call_id"] != "t1" {
		t.Fatalf("unexpected tool entry: %+v", converted[2])
	}
	assistant := converted[1]
	calls, ok := assistant["tool_calls"].([]map[string]any)
	if !ok || len(calls) != 1 {
		t.Fatalf("expected one tool call: %+v", assistant)
	}
	if !strings.Contains(calls[0]["function"].(map[string]any)["arguments"].(string), "ls") {
		t.Fatalf("arguments not preserved: %+v", calls[0])
	}
}

func TestConvertMessagesRejectsImageBlocks(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "image"},
		}},
	}
	if _, err := convertMessages(messages, ""); err == nil {
		t.Fatal("expected image rejection")
	}
}

func TestConvertToolsSkipsIncompleteDefinitions(t *testing.T) {
	if _, err := convertTools([]any{
		map[string]any{"name": "ok", "input_schema": map[string]any{"type": "object"}},
		map[string]any{"name": "no-schema"},
		"junk",
	}); err != nil {
		t.Fatalf("convertTools failed: %v", err)
	}
}
