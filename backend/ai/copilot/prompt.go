package copilot

import (
	"errors"
	"fmt"
	"strings"
)

// ToolCall is a model-requested uniTerm tool invocation. It is returned to the
// existing frontend tool runner; this package never executes its side effects.
type ToolCall struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

// convertMessages maps uniTerm's Anthropic-shaped conversation history to
// OpenAI chat completions messages. Compared with the previous SDK adapter,
// full multi-turn history is preserved instead of being flattened into one
// text prompt.
func convertMessages(messages []any, system string) ([]map[string]any, error) {
	result := make([]map[string]any, 0, len(messages)+1)
	if strings.TrimSpace(system) != "" {
		result = append(result, map[string]any{"role": "system", "content": system})
	}
	for _, raw := range messages {
		message, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid conversation message: expected object")
		}
		role, _ := message["role"].(string)
		switch role {
		case "user":
			emit, err := convertUserMessage(message["content"])
			if err != nil {
				return nil, err
			}
			result = append(result, emit...)
		case "assistant":
			emit, err := convertAssistantMessage(message["content"])
			if err != nil {
				return nil, err
			}
			result = append(result, emit...)
		}
	}
	return result, nil
}

// convertUserMessage renders one user message. Text becomes a user message;
// tool_result blocks become dedicated OpenAI tool messages keyed by
// tool_use_id, the format the Copilot gateway expects.
func convertUserMessage(content any) ([]map[string]any, error) {
	var emit []map[string]any
	if content == nil {
		return emit, nil
	}
	if text, ok := content.(string); ok {
		if strings.TrimSpace(text) != "" {
			emit = append(emit, map[string]any{"role": "user", "content": text})
		}
		return emit, nil
	}
	blocks, ok := content.([]any)
	if !ok {
		return nil, fmt.Errorf("unsupported content type %T", content)
	}
	for _, blockRaw := range blocks {
		block, ok := blockRaw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid content block: expected object")
		}
		switch block["type"] {
		case "text":
			if text, ok := block["text"].(string); ok && text != "" {
				emit = append(emit, map[string]any{"role": "user", "content": text})
			}
		case "tool_result":
			id, _ := block["tool_use_id"].(string)
			text, err := resultText(block["content"])
			if err != nil {
				return nil, fmt.Errorf("format tool result: %w", err)
			}
			emit = append(emit, map[string]any{
				"role":         "tool",
				"tool_call_id": id,
				"content":      text,
			})
		case "image":
			return nil, errors.New("image history is not supported by the Copilot provider")
		}
	}
	return emit, nil
}

// convertAssistantMessage renders one assistant message: text content plus
// tool_use blocks as OpenAI tool_calls entries.
func convertAssistantMessage(content any) ([]map[string]any, error) {
	text, calls, err := assistantBlocks(content)
	if err != nil {
		return nil, err
	}
	if text == "" && len(calls) == 0 {
		return nil, nil
	}
	entry := map[string]any{"role": "assistant", "content": text}
	if len(calls) > 0 {
		entry["tool_calls"] = calls
	}
	return []map[string]any{entry}, nil
}
