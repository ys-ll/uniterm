package copilot

import (
	"encoding/json"
	"fmt"
	"strings"

	copilotSDK "github.com/microsoft/copilot-sdk/go/v2"
)

// ToolCall is a model-requested uniTerm tool invocation. It is returned to the
// existing frontend tool runner; this package never executes its side effects.
type ToolCall struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

// BuildPrompt serializes the existing Anthropic-style conversation history into
// a plain-text prompt for the Copilot SDK session API.
func BuildPrompt(messages []any) (string, error) {
	var turns []string
	for _, raw := range messages {
		message, ok := raw.(map[string]any)
		if !ok {
			return "", fmt.Errorf("invalid conversation message: expected object")
		}
		role, _ := message["role"].(string)
		content, err := promptContent(role, message["content"])
		if err != nil {
			return "", fmt.Errorf("format %s message: %w", role, err)
		}
		if strings.TrimSpace(content) == "" {
			continue
		}
		label := role
		if label != "" {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		turns = append(turns, label+": "+content)
	}
	return strings.Join(turns, "\n\n"), nil
}

func promptContent(role string, content any) (string, error) {
	if text, ok := content.(string); ok {
		return text, nil
	}
	blocks, ok := content.([]any)
	if !ok {
		if content == nil {
			return "", nil
		}
		return "", fmt.Errorf("unsupported content type %T", content)
	}
	var parts []string
	for _, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok {
			return "", fmt.Errorf("invalid content block: expected object")
		}
		typ, _ := block["type"].(string)
		switch typ {
		case "text":
			if text, ok := block["text"].(string); ok && text != "" {
				parts = append(parts, text)
			}
		case "tool_use":
			name, _ := block["name"].(string)
			id, _ := block["id"].(string)
			arguments, err := json.Marshal(block["input"])
			if err != nil {
				return "", fmt.Errorf("encode tool input: %w", err)
			}
			parts = append(parts, fmt.Sprintf("[Tool call %s (%s): %s]", name, id, arguments))
		case "tool_result":
			id, _ := block["tool_use_id"].(string)
			result, err := promptResultContent(block["content"])
			if err != nil {
				return "", err
			}
			parts = append(parts, fmt.Sprintf("[Tool result (%s): %s]", id, result))
		case "image":
			return "", fmt.Errorf("image history is not supported by the Copilot text adapter")
		}
	}
	return strings.Join(parts, "\n"), nil
}

func promptResultContent(value any) (string, error) {
	if text, ok := value.(string); ok {
		return text, nil
	}
	if blocks, ok := value.([]any); ok {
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
	if value == nil {
		return "", nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode tool result: %w", err)
	}
	return string(encoded), nil
}

// BuildTerminalTools creates inert Copilot SDK tools. Each call is captured and
// returned to uniTerm as a tool_use block; IsTerminal ends the Copilot turn, so
// the SDK never runs uniTerm's tool implementation or sees a fabricated result.
func BuildTerminalTools(definitions []any, onCall func(ToolCall)) []copilotSDK.Tool {
	tools := make([]copilotSDK.Tool, 0, len(definitions))
	for _, raw := range definitions {
		definition, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := definition["name"].(string)
		if name == "" {
			continue
		}
		description, _ := definition["description"].(string)
		parameters, _ := definition["input_schema"].(map[string]any)
		if parameters == nil {
			continue
		}
		toolName := name
		tools = append(tools, copilotSDK.Tool{
			Name:           toolName,
			Description:    description,
			Parameters:     parameters,
			SkipPermission: true,
			IsTerminal:     true,
			Idempotent:     true,
			Handler: func(invocation copilotSDK.ToolInvocation) (copilotSDK.ToolResult, error) {
				input, ok := invocation.Arguments.(map[string]any)
				if !ok {
					encoded, err := json.Marshal(invocation.Arguments)
					if err != nil {
						return copilotSDK.ToolResult{}, fmt.Errorf("encode tool arguments: %w", err)
					}
					if err := json.Unmarshal(encoded, &input); err != nil {
						return copilotSDK.ToolResult{}, fmt.Errorf("decode tool arguments: %w", err)
					}
				}
				if input == nil {
					input = map[string]any{}
				}
				if onCall != nil {
					onCall(ToolCall{ID: invocation.ToolCallID, Name: toolName, Input: input})
				}
				return copilotSDK.ToolResult{
					TextResultForLLM: "uniTerm will execute this tool after the current Copilot turn ends.",
					ResultType:       "success",
				}, nil
			},
		})
	}
	return tools
}
