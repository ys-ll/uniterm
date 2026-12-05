package copilot

import (
	"encoding/json"
	"fmt"
	"strings"
)

// assistantBlocks flattens one assistant message payload into text plus
// tool_use calls, preserving block order for tool calls only.
func assistantBlocks(content any) (string, []map[string]any, error) {
	if content == nil {
		return "", nil, nil
	}
	if text, ok := content.(string); ok {
		return text, nil, nil
	}
	blocks, ok := content.([]any)
	if !ok {
		return "", nil, fmt.Errorf("unsupported content type %T", content)
	}
	var textParts []string
	var calls []map[string]any
	for _, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok {
			return "", nil, fmt.Errorf("invalid content block: expected object")
		}
		switch block["type"] {
		case "text":
			if text, ok := block["text"].(string); ok && text != "" {
				textParts = append(textParts, text)
			}
		case "tool_use":
			name, _ := block["name"].(string)
			id, _ := block["id"].(string)
			arguments, err := json.Marshal(block["input"])
			if err != nil {
				return "", nil, fmt.Errorf("encode tool input: %w", err)
			}
			calls = append(calls, map[string]any{
				"id":   id,
				"type": "function",
				"function": map[string]any{
					"name":      name,
					"arguments": string(arguments),
				},
			})
		}
	}
	return strings.Join(textParts, "\n"), calls, nil
}

// resultText flattens a tool_result content payload to text.
func resultText(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	if text, ok := value.(string); ok {
		return text, nil
	}
	blocks, ok := value.([]any)
	if !ok {
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", fmt.Errorf("encode tool result: %w", err)
		}
		return string(encoded), nil
	}
	var parts []string
	for _, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if block["type"] == "text" {
			if text, ok := block["text"].(string); ok {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "\n"), nil
}

// convertTools maps uniTerm's Anthropic-shaped tool definitions to OpenAI
// function tools. Definitions without a name or input schema are skipped.
func convertTools(definitions []any) ([]map[string]any, error) {
	tools := make([]map[string]any, 0, len(definitions))
	for _, raw := range definitions {
		definition, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := definition["name"].(string)
		if name == "" {
			continue
		}
		parameters, _ := definition["input_schema"].(map[string]any)
		if parameters == nil {
			continue
		}
		description, _ := definition["description"].(string)
		tools = append(tools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        name,
				"description": description,
				"parameters":  parameters,
			},
		})
	}
	return tools, nil
}
