package copilot

import (
	"encoding/json"
	"testing"
)

func TestSummarizeModelsKeepsSelectableDisplayMetadata(t *testing.T) {
	models := []any{
		map[string]any{"id": "gpt-4.1", "name": "GPT-4.1"},
		map[string]any{"id": "", "name": "Missing ID"},
		map[string]any{"id": "claude-sonnet", "name": ""},
	}
	got := SummarizeModels(models)
	if len(got) != 2 || got[0].ID != "gpt-4.1" || got[0].Name != "GPT-4.1" || got[1].ID != "claude-sonnet" || got[1].Name != "claude-sonnet" {
		t.Fatalf("SummarizeModels() = %#v", got)
	}
}

func TestBuildAnthropicResponseKeepsTextAndToolCalls(t *testing.T) {
	response, err := BuildAnthropicResponse("msg-1", "Checking now.", []ToolCall{{
		ID: "call-1", Name: "execute_command", Input: map[string]any{"command": "pwd"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		ID         string           `json:"id"`
		Role       string           `json:"role"`
		StopReason string           `json:"stop_reason"`
		Content    []map[string]any `json:"content"`
	}
	if err := json.Unmarshal([]byte(response), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "msg-1" || got.Role != "assistant" || got.StopReason != "tool_use" || len(got.Content) != 2 {
		t.Fatalf("response = %#v", got)
	}
	if got.Content[0]["text"] != "Checking now." || got.Content[1]["type"] != "tool_use" || got.Content[1]["id"] != "call-1" {
		t.Fatalf("content = %#v", got.Content)
	}
}
