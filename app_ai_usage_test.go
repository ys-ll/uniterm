package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ys-ll/uniterm/backend/store"
)

func TestChatCompletionOpenAIStreamUsageAndDeepSeekCache(t *testing.T) {
	var sawStreamOptions atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if opts, ok := body["stream_options"].(map[string]interface{}); ok {
			if inc, _ := opts["include_usage"].(bool); inc {
				sawStreamOptions.Store(true)
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"id":"cmpl-1","choices":[{"index":0,"delta":{"content":"Hello"}}]}`)
		fmt.Fprintln(w, `data: {"id":"cmpl-1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`)
		fmt.Fprintln(w, `data: {"id":"cmpl-1","choices":[],"usage":{"prompt_tokens":10000,"completion_tokens":250,"total_tokens":10250,"prompt_cache_hit_tokens":9200,"prompt_cache_miss_tokens":800,"completion_tokens_details":{"reasoning_tokens":120}}}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer srv.Close()

	app := &App{}
	reqJSON := `{"model":"deepseek-chat","max_tokens":1024,"messages":[{"role":"user","content":"hi"}]}`
	raw, err := app.ChatCompletion("sk-test", srv.URL, "deepseek-chat", reqJSON, "openai", "uniterm-test", "", "sess-1", "")
	if err != nil {
		t.Fatalf("ChatCompletion failed: %v", err)
	}
	if !sawStreamOptions.Load() {
		t.Fatal("expected stream_options.include_usage=true in OpenAI request")
	}

	var resp struct {
		Role  string              `json:"role"`
		Usage *store.AITokenUsage `json:"usage"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Usage == nil {
		t.Fatal("expected normalized usage in response")
	}
	if resp.Usage.InputTokens != 10000 || resp.Usage.OutputTokens != 250 || resp.Usage.TotalTokens != 10250 {
		t.Fatalf("unexpected token counts: %+v", resp.Usage)
	}
	if resp.Usage.CacheReadTokens != 9200 || resp.Usage.ReasoningTokens != 120 {
		t.Fatalf("unexpected cache/reasoning counts: %+v", resp.Usage)
	}
}

func TestChatCompletionOpenAIRetriesWithoutStreamOptions(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, has := body["stream_options"]; has {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintln(w, `{"error":{"message":"Unknown parameter: stream_options"}}`)
			return
		}
		if n != 2 {
			t.Errorf("expected retry on attempt 2, got %d", n)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"id":"cmpl-2","choices":[{"index":0,"delta":{"content":"OK"},"finish_reason":"stop"}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer srv.Close()

	app := &App{}
	reqJSON := `{"model":"legacy-model","max_tokens":1024,"messages":[{"role":"user","content":"hi"}]}`
	raw, err := app.ChatCompletion("sk-test", srv.URL, "legacy-model", reqJSON, "openai", "uniterm-test", "", "sess-1", "")
	if err != nil {
		t.Fatalf("ChatCompletion fallback failed: %v", err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts.Load())
	}
	if !strings.Contains(raw, `"OK"`) {
		t.Fatalf("unexpected response body: %s", raw)
	}
}

func TestChatCompletionAnthropicMergesMessageStartAndDeltaUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"type":"message_start","message":{"id":"msg_1","role":"assistant","usage":{"input_tokens":500,"cache_read_input_tokens":8000,"cache_creation_input_tokens":1500,"output_tokens":1}}}`)
		fmt.Fprintln(w, `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		fmt.Fprintln(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done"}}`)
		fmt.Fprintln(w, `data: {"type":"content_block_stop","index":0}`)
		fmt.Fprintln(w, `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":320}}`)
		fmt.Fprintln(w, `data: {"type":"message_stop"}`)
	}))
	defer srv.Close()

	app := &App{}
	reqJSON := `{"model":"claude-sonnet-4-5","max_tokens":1024,"messages":[{"role":"user","content":"hi"}]}`
	raw, err := app.ChatCompletion("sk-ant", srv.URL, "claude-sonnet-4-5", reqJSON, "anthropic", "uniterm-test", "", "sess-1", "")
	if err != nil {
		t.Fatalf("ChatCompletion anthropic failed: %v", err)
	}

	var resp struct {
		Usage *store.AITokenUsage `json:"usage"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Usage == nil {
		t.Fatal("expected usage in Anthropic response")
	}
	// Total input = 500 uncached + 8000 cache_read + 1500 cache_write = 10000
	if resp.Usage.InputTokens != 10000 || resp.Usage.OutputTokens != 320 || resp.Usage.TotalTokens != 10320 {
		t.Fatalf("unexpected Anthropic token counts: %+v", resp.Usage)
	}
	if resp.Usage.CacheReadTokens != 8000 || resp.Usage.CacheWriteTokens != 1500 {
		t.Fatalf("unexpected Anthropic cache counts: %+v", resp.Usage)
	}
}

func TestChatCompletionResponsesUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `event: response.output_item.added`)
		fmt.Fprintln(w, `data: {"type":"response.output_item.added","output_index":0,"item":{"type":"message"}}`)
		fmt.Fprintln(w, ``)
		fmt.Fprintln(w, `event: response.output_text.delta`)
		fmt.Fprintln(w, `data: {"type":"response.output_text.delta","output_index":0,"delta":"Hi"}`)
		fmt.Fprintln(w, ``)
		fmt.Fprintln(w, `event: response.output_item.done`)
		fmt.Fprintln(w, `data: {"type":"response.output_item.done","output_index":0}`)
		fmt.Fprintln(w, ``)
		fmt.Fprintln(w, `event: response.completed`)
		fmt.Fprintln(w, `data: {"type":"response.completed","response":{"id":"resp_1","usage":{"input_tokens":4000,"output_tokens":180,"total_tokens":4180,"input_tokens_details":{"cached_tokens":3200},"output_tokens_details":{"reasoning_tokens":50}}}}`)
		fmt.Fprintln(w, ``)
	}))
	defer srv.Close()

	app := &App{}
	reqJSON := `{"model":"gpt-5","max_tokens":1024,"messages":[{"role":"user","content":"hi"}]}`
	raw, err := app.ChatCompletion("sk-oai", srv.URL, "gpt-5", reqJSON, "responses", "uniterm-test", "", "sess-1", "")
	if err != nil {
		t.Fatalf("ChatCompletion responses failed: %v", err)
	}

	var resp struct {
		Usage *store.AITokenUsage `json:"usage"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Usage == nil {
		t.Fatal("expected usage in Responses output")
	}
	if resp.Usage.InputTokens != 4000 || resp.Usage.OutputTokens != 180 || resp.Usage.CacheReadTokens != 3200 || resp.Usage.ReasoningTokens != 50 {
		t.Fatalf("unexpected Responses usage: %+v", resp.Usage)
	}
}
