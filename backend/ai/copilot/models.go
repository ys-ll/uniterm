package copilot

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ModelSummary is a selectable model exposed by the authenticated Copilot
// account. Provider/account credentials are never included.
type ModelSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// gatewayModel mirrors one entry of the Copilot gateway's /models catalog.
type gatewayModel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"model_picker_category"`
	Policy   *struct {
		State string `json:"state"`
	} `json:"policy"`
	Endpoints []string `json:"supported_endpoints"`
}

// SummarizeModels converts the gateway's /models catalog to uniTerm's model
// picker entries. Only models the account is entitled to (policy enabled) and
// reachable through /chat/completions are listed. The gateway's virtual
// "auto" entry is excluded: /chat/completions rejects it outright, unlike the
// retired CLI runtime which resolved it client-side.
func SummarizeModels(body []byte) ([]ModelSummary, error) {
	var catalog struct {
		Data []gatewayModel `json:"data"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil {
		return nil, fmt.Errorf("decode Copilot models: %w", err)
	}
	result := make([]ModelSummary, 0, len(catalog.Data))
	for _, model := range catalog.Data {
		if strings.TrimSpace(model.ID) == "" || model.ID == "auto" {
			continue
		}
		if model.Policy != nil && model.Policy.State != "" && model.Policy.State != "enabled" {
			continue
		}
		if !supportsChatCompletions(model.Endpoints) {
			continue
		}
		name := strings.TrimSpace(model.Name)
		if name == "" {
			name = model.ID
		}
		result = append(result, ModelSummary{ID: model.ID, Name: name})
	}
	return result, nil
}

// supportsChatCompletions reports whether the catalog entry is reachable via
// /chat/completions. Entries without an explicit endpoint list (older catalog
// models such as gpt-4o-mini) are assumed usable.
func supportsChatCompletions(endpoints []string) bool {
	if len(endpoints) == 0 {
		return true
	}
	for _, endpoint := range endpoints {
		if strings.HasPrefix(endpoint, "/chat/completions") {
			return true
		}
	}
	return false
}

// Usage stores normalized token usage captured from Copilot's OpenAI-compatible
// streaming response when provided by the gateway.
type Usage struct {
	InputTokens     int `json:"inputTokens"`
	OutputTokens    int `json:"outputTokens"`
	CacheReadTokens int `json:"cacheReadTokens,omitempty"`
	ReasoningTokens int `json:"reasoningTokens,omitempty"`
	TotalTokens     int `json:"totalTokens"`
}

// BuildAnthropicResponse adapts the gateway result to uniTerm's existing
// Anthropic Messages response contract. No synthetic token counts or
// credentials are included in the response.
func BuildAnthropicResponse(messageID, text string, calls []ToolCall) (string, error) {
	return BuildAnthropicResponseWithUsage(messageID, text, calls, nil)
}

// BuildAnthropicResponseWithUsage adapts the gateway result plus optional
// real usage metadata reported by Copilot to uniTerm's response contract.
func BuildAnthropicResponseWithUsage(messageID, text string, calls []ToolCall, usage *Usage) (string, error) {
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
	if usage != nil && (usage.InputTokens > 0 || usage.OutputTokens > 0 || usage.TotalTokens > 0) {
		response["usage"] = usage
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return "", fmt.Errorf("encode Copilot response: %w", err)
	}
	return string(encoded), nil
}
