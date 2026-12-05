package copilot

import (
	"encoding/json"
	"errors"
	"strings"
)

// ExtractTextResponse extracts summary text from an Anthropic-shaped response
// and fails closed if the model requested a tool or returned no usable text.
func ExtractTextResponse(responseJSON string) (string, error) {
	var response struct {
		Role    string `json:"role"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(responseJSON), &response); err != nil {
		return "", errors.New("invalid Copilot summary response")
	}
	if response.Role != "" && response.Role != "assistant" {
		return "", errors.New("Copilot summary response is not an assistant message")
	}
	var text strings.Builder
	for _, block := range response.Content {
		switch block.Type {
		case "tool_use":
			return "", errors.New("Copilot summary response contained a tool call")
		case "text":
			text.WriteString(block.Text)
		}
	}
	summary := strings.TrimSpace(text.String())
	if summary == "" {
		return "", errors.New("Copilot summary response contained no text")
	}
	return summary, nil
}
