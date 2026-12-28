package copilot

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const chatCompletionsPath = "/chat/completions"

// resolveModel maps the virtual "auto" selection (and legacy empty values) to
// a concrete model the /chat/completions endpoint accepts, preferring the
// account's first enabled entry.
func (m *Manager) resolveModel(ctx context.Context, accountID, modelID string) (string, error) {
	trimmed := strings.TrimSpace(modelID)
	if trimmed != "" && trimmed != "auto" {
		return trimmed, nil
	}
	models, err := m.ListModels(ctx, accountID)
	if err != nil {
		return "", fmt.Errorf("resolve Copilot model: %w", err)
	}
	if len(models) == 0 {
		return "", errors.New("no Copilot models are available to this account")
	}
	return models[0].ID, nil
}

// Complete adapts uniTerm's Anthropic-shaped request to the Copilot gateway's
// OpenAI-compatible chat completions endpoint. Tools are inert: any tool_calls
// are captured and returned for uniTerm's existing tool runner, which retains
// execution and permission control. The gateway cannot execute uniTerm tools.
// The inference client is separate from the manager's auth/model-list client.
func (m *Manager) Complete(ctx context.Context, accountID, modelID, system string, messages, definitions []any, onToken func(string), client *http.Client, observers ...func(string)) (string, error) {
	request, err := m.PrepareCompletion(ctx, accountID, modelID, system, messages, definitions)
	if err != nil {
		return "", err
	}
	return request.Complete(ctx, onToken, client, observers...)
}

// CompletionRequest freezes authentication, model resolution and payload before inference retries.
type CompletionRequest struct {
	request *http.Request
}

func (m *Manager) PrepareCompletion(ctx context.Context, accountID, modelID, system string, messages, definitions []any) (*CompletionRequest, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, errors.New("Copilot account ID is required")
	}
	token, err := m.copilotTokenFor(ctx, accountID)
	if err != nil {
		return nil, err
	}
	// The gateway's /chat/completions rejects the virtual "auto" model and
	// empty names; resolve them to a concrete enabled model as a fallback.
	modelID, err = m.resolveModel(ctx, accountID, modelID)
	if err != nil {
		return nil, err
	}
	converted, err := convertMessages(messages, system)
	if err != nil {
		return nil, err
	}
	tools, err := convertTools(definitions)
	if err != nil {
		return nil, err
	}
	if len(converted) == 0 {
		return nil, errors.New("Copilot request has no conversation messages")
	}
	body := map[string]any{
		"model":    modelID,
		"messages": converted,
		"stream":   true,
	}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode Copilot completion request: %w", err)
	}
	url := token.apiBase() + chatCompletionsPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(encoded)))
	if err != nil {
		return nil, fmt.Errorf("build Copilot completion request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Editor-Version", editorVersion)
	req.Header.Set("Editor-Plugin-Version", editorPluginVer)
	req.Header.Set("Copilot-Integration-Id", integrationID)
	return &CompletionRequest{request: req}, nil
}

func (r *CompletionRequest) Complete(ctx context.Context, onToken func(string), client *http.Client, observers ...func(string)) (string, error) {
	req := r.request.Clone(ctx)
	body, err := r.request.GetBody()
	if err != nil {
		return "", err
	}
	req.Body = body
	resp, err := client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", fmt.Errorf("Copilot completion failed: %w", ctxErr)
		}
		return "", fmt.Errorf("Copilot completion failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", &completionStatusError{status: resp.StatusCode, err: completionHTTPError(resp.StatusCode, raw)}
	}
	text, calls, messageID, usage, err := consumeStreamWithUsage(resp.Body, onToken, observers...)
	if err != nil {
		return "", err
	}
	return BuildAnthropicResponseWithUsage(messageID, text, calls, usage)
}

type completionStatusError struct {
	status int
	err    error
}

func (e *completionStatusError) Error() string   { return e.err.Error() }
func (e *completionStatusError) Unwrap() error   { return e.err }
func (e *completionStatusError) HTTPStatus() int { return e.status }

// completionHTTPError maps a non-2xx completion response to a descriptive error.
func completionHTTPError(status int, raw []byte) error {
	var envelope struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &envelope) == nil {
		if envelope.Error != nil && envelope.Error.Message != "" {
			return fmt.Errorf("Copilot completion failed with status %d: %s", status, envelope.Error.Message)
		}
		if envelope.Message != "" {
			return fmt.Errorf("Copilot completion failed with status %d: %s", status, envelope.Message)
		}
	}
	return fmt.Errorf("Copilot completion failed with status %d", status)
}

// streamCall assembles one streamed tool call from its deltas.
type streamCall struct {
	id        string
	name      string
	arguments strings.Builder
}

// consumeStream reads the SSE body, streams text deltas to onToken, and
// assembles tool calls. Returns the final text, captured calls, and the
// response ID for uniTerm's Anthropic-shaped response contract.
func consumeStream(body io.Reader, onToken func(string), observers ...func(string)) (string, []ToolCall, string, error) {
	text, calls, id, _, err := consumeStreamWithUsage(body, onToken, observers...)
	return text, calls, id, err
}

func consumeStreamWithUsage(body io.Reader, onToken func(string), observers ...func(string)) (string, []ToolCall, string, *Usage, error) {
	complete := false
	var text strings.Builder
	var calls map[int]*streamCall
	var callOrder []int
	var usage *Usage
	messageID := ""
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			complete = true
			break
		}
		for _, observe := range observers {
			observe(payload)
		}
		var chunk struct {
			ID      string `json:"id"`
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason any `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens        int `json:"prompt_tokens"`
				CompletionTokens    int `json:"completion_tokens"`
				TotalTokens         int `json:"total_tokens"`
				PromptTokensDetails *struct {
					CachedTokens int `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
				CompletionTokensDetails *struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				} `json:"completion_tokens_details"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			}
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return "", nil, "", nil, fmt.Errorf("decode Copilot stream: %w", err)
		}
		if messageID == "" && chunk.ID != "" {
			messageID = chunk.ID
		}
		if chunk.Error != nil {
			return "", nil, "", nil, fmt.Errorf("Copilot completion failed: %s", chunk.Error.Message)
		}
		if chunk.Usage != nil && (chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0 || chunk.Usage.TotalTokens > 0) {
			u := &Usage{
				InputTokens:  chunk.Usage.PromptTokens,
				OutputTokens: chunk.Usage.CompletionTokens,
				TotalTokens:  chunk.Usage.TotalTokens,
			}
			if u.TotalTokens == 0 {
				u.TotalTokens = u.InputTokens + u.OutputTokens
			}
			if chunk.Usage.PromptTokensDetails != nil {
				u.CacheReadTokens = chunk.Usage.PromptTokensDetails.CachedTokens
			}
			if chunk.Usage.CompletionTokensDetails != nil {
				u.ReasoningTokens = chunk.Usage.CompletionTokensDetails.ReasoningTokens
			}
			usage = u
		}
		if complete {
			continue
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				text.WriteString(choice.Delta.Content)
				if onToken != nil {
					onToken(choice.Delta.Content)
				}
			}
			for _, delta := range choice.Delta.ToolCalls {
				call := calls[delta.Index]
				if call == nil {
					call = &streamCall{}
					if calls == nil {
						calls = make(map[int]*streamCall)
					}
					calls[delta.Index] = call
					callOrder = append(callOrder, delta.Index)
				}
				if delta.ID != "" {
					call.id = delta.ID
				}
				if delta.Function.Name != "" {
					call.name = delta.Function.Name
				}
				call.arguments.WriteString(delta.Function.Arguments)
			}
			if reason, ok := choice.FinishReason.(string); ok && reason != "" {
				if len(calls) > 0 && reason != "tool_calls" && reason != "stop" {
					return "", nil, "", nil, errors.New("Copilot tool call was truncated")
				}
				complete = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", nil, "", nil, fmt.Errorf("Copilot stream read failed: %w", scanner.Err())
	}
	if !complete {
		return "", nil, "", nil, fmt.Errorf("Copilot stream ended without completion: %w", io.ErrUnexpectedEOF)
	}
	var final []ToolCall
	for _, index := range callOrder {
		call := calls[index]
		input := map[string]any{}
		if args := strings.TrimSpace(call.arguments.String()); args != "" {
			if err := json.Unmarshal([]byte(args), &input); err != nil {
				return "", nil, "", nil, fmt.Errorf("decode tool call arguments: %w", err)
			}
		}
		final = append(final, ToolCall{ID: call.id, Name: call.name, Input: input})
	}
	return text.String(), final, messageID, usage, nil
}

// ListModels returns models entitled to the specific authenticated GitHub
// account, filtered to entries the gateway reports as enabled.
func (m *Manager) ListModels(ctx context.Context, accountID string) ([]ModelSummary, error) {
	token, err := m.copilotTokenFor(ctx, accountID)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, token.apiBase()+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("build Copilot models request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Editor-Version", editorVersion)
	req.Header.Set("Editor-Plugin-Version", editorPluginVer)
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	body, err := doRequest(ctx, m.client, req, "Copilot models")
	if err != nil {
		return nil, fmt.Errorf("list account Copilot models: %w", err)
	}
	return SummarizeModels(body)
}
