package copilot

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

// ModelSummary is a selectable model exposed by the session's authenticated
// Copilot account. Provider/account credentials are never included.
type ModelSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SummarizeModels converts the SDK's neutral catalog entries to a small,
// stable projection suitable for uniTerm's model picker.
func SummarizeModels(models []any) []ModelSummary {
	result := make([]ModelSummary, 0, len(models))
	for _, raw := range models {
		var item ModelSummary
		switch value := raw.(type) {
		case rpc.Model:
			item = ModelSummary{ID: value.ID, Name: value.Name}
		case *rpc.Model:
			if value != nil {
				item = ModelSummary{ID: value.ID, Name: value.Name}
			}
		case map[string]any:
			item.ID, _ = value["id"].(string)
			item.Name, _ = value["name"].(string)
		default:
			encoded, err := json.Marshal(raw)
			if err != nil {
				continue
			}
			var decoded rpc.Model
			if json.Unmarshal(encoded, &decoded) == nil {
				item = ModelSummary{ID: decoded.ID, Name: decoded.Name}
			}
		}
		item.ID = strings.TrimSpace(item.ID)
		if item.ID == "" {
			continue
		}
		if strings.TrimSpace(item.Name) == "" {
			item.Name = item.ID
		}
		result = append(result, item)
	}
	return result
}

// BuildAnthropicResponse adapts the SDK result to uniTerm's existing Anthropic
// Messages response contract. No synthetic token counts or credentials are
// included in the response.
func BuildAnthropicResponse(messageID, text string, calls []ToolCall) (string, error) {
	content := make([]map[string]any, 0, len(calls)+1)
	if text != "" {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	for _, call := range calls {
		if call.ID == "" || call.Name == "" {
			return "", fmt.Errorf("Copilot returned a tool call without an ID or name")
		}
		input := call.Input
		if input == nil {
			input = map[string]any{}
		}
		content = append(content, map[string]any{
			"type":  "tool_use",
			"id":    call.ID,
			"name":  call.Name,
			"input": input,
		})
	}
	stopReason := "end_turn"
	if len(calls) > 0 {
		stopReason = "tool_use"
	}
	response := map[string]any{
		"id":            messageID,
		"type":          "message",
		"role":          "assistant",
		"content":       content,
		"stop_reason":   stopReason,
		"stop_sequence": nil,
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return "", fmt.Errorf("encode Copilot response: %w", err)
	}
	return string(encoded), nil
}
