package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ys-ll/uniterm/backend/store"
)

// openaiUsagePayload captures usage fields returned by OpenAI Chat Completions,
// DeepSeek (prompt_cache_hit_tokens / prompt_cache_miss_tokens), and compatible
// gateways (prompt_tokens_details.cached_tokens, completion_tokens_details.reasoning_tokens).
type openaiUsagePayload struct {
	PromptTokens          int `json:"prompt_tokens"`
	CompletionTokens      int `json:"completion_tokens"`
	TotalTokens           int `json:"total_tokens"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
	PromptTokensDetails   *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

// responsesUsagePayload captures usage fields returned by the OpenAI Responses API.
type responsesUsagePayload struct {
	InputTokens        int `json:"input_tokens"`
	OutputTokens       int `json:"output_tokens"`
	TotalTokens        int `json:"total_tokens"`
	InputTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	OutputTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
}

func jsonInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		if n > 0 {
			return int(n)
		}
	case int:
		if n > 0 {
			return n
		}
	case int64:
		if n > 0 {
			return int(n)
		}
	case json.Number:
		if i, err := n.Int64(); err == nil && i > 0 {
			return int(i)
		}
	}
	return 0
}

// mergeUsageMaps merges Anthropic usage fields across message_start and
// message_delta events. Non-zero values in delta override start while
// preserving input/cache fields reported only in message_start.
func mergeUsageMaps(base, update map[string]interface{}) map[string]interface{} {
	if len(update) == 0 {
		return base
	}
	if base == nil {
		base = make(map[string]interface{}, len(update))
	}
	for k, v := range update {
		if v == nil {
			continue
		}
		if f, ok := v.(float64); ok && f == 0 {
			if _, exists := base[k]; exists {
				continue
			}
		}
		base[k] = v
	}
	return base
}

// normalizeAnthropicUsage converts Anthropic's Messages API usage map into
// uniTerm's normalized AITokenUsage. In Anthropic's API, input_tokens excludes
// cached tokens, so total InputTokens = input_tokens + cache_read + cache_write.
func normalizeAnthropicUsage(raw map[string]interface{}) *store.AITokenUsage {
	if len(raw) == 0 {
		return nil
	}
	uncachedInput := jsonInt(raw, "input_tokens")
	cacheRead := jsonInt(raw, "cache_read_input_tokens")
	cacheWrite := jsonInt(raw, "cache_creation_input_tokens")
	output := jsonInt(raw, "output_tokens")

	input := uncachedInput + cacheRead + cacheWrite
	if input == 0 && output == 0 {
		return nil
	}
	return &store.AITokenUsage{
		InputTokens:      input,
		OutputTokens:     output,
		CacheReadTokens:  cacheRead,
		CacheWriteTokens: cacheWrite,
		TotalTokens:      input + output,
	}
}

// normalizeOpenAIUsage converts OpenAI / DeepSeek Chat Completions usage into
// uniTerm's normalized AITokenUsage.
func normalizeOpenAIUsage(raw *openaiUsagePayload) *store.AITokenUsage {
	if raw == nil {
		return nil
	}
	cacheRead := raw.PromptCacheHitTokens
	if cacheRead == 0 && raw.PromptTokensDetails != nil {
		cacheRead = raw.PromptTokensDetails.CachedTokens
	}
	input := raw.PromptTokens
	if input == 0 && (raw.PromptCacheHitTokens > 0 || raw.PromptCacheMissTokens > 0) {
		input = raw.PromptCacheHitTokens + raw.PromptCacheMissTokens
	}
	if input < cacheRead {
		input = cacheRead
	}
	output := raw.CompletionTokens
	reasoning := 0
	if raw.CompletionTokensDetails != nil {
		reasoning = raw.CompletionTokensDetails.ReasoningTokens
	}
	total := raw.TotalTokens
	if total == 0 {
		total = input + output
	}
	if input == 0 && output == 0 && total == 0 {
		return nil
	}
	return &store.AITokenUsage{
		InputTokens:     input,
		OutputTokens:    output,
		CacheReadTokens: cacheRead,
		ReasoningTokens: reasoning,
		TotalTokens:     total,
	}
}

// normalizeResponsesUsage converts OpenAI Responses API usage into uniTerm's
// normalized AITokenUsage.
func normalizeResponsesUsage(raw *responsesUsagePayload) *store.AITokenUsage {
	if raw == nil {
		return nil
	}
	cacheRead := 0
	if raw.InputTokensDetails != nil {
		cacheRead = raw.InputTokensDetails.CachedTokens
	}
	reasoning := 0
	if raw.OutputTokensDetails != nil {
		reasoning = raw.OutputTokensDetails.ReasoningTokens
	}
	input := raw.InputTokens
	output := raw.OutputTokens
	total := raw.TotalTokens
	if total == 0 {
		total = input + output
	}
	if input == 0 && output == 0 && total == 0 {
		return nil
	}
	return &store.AITokenUsage{
		InputTokens:     input,
		OutputTokens:    output,
		CacheReadTokens: cacheRead,
		ReasoningTokens: reasoning,
		TotalTokens:     total,
	}
}

func usageToMap(u *store.AITokenUsage) map[string]interface{} {
	if u == nil {
		return nil
	}
	m := map[string]interface{}{
		"inputTokens":  u.InputTokens,
		"outputTokens": u.OutputTokens,
		"totalTokens":  u.TotalTokens,
	}
	if u.CacheReadTokens > 0 {
		m["cacheReadTokens"] = u.CacheReadTokens
	}
	if u.CacheWriteTokens > 0 {
		m["cacheWriteTokens"] = u.CacheWriteTokens
	}
	if u.ReasoningTokens > 0 {
		m["reasoningTokens"] = u.ReasoningTokens
	}
	if u.Estimated {
		m["estimated"] = true
	}
	return m
}

// shouldRetryWithoutStreamOptions reports whether an OpenAI-compatible upstream
// rejected the request specifically because it does not support stream_options.
func shouldRetryWithoutStreamOptions(statusCode int, body []byte) bool {
	if statusCode != http.StatusBadRequest && statusCode != http.StatusUnprocessableEntity {
		return false
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "stream_options") || strings.Contains(lower, "include_usage")
}

// extractSummaryUsage parses normalized usage from a non-streaming compaction
// summary response across Anthropic, OpenAI/DeepSeek, and Responses protocols.
func extractSummaryUsage(data []byte, protocol string) *store.AITokenUsage {
	switch protocol {
	case "anthropic":
		var payload struct {
			Usage map[string]interface{} `json:"usage"`
		}
		if json.Unmarshal(data, &payload) == nil {
			return normalizeAnthropicUsage(payload.Usage)
		}
	case "responses":
		var payload struct {
			Usage *responsesUsagePayload `json:"usage"`
		}
		if json.Unmarshal(data, &payload) == nil {
			return normalizeResponsesUsage(payload.Usage)
		}
	default:
		var payload struct {
			Usage *openaiUsagePayload `json:"usage"`
		}
		if json.Unmarshal(data, &payload) == nil {
			return normalizeOpenAIUsage(payload.Usage)
		}
	}
	return nil
}
