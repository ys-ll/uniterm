package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/ai/copilot"
	"github.com/ys-ll/uniterm/backend/ai/siwc"
	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestChatCompletionWaitsBeyondSharedHeaderTimeout(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if _, leaked := body["request_timeout_seconds"]; leaked {
					t.Error("backend timeout metadata was sent to the provider")
				}
				time.Sleep(80 * time.Millisecond)
				switch protocol {
				case "anthropic":
					fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
				case "openai":
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
				case "responses":
					fmt.Fprint(w, "data: {\"type\":\"response.completed\"}\n\n")
				}
			}))
			defer server.Close()
			tr := http.DefaultTransport.(*http.Transport).Clone()
			tr.Proxy = nil
			tr.ResponseHeaderTimeout = 20 * time.Millisecond
			app := &App{}
			app.httpClientOnce.Do(func() { app.httpClient = &http.Client{Transport: tr} })
			defer app.httpClient.CloseIdleConnections()
			_, err := app.ChatCompletion("key", server.URL, "model", `{"messages":[],"request_timeout_seconds":2}`, protocol, "test", "system", "session", "")
			if err != nil {
				t.Fatalf("model thinking was cut off by the shared header timeout: %v", err)
			}
			if tr.ResponseHeaderTimeout != 20*time.Millisecond {
				t.Fatal("inference changed the shared transport timeout")
			}
		})
	}
}

func TestAIRequestTimeoutDefaultsAndSanitizesMetadata(t *testing.T) {
	for _, tc := range []struct {
		value interface{}
		want  time.Duration
	}{
		{nil, 600 * time.Second}, {float64(0), 600 * time.Second}, {float64(-1), 600 * time.Second},
		{float64(86401), 600 * time.Second}, {float64(1.5), 600 * time.Second},
		{float64(1200), 1200 * time.Second}, {"1200", 600 * time.Second},
	} {
		body := map[string]interface{}{"request_timeout_seconds": tc.value}
		if got := aiRequestTimeout(body); got != tc.want {
			t.Errorf("aiRequestTimeout(%v) = %v, want %v", tc.value, got, tc.want)
		}
		if _, exists := body["request_timeout_seconds"]; exists {
			t.Errorf("backend timeout metadata was not removed: %#v", body)
		}
	}
}

func TestLLMInferenceClientReusesPoolWithoutChangingSharedTimeout(t *testing.T) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = 20 * time.Millisecond
	app := &App{}
	app.httpClientOnce.Do(func() { app.httpClient = &http.Client{Transport: transport} })

	for _, proxyID := range []string{"", "system"} {
		t.Run(proxyID, func(t *testing.T) {
			first, err := app.llmInferenceClientFor(proxyID)
			if err != nil {
				t.Fatal(err)
			}
			second, err := app.llmInferenceClientFor(proxyID)
			if err != nil {
				t.Fatal(err)
			}
			if first != second {
				t.Fatal("inference client was recreated instead of reusing its connection pool")
			}
			if got := first.Transport.(*http.Transport).ResponseHeaderTimeout; got != 0 {
				t.Fatalf("inference response-header timeout = %v, want none", got)
			}
			first.CloseIdleConnections()
		})
	}
	if transport.ResponseHeaderTimeout != 20*time.Millisecond || llmDirectClient().Transport.(*http.Transport).ResponseHeaderTimeout != 30*time.Second {
		t.Fatal("creating an inference client changed the shared timeout")
	}
}

func TestChatCompletionUsesConfiguredOverallRequestTimeout(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "responses"} {
		for _, streaming := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/streaming=%t", protocol, streaming), func(t *testing.T) {
				t.Parallel()
				release := make(chan struct{})
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					if streaming {
						w.Header().Set("Content-Type", "text/event-stream")
						fmt.Fprint(w, ": thinking\n\n")
						w.(http.Flusher).Flush()
					}
					select {
					case <-r.Context().Done():
					case <-release:
					}
				}))
				defer server.Close()
				defer close(release)
				transport := http.DefaultTransport.(*http.Transport).Clone()
				transport.Proxy = nil
				app := &App{}
				app.httpClientOnce.Do(func() { app.httpClient = &http.Client{Transport: transport} })
				defer app.httpClient.CloseIdleConnections()

				begin := time.Now()
				// retry_count 0: timeouts are retryable, and the default two retries
				// (2s apart) would stretch this to ~7s. This test is about the
				// per-attempt timeout only.
				_, err := app.ChatCompletion("key", server.URL, "model", `{"messages":[],"request_timeout_seconds":1,"retry_count":0}`, protocol, "test", "system", "session", "")
				if err == nil || !strings.Contains(err.Error(), "AI_REQUEST_TIMEOUT") {
					t.Fatalf("expected configured request timeout, got %v", err)
				}
				if elapsed := time.Since(begin); elapsed < time.Second || elapsed > 5*time.Second {
					t.Fatalf("request timeout fired after %v, want about 1 second", elapsed)
				}
			})
		}
	}
}

func copilotTimeoutTestApp(t *testing.T, apiBase string) *App {
	t.Helper()
	authClient := &http.Client{
		Timeout: 100 * time.Millisecond,
		Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != "/copilot_internal/v2/token" {
				return nil, fmt.Errorf("inference used the authentication client: %s", req.URL.Path)
			}
			body, _ := json.Marshal(map[string]interface{}{"token": "test-token", "api": apiBase})
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
		}),
	}
	secrets := chatGPTTestSecrets{"copilot/account/test": `{"id":"test","githubToken":"test-oauth"}`}
	app := &App{copilotManager: copilot.NewManager(secrets, authClient, nil)}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = 20 * time.Millisecond
	app.httpClientOnce.Do(func() {
		app.httpClient = &http.Client{Transport: transport, Timeout: 50 * time.Millisecond}
	})
	t.Cleanup(func() {
		app.httpClient.CloseIdleConnections()
		if app.inferenceClient != nil {
			app.inferenceClient.CloseIdleConnections()
		}
		if authClient.Timeout != 100*time.Millisecond || app.httpClient.Timeout != 50*time.Millisecond || transport.ResponseHeaderTimeout != 20*time.Millisecond {
			t.Error("inference changed ordinary HTTP timeouts")
		}
	})
	return app
}

func TestCopilotWaitsBeyondOrdinaryHTTPTimeouts(t *testing.T) {
	for _, summary := range []bool{false, true} {
		t.Run(fmt.Sprintf("summary=%t", summary), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if _, leaked := body["request_timeout_seconds"]; leaked {
					t.Error("backend timeout metadata was sent to Copilot")
				}
				time.Sleep(80 * time.Millisecond)
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
			}))
			defer server.Close()
			app := copilotTimeoutTestApp(t, server.URL)
			request := `{"messages":[{"role":"user","content":"test"}],"request_timeout_seconds":2}`
			var result string
			var err error
			if summary {
				result, err = app.SummarizeAIContext("test", "", "model", "copilot", "", "", "summary", request, "", "")
			} else {
				result, err = app.ChatCompletion("test", "", "model", request, "copilot", "", "", "", "")
			}
			if err != nil || !strings.Contains(result, "ok") {
				t.Fatalf("Copilot inference was cut off by ordinary HTTP timeouts: %q, %v", result, err)
			}
		})
	}
}

func TestCopilotUsesConfiguredOverallTimeout(t *testing.T) {
	for _, summary := range []bool{false, true} {
		for _, streaming := range []bool{false, true} {
			t.Run(fmt.Sprintf("summary=%t/streaming=%t", summary, streaming), func(t *testing.T) {
				t.Parallel()
				release := make(chan struct{})
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					if streaming {
						fmt.Fprint(w, ": thinking\n\n")
						w.(http.Flusher).Flush()
					}
					select {
					case <-r.Context().Done():
					case <-release:
					}
				}))
				defer server.Close()
				defer close(release)
				app := copilotTimeoutTestApp(t, server.URL)
				// retry_count 0: the deadline is per attempt, so default retries
				// would stretch the measured time well past one second.
				request := `{"messages":[{"role":"user","content":"test"}],"request_timeout_seconds":1,"retry_count":0}`
				begin := time.Now()
				var err error
				if summary {
					_, err = app.SummarizeAIContext("test", "", "model", "copilot", "", "", "summary", request, "", "")
				} else {
					_, err = app.ChatCompletion("test", "", "model", request, "copilot", "", "", "", "")
				}
				if err == nil || (!errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "AI_REQUEST_TIMEOUT")) {
					t.Fatalf("expected configured Copilot deadline, got %v", err)
				}
				if elapsed := time.Since(begin); elapsed < time.Second || elapsed > 5*time.Second {
					t.Fatalf("request timeout fired after %v, want about 1 second", elapsed)
				}
			})
		}
	}
}

func TestAIReasoningParametersReachEachProtocol(t *testing.T) {
	for _, protocol := range []string{"openai", "responses", "anthropic"} {
		t.Run(protocol, func(t *testing.T) {
			body := map[string]interface{}{"max_tokens": 16384, "messages": []interface{}{}, "thinking": map[string]interface{}{"type": "enabled"}}
			var expectedField string
			var stream string
			switch protocol {
			case "openai":
				expectedField = "reasoning_effort"
				body[expectedField] = "high"
				stream = "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"
			case "responses":
				expectedField = "reasoning"
				body[expectedField] = map[string]interface{}{"effort": "high"}
				stream = "data: {\"type\":\"response.completed\"}\n\n"
			default:
				expectedField = "output_config"
				body[expectedField] = map[string]interface{}{"effort": "high"}
				stream = "data: {\"type\":\"message_stop\"}\n\n"
			}
			client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				var outgoing map[string]interface{}
				if err := json.NewDecoder(req.Body).Decode(&outgoing); err != nil {
					t.Fatal(err)
				}
				actual, _ := json.Marshal(outgoing[expectedField])
				want, _ := json.Marshal(body[expectedField])
				if string(actual) != string(want) || outgoing["thinking"] == nil {
					t.Fatalf("lost reasoning parameters: %s", actual)
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(stream))}, nil
			})}
			app := &App{}
			var err error
			switch protocol {
			case "openai":
				_, err = app.chatCompletionOpenAI("key", "https://gateway.example/v1", "alias", body, "test", "session", "", client)
			case "responses":
				_, err = app.chatCompletionResponses("key", "https://gateway.example/v1", "alias", body, "test", "session", "", client)
			default:
				_, err = app.chatCompletionAnthropic("key", "https://gateway.example", "alias", body, "test", "session", "", client)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeOpenAIReasoningOutputLimit(t *testing.T) {
	client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body map[string]interface{}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["max_tokens"] != nil || body["max_completion_tokens"] != float64(16384) {
			t.Fatalf("invalid reasoning output budget: %#v", body)
		}
		return &http.Response{StatusCode: 400, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"reasoning effort is not supported"}}`))}, nil
	})}
	_, err := (&App{}).chatCompletionOpenAI("key", "https://api.openai.com/v1", "gpt-5.2", map[string]interface{}{"max_tokens": 16384, "reasoning_effort": "max"}, "test", "session", "", client)
	if err == nil || !strings.Contains(err.Error(), "reasoning effort is not supported") {
		t.Fatalf("provider error was hidden: %v", err)
	}
}

// TestLLMProxyEnvFallback verifies that llmProxy resolves proxies declared
// via the HTTP_PROXY/HTTPS_PROXY environment variables (go-ieproxy prefers
// explicit env vars over the OS system proxy config).
//
// Direct-connection and system-proxy branches are intentionally not unit
// tested: they depend on the host's real system proxy state and on net/http's
// process-wide env-proxy cache, so they cannot be made hermetic.
func TestLLMProxyEnvFallback(t *testing.T) {
	t.Setenv("HTTP_PROXY", "127.0.0.1:7890")
	t.Setenv("HTTPS_PROXY", "127.0.0.1:7891")
	t.Setenv("NO_PROXY", "")

	// Force a fresh resolution so the cached func sees the test env.
	llmProxyMu.Lock()
	llmProxyFn = nil
	llmProxyMu.Unlock()

	req, err := http.NewRequest("GET", "https://api.openai.com/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	u, err := llmProxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if u == nil || u.Host != "127.0.0.1:7891" {
		t.Fatalf("want https proxy 127.0.0.1:7891, got %v", u)
	}

	req, err = http.NewRequest("GET", "http://example.com/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	u, err = llmProxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if u == nil || u.Host != "127.0.0.1:7890" {
		t.Fatalf("want http proxy 127.0.0.1:7890, got %v", u)
	}
}

// sseContentType is the media type SSE endpoints answer with.
const sseContentType = "text/event-stream"

// TestChatCompletionOpenAI_ReasoningContent verifies that delta.reasoning_content
// chunks from OpenAI-compatible reasoning models (DeepSeek-R1, QwQ, ...) are
// accumulated into a thinking block that survives in the final message, with
// the text block following it, so the frontend can persist and display it.
func TestChatCompletionOpenAI_ReasoningContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sseContentType)
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"Let me think\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\" about this.\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"The answer\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\" is 42.\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	reqBody := map[string]interface{}{
		"max_tokens": 1024,
		"messages":   []interface{}{map[string]interface{}{"role": "user", "content": "hi"}},
	}
	result, err := (&App{}).chatCompletionOpenAI("k", srv.URL, "deepseek-r1", reqBody, "test", "", "", srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	var msg struct {
		Role    string `json:"role"`
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(result), &msg); err != nil {
		t.Fatalf("unmarshal %q: %v", result, err)
	}
	if len(msg.Content) != 2 {
		t.Fatalf("want 2 blocks, got %d: %s", len(msg.Content), result)
	}
	if msg.Content[0].Type != "thinking" || msg.Content[0].Thinking != "Let me think about this." {
		t.Fatalf("thinking block wrong: %+v", msg.Content[0])
	}
	if msg.Content[1].Type != "text" || msg.Content[1].Text != "The answer is 42." {
		t.Fatalf("text block wrong: %+v", msg.Content[1])
	}
}

func TestIsOpenCodeGoBaseURL(t *testing.T) {
	tests := []struct {
		baseURL string
		want    bool
	}{
		{"https://opencode.ai/zen/go/v1", true},
		{"https://opencode.ai/zen/go/v1/", true},
		{"https://opencode.ai/zen/go/v1/chat/completions", true},
		{" https://OPENCODE.AI/zen/go/v1/ ", true},
		{"https://opencode.ai/inference/go/openai/v1", true},
		{"https://opencode.ai/inference/go/openai/v1/", true},
		{"https://opencode.ai/inference/go/openai/v1/chat/completions", true},
		{"https://api.openai.com/v1", false},
		{"https://openrouter.ai/api/v1", false},
		{"http://localhost:11434/v1", false},
		{"https://example.com/zen/go/v1", false},
		{"https://opencode.ai.example.com/zen/go/v1", false},
		{"https://opencode.ai/zen/v1", false},
		{"https://opencode.ai/zen/go/v10", false},
		{"https://opencode.ai/zen/go/v1-extra", false},
		{"https://opencode.ai/inference/openai/v1", false},
		{"https://opencode.ai/inference/go/openai/v10", false},
		{"https://opencode.ai.example.com/inference/go/openai/v1", false},
		{"https://opencode.ai/%zz", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.baseURL, func(t *testing.T) {
			if got := isOpenCodeGoBaseURL(tt.baseURL); got != tt.want {
				t.Fatalf("isOpenCodeGoBaseURL(%q) = %v, want %v", tt.baseURL, got, tt.want)
			}
		})
	}
}

type llmRoundTripFunc func(*http.Request) (*http.Response, error)

func (f llmRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestChatCompletionOpenAI_SessionHeader(t *testing.T) {
	tests := []struct {
		name       string
		baseURL    string
		sessionID  string
		header     string
		wantHeader string // expected x-opencode-session value
	}{
		{"OpenCode Go", "https://opencode.ai/zen/go/v1", "session-123", "", "session-123"},
		{"OpenCode Go inference", "https://opencode.ai/inference/go/openai/v1", "session-123", "", "session-123"},
		{"inference empty session", "https://opencode.ai/inference/go/openai/v1", "", "", ""},
		{"empty session", "https://opencode.ai/zen/go/v1", "", "", ""},
		{"OpenCode Zen", "https://opencode.ai/zen/v1", "session-123", "", ""},
		{"OpenAI", "https://api.openai.com/v1", "session-123", "", ""},
		{"OpenRouter", "https://openrouter.ai/api/v1", "session-123", "", ""},
		{"local provider", "http://localhost:11434/v1", "session-123", "", ""},
		// A configured session header replaces the opencode fallback entirely.
		{"custom header replaces fallback", "https://opencode.ai/zen/go/v1", "session-123", "session-id", ""},
		{"custom header no session", "https://opencode.ai/zen/go/v1", "", "session-id", ""},
		{"custom header on openai", "https://api.openai.com/v1", "session-123", "session-id", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got http.Header
			client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				got = req.Header.Clone()
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{sseContentType}},
					Body:       io.NopCloser(strings.NewReader("data: [DONE]\n\n")),
				}, nil
			})}
			reqBody := map[string]interface{}{
				"max_tokens": 1024,
				"messages":   []interface{}{map[string]interface{}{"role": "user", "content": "hi"}},
			}
			if _, err := (&App{}).chatCompletionOpenAI("k", tt.baseURL, "model", reqBody, "test", tt.sessionID, tt.header, client); err != nil {
				t.Fatal(err)
			}
			if got == nil {
				t.Fatal("no HTTP request sent")
			}
			if value := got.Get("x-opencode-session"); value != tt.wantHeader {
				t.Fatalf("x-opencode-session = %q, want %q", value, tt.wantHeader)
			}
			if tt.wantHeader == "" && got.Values("x-opencode-session") != nil {
				t.Fatal("x-opencode-session must be absent")
			}
			// With a configured header, the session ID must arrive there.
			if tt.header != "" {
				if value := got.Get(tt.header); value != tt.sessionID {
					t.Fatalf("%s = %q, want %q", tt.header, value, tt.sessionID)
				}
			}
		})
	}
}

// TestChatCompletionAnthropic_SessionHeader verifies the model-configured
// session header (issue #1170) on the Anthropic path, including that the
// built-in opencode fallback stays off for non-opencode base URLs.
func TestChatCompletionAnthropic_SessionHeader(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Header().Set("Content-Type", sseContentType)
		fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"role\":\"assistant\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ok\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	reqBody := map[string]interface{}{
		"max_tokens": 1024,
		"messages":   []interface{}{map[string]interface{}{"role": "user", "content": "hi"}},
	}
	if _, err := (&App{}).chatCompletionAnthropic("k", srv.URL, "claude", reqBody, "test", "session-9", "session-id", srv.Client()); err != nil {
		t.Fatal(err)
	}
	if value := got.Get("Session-Id"); value != "session-9" {
		t.Fatalf("Session-Id = %q, want %q", value, "session-9")
	}
	if got.Values("x-opencode-session") != nil {
		t.Fatal("x-opencode-session must be absent for a non-opencode base URL")
	}
}

// TestChatCompletionAnthropic_ThinkingBlocks verifies extended-thinking
// support: thinking_delta chunks accumulate into the thinking block, the
// signature_delta is preserved (required when replaying the block back to
// the API), and interleaved text blocks still arrive after it.
func TestChatCompletionAnthropic_ThinkingBlocks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sseContentType)
		fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"role\":\"assistant\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"thinking\",\"thinking\":\"\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"Hmm, \"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"let me see.\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"signature_delta\",\"signature\":\"sig123\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"text_delta\",\"text\":\"42.\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_stop\",\"index\":1}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	reqBody := map[string]interface{}{
		"max_tokens": 1024,
		"messages":   []interface{}{map[string]interface{}{"role": "user", "content": "hi"}},
	}
	result, err := (&App{}).chatCompletionAnthropic("k", srv.URL, "claude", reqBody, "test", "", "", srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	var msg struct {
		Content []struct {
			Type      string `json:"type"`
			Text      string `json:"text"`
			Thinking  string `json:"thinking"`
			Signature string `json:"signature"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(result), &msg); err != nil {
		t.Fatalf("unmarshal %q: %v", result, err)
	}
	if len(msg.Content) != 2 {
		t.Fatalf("want 2 blocks, got %d: %s", len(msg.Content), result)
	}
	if msg.Content[0].Type != "thinking" || msg.Content[0].Thinking != "Hmm, let me see." {
		t.Fatalf("thinking block wrong: %+v", msg.Content[0])
	}
	if msg.Content[0].Signature != "sig123" {
		t.Fatalf("signature not preserved: %+v", msg.Content[0])
	}
	if msg.Content[1].Type != "text" || msg.Content[1].Text != "42." {
		t.Fatalf("text block wrong: %+v", msg.Content[1])
	}
}

func TestNormalizeToolInput(t *testing.T) {
	for _, input := range []interface{}{nil, "", "null", "[]", "{broken", []interface{}{}} {
		if got := normalizeToolInput(input); got == nil || len(got) != 0 {
			t.Fatalf("input %#v: expected empty object, got %#v", input, got)
		}
	}
	for _, input := range []interface{}{`{"panel":"one"}`, map[string]interface{}{"panel": "one"}} {
		if got := normalizeToolInput(input); got["panel"] != "one" {
			t.Fatalf("input %#v: lost object: %#v", input, got)
		}
	}
}

func TestAnthropicEmptyToolInput(t *testing.T) {
	stream := "data: {\"type\":\"message_start\",\"message\":{\"role\":\"assistant\"}}\n\n" +
		"data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"interrupt_command\",\"input\":{}}}\n\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"\"}}\n\n" +
		"data: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
		"data: {\"type\":\"message_stop\"}\n\n"
	client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(stream))}, nil
	})}
	result, err := (&App{}).chatCompletionAnthropic("k", "https://example.com", "model", map[string]interface{}{"messages": []interface{}{}}, "test", "", "", client)
	if err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Content []struct {
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(result), &msg); err != nil {
		t.Fatal(err)
	}
	if len(msg.Content) != 1 || string(msg.Content[0].Input) != "{}" {
		t.Fatalf("expected empty object, got %s", result)
	}
}

func TestOpenAIStreamCompletion(t *testing.T) {
	const text = `data: {"choices":[{"delta":{"content":"Writing:"}}]}` + "\n\n"
	const first = `data: {"choices":[{"delta":{"tool_calls":[{"id":"t","function":{"name":"run","arguments":"{"}}]}}]}` + "\n\n"
	for _, tt := range []struct{ name, last, want string }{
		{"single", first + `data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"}"}}]},"finish_reason":"tool_calls"}]}`, "tool_use"},
		{"mixed", strings.Replace(first, `"id":"t"`, `"index":3,"id":"t"`, 1) + `data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"}"}}]},"finish_reason":"stop"}]}`, "tool_use"},
		{"parallel missing index", `data: {"choices":[{"delta":{"tool_calls":[{"id":"t","function":{"name":"run"}},{"id":"u","function":{"name":"run"}}]},"finish_reason":"tool_calls"}]}`, ""},
		{"truncated call", first + `data: {"choices":[{"delta":{},"finish_reason":"length"}]}`, ""},
		{"missing", `data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`, ""},
		{"ambiguous", first + `data: {"choices":[{"delta":{"tool_calls":[{"id":"other","function":{"name":"run","arguments":"}"}}]},"finish_reason":"stop"}]}`, ""},
		{"length", `data: {"choices":[{"delta":{},"finish_reason":"length"}]}`, "max_tokens"},
		{"normal", `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`, "end_turn"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(text + tt.last + "\n\ndata: [DONE]\n\n"))}, nil
			})}
			result, err := (&App{}).chatCompletionOpenAI("k", "https://example.com", "model", map[string]interface{}{}, "test", "", "", client)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("accepted malformed stream: %s", result)
				}
				return
			}
			var msg struct {
				StopReason string `json:"stop_reason"`
				Content    []struct {
					Type, ID, Name string
					Input          json.RawMessage
				}
			}
			if err != nil || json.Unmarshal([]byte(result), &msg) != nil || msg.StopReason != tt.want {
				t.Fatalf("got %s, %v", result, err)
			}
			if tt.want == "tool_use" {
				if len(msg.Content) != 2 {
					t.Fatal(result)
				}
				call := msg.Content[1]
				if call.Type != "tool_use" || call.ID != "t" || call.Name != "run" || string(call.Input) != "{}" {
					t.Fatal(result)
				}
			}
		})
	}
}

func TestOpenAIProtocolsEmptyToolInput(t *testing.T) {
	streams := map[string]string{
		"openai":    "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t1\",\"function\":{\"name\":\"interrupt_command\",\"arguments\":\"\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n",
		"responses": "data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"function_call\",\"call_id\":\"t1\",\"name\":\"interrupt_command\"}}\n\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0}\n\ndata: {\"type\":\"response.completed\"}\n\n",
	}
	for protocol, stream := range streams {
		t.Run(protocol, func(t *testing.T) {
			client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(stream))}, nil
			})}
			var result string
			var err error
			if protocol == "openai" {
				result, err = (&App{}).chatCompletionOpenAI("k", "https://example.com", "model", map[string]interface{}{}, "test", "", "", client)
			} else {
				result, err = (&App{}).chatCompletionResponses("k", "https://example.com", "model", map[string]interface{}{}, "test", "", "", client)
			}
			if err != nil {
				t.Fatal(err)
			}
			var msg struct {
				Content []struct {
					Input json.RawMessage `json:"input"`
				} `json:"content"`
			}
			if err := json.Unmarshal([]byte(result), &msg); err != nil {
				t.Fatal(err)
			}
			if len(msg.Content) != 1 || string(msg.Content[0].Input) != "{}" {
				t.Fatalf("expected empty object, got %s", result)
			}
		})
	}
}

func TestToolInputWithArguments(t *testing.T) {
	streams := map[string]string{
		"anthropic": "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"run\",\"input\":{}}}\n\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"panel\\\":\\\"one\\\"}\"}}\n\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\ndata: {\"type\":\"message_stop\"}\n\n",
		"openai":    "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t1\",\"function\":{\"name\":\"run\",\"arguments\":\"{\\\"panel\\\":\\\"one\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n",
		"responses": "data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"function_call\",\"call_id\":\"t1\",\"name\":\"run\"}}\n\ndata: {\"type\":\"response.function_call_arguments.delta\",\"output_index\":0,\"delta\":\"{\\\"panel\\\":\\\"one\\\"}\"}\n\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0}\n\ndata: {\"type\":\"response.completed\"}\n\n",
	}
	for protocol, stream := range streams {
		t.Run(protocol, func(t *testing.T) {
			client := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(stream))}, nil
			})}
			app := &App{}
			var result string
			var err error
			switch protocol {
			case "anthropic":
				result, err = app.chatCompletionAnthropic("k", "https://example.com", "model", map[string]interface{}{}, "test", "", "", client)
			case "openai":
				result, err = app.chatCompletionOpenAI("k", "https://example.com", "model", map[string]interface{}{}, "test", "", "", client)
			case "responses":
				result, err = app.chatCompletionResponses("k", "https://example.com", "model", map[string]interface{}{}, "test", "", "", client)
			}
			if err != nil {
				t.Fatal(err)
			}
			var msg struct {
				Content []struct {
					Input map[string]interface{} `json:"input"`
				} `json:"content"`
			}
			if err := json.Unmarshal([]byte(result), &msg); err != nil {
				t.Fatal(err)
			}
			if len(msg.Content) != 1 || msg.Content[0].Input["panel"] != "one" {
				t.Fatalf("lost arguments: %s", result)
			}
		})
	}
}

// --- Attachment support -----------------------------------------------------

// tinyPNGBase64 is a valid 1x1 PNG, used as the image payload in converter and
// wire-format tests.
const tinyPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

// 1x1 GIF and WebP fixtures for the extended image whitelist.
const tinyGIFBase64 = "R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"
const tinyWebPBase64 = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="

// imageBlock builds an Anthropic-format image content block.
func imageBlock(mediaType, data string) map[string]interface{} {
	return map[string]interface{}{
		"type": "image",
		"source": map[string]interface{}{
			"type":       "base64",
			"media_type": mediaType,
			"data":       data,
		},
	}
}

// TestConvertAnthropicMessageToOpenAI_ImageBlock covers the Chat Completions
// conversion: an image block must become OpenAI's nested image_url part, with
// the surrounding text preserved as a text part.
func TestConvertAnthropicMessageToOpenAI_ImageBlock(t *testing.T) {
	msg := map[string]interface{}{
		"role": "user",
		"content": []interface{}{
			map[string]interface{}{"type": "text", "text": "what is wrong here?"},
			imageBlock("image/png", tinyPNGBase64),
		},
	}

	got := convertAnthropicMessageToOpenAI(msg)
	if len(got) != 1 {
		t.Fatalf("want 1 message, got %d: %+v", len(got), got)
	}
	if got[0]["role"] != "user" {
		t.Fatalf("want role user, got %v", got[0]["role"])
	}
	parts, ok := got[0]["content"].([]map[string]interface{})
	if !ok {
		t.Fatalf("content is not a part array: %T (%+v)", got[0]["content"], got[0]["content"])
	}
	if len(parts) != 2 {
		t.Fatalf("want 2 parts, got %d: %+v", len(parts), parts)
	}
	if parts[0]["type"] != "text" || parts[0]["text"] != "what is wrong here?" {
		t.Fatalf("text part wrong: %+v", parts[0])
	}
	if parts[1]["type"] != "image_url" {
		t.Fatalf("want image_url part, got %+v", parts[1])
	}
	imgURL, ok := parts[1]["image_url"].(map[string]interface{})
	if !ok {
		t.Fatalf("image_url is not the nested object OpenAI expects: %+v", parts[1]["image_url"])
	}
	if want := "data:image/png;base64," + tinyPNGBase64; imgURL["url"] != want {
		t.Fatalf("image_url.url = %v, want %v", imgURL["url"], want)
	}
}

// TestConvertAnthropicMessageToOpenAI_ImageBlockOrder verifies the block order
// is preserved when text follows the image, and that a leading text block is
// re-seeded before the image part.
func TestConvertAnthropicMessageToOpenAI_ImageBlockOrder(t *testing.T) {
	cases := []struct {
		name   string
		blocks []interface{}
		want   []string
	}{
		{
			name: "text then image",
			blocks: []interface{}{
				map[string]interface{}{"type": "text", "text": "before"},
				imageBlock("image/jpeg", tinyPNGBase64),
			},
			want: []string{"text", "image_url"},
		},
		{
			name: "image then text",
			blocks: []interface{}{
				imageBlock("image/jpeg", tinyPNGBase64),
				map[string]interface{}{"type": "text", "text": "after"},
			},
			want: []string{"image_url", "text"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := convertAnthropicMessageToOpenAI(map[string]interface{}{
				"role":    "user",
				"content": tc.blocks,
			})
			parts, ok := got[0]["content"].([]map[string]interface{})
			if !ok {
				t.Fatalf("content is not a part array: %+v", got[0]["content"])
			}
			var types []string
			for _, p := range parts {
				types = append(types, p["type"].(string))
			}
			if strings.Join(types, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("part order = %v, want %v", types, tc.want)
			}
		})
	}
}

// TestConvertAnthropicMessageToOpenAI_TextOnlyUnchanged is a regression guard:
// messages without attachments must keep the plain-string content form.
func TestConvertAnthropicMessageToOpenAI_TextOnlyUnchanged(t *testing.T) {
	got := convertAnthropicMessageToOpenAI(map[string]interface{}{
		"role": "user",
		"content": []interface{}{
			map[string]interface{}{"type": "text", "text": "plain question"},
		},
	})
	if len(got) != 1 {
		t.Fatalf("want 1 message, got %d", len(got))
	}
	if got[0]["content"] != "plain question" {
		t.Fatalf("text-only content changed shape: %T %+v", got[0]["content"], got[0]["content"])
	}

	// tool_result ordering must survive too: tool message first, then the user text.
	got = convertAnthropicMessageToOpenAI(map[string]interface{}{
		"role": "user",
		"content": []interface{}{
			map[string]interface{}{"type": "tool_result", "tool_use_id": "t1", "content": "output"},
			map[string]interface{}{"type": "text", "text": "keep going"},
		},
	})
	if len(got) != 2 || got[0]["role"] != "tool" || got[1]["content"] != "keep going" {
		t.Fatalf("tool_result handling regressed: %+v", got)
	}
}

// TestConvertAnthropicMessageToResponses_ImageBlock covers the Responses API
// conversion: a flat input_image part whose image_url is the data URL itself.
func TestConvertAnthropicMessageToResponses_ImageBlock(t *testing.T) {
	got := convertAnthropicMessageToResponses(map[string]interface{}{
		"role": "user",
		"content": []interface{}{
			map[string]interface{}{"type": "text", "text": "read this screenshot"},
			imageBlock("image/png", tinyPNGBase64),
		},
	})

	if len(got) != 1 {
		t.Fatalf("want 1 item, got %d: %+v", len(got), got)
	}
	if got[0]["role"] != "user" {
		t.Fatalf("want role user, got %v", got[0]["role"])
	}
	parts, ok := got[0]["content"].([]map[string]interface{})
	if !ok {
		t.Fatalf("content is not a part array: %+v", got[0]["content"])
	}
	if len(parts) != 2 {
		t.Fatalf("want 2 parts, got %d: %+v", len(parts), parts)
	}
	if parts[0]["type"] != "input_text" || parts[0]["text"] != "read this screenshot" {
		t.Fatalf("input_text part wrong: %+v", parts[0])
	}
	if parts[1]["type"] != "input_image" {
		t.Fatalf("want input_image part, got %+v", parts[1])
	}
	// Responses API takes the URL as a plain string, not a nested object.
	if want := "data:image/png;base64," + tinyPNGBase64; parts[1]["image_url"] != want {
		t.Fatalf("image_url = %v (%T), want plain string %v", parts[1]["image_url"], parts[1]["image_url"], want)
	}
}

// TestConvertAnthropicMessageToResponses_TextOnlyUnchanged is a regression guard.
func TestConvertAnthropicMessageToResponses_TextOnlyUnchanged(t *testing.T) {
	got := convertAnthropicMessageToResponses(map[string]interface{}{
		"role":    "user",
		"content": "plain question",
	})
	if len(got) != 1 || got[0]["role"] != "user" {
		t.Fatalf("string content regressed: %+v", got)
	}
	parts := got[0]["content"].([]map[string]interface{})
	if len(parts) != 1 || parts[0]["type"] != "input_text" {
		t.Fatalf("string content shape regressed: %+v", parts)
	}
}

func TestConvertAnthropicMessageToResponsesAssistantHistory(t *testing.T) {
	// #562: vLLM rejects output_text parts on a simple assistant input message.
	var messages []map[string]interface{}
	if err := json.Unmarshal([]byte(`[
		{"role":"assistant","content":"Earlier answer"},
		{"role":"assistant","content":[
			{"type":"text","text":"Checking "},
			{"type":"text","text":"time"},
			{"type":"tool_use","id":"call_1","name":"execute_command","input":{"command":"timedatectl status"}}
		]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":"NTP active"}]}
	]`), &messages); err != nil {
		t.Fatal(err)
	}
	var got []map[string]interface{}
	for _, msg := range messages {
		got = append(got, convertAnthropicMessageToResponses(msg)...)
	}
	want := []map[string]interface{}{
		{"role": "assistant", "content": "Earlier answer"},
		{"role": "assistant", "content": "Checking time"},
		{"type": "function_call", "call_id": "call_1", "name": "execute_command", "arguments": `{"command":"timedatectl status"}`},
		{"type": "function_call_output", "call_id": "call_1", "output": "NTP active"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected Responses history: %#v", got)
	}
}

// TestValidateRequestAttachments covers the size / format / count boundaries.
func TestValidateRequestAttachments(t *testing.T) {
	// A valid PNG whose header declares a huge frame: small in bytes, legal
	// base64, decodable — but far over the pixel cap. Built by hand so the
	// test does not depend on an image library.
	oversizedPixelsPNG, err := pngWithDimensions(AttachmentMaxImageSide+1, 100)
	if err != nil {
		t.Fatal(err)
	}
	overLimit := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, AttachmentMaxImageBytes+1))

	reqWith := func(blocks ...interface{}) map[string]interface{} {
		return map[string]interface{}{
			"messages": []interface{}{
				map[string]interface{}{"role": "user", "content": blocks},
			},
		}
	}

	cases := []struct {
		name    string
		req     map[string]interface{}
		wantErr error
	}{
		{
			name:    "oversized bytes are rejected",
			req:     reqWith(imageBlock("image/png", overLimit)),
			wantErr: errAttachmentTooLarge,
		},
		{
			// gif and webp joined the whitelist alongside png/jpeg; the
			// registered image/gif and x/image/webp decoders must parse them.
			name:    "gif media type is accepted",
			req:     reqWith(imageBlock("image/gif", tinyGIFBase64)),
			wantErr: nil,
		},
		{
			name:    "webp media type is accepted",
			req:     reqWith(imageBlock("image/webp", tinyWebPBase64)),
			wantErr: nil,
		},
		{
			name:    "an image over the pixel cap is rejected",
			req:     reqWith(imageBlock("image/png", oversizedPixelsPNG)),
			wantErr: errAttachmentTooLargePixels,
		},
		{
			name:    "zero byte image is rejected",
			req:     reqWith(imageBlock("image/png", "")),
			wantErr: errAttachmentEmpty,
		},
		{
			name:    "non-whitelisted media type is rejected",
			req:     reqWith(imageBlock("image/bmp", tinyPNGBase64)),
			wantErr: errAttachmentUnsupportedType,
		},
		{
			name:    "malformed base64 is rejected",
			req:     reqWith(imageBlock("image/png", "not base64!!!")),
			wantErr: errAttachmentInvalid,
		},
		{
			name:    "undecodable payload is rejected",
			req:     reqWith(imageBlock("image/png", base64.StdEncoding.EncodeToString([]byte("not an image")))),
			wantErr: errAttachmentInvalid,
		},
		{
			name:    "url source is rejected",
			req:     reqWith(map[string]interface{}{"type": "image", "source": map[string]interface{}{"type": "url", "url": "https://example.com/a.png"}}),
			wantErr: errAttachmentUnsupportedType,
		},
		{
			// The product rule is four images per turn, but the store merges
			// consecutive user messages (a turn whose assistant reply failed
			// leaves nothing between them), so a message may legitimately
			// carry more. Anything up to the hard ceiling must pass.
			name: "images up to the hard ceiling are accepted",
			req: reqWith(
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
			),
		},
		{
			name: "images at exactly the ceiling are accepted",
			req: reqWith(
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
			),
		},
		{
			name: "one image over the ceiling is rejected",
			req: reqWith(
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
				imageBlock("image/png", tinyPNGBase64),
			),
			wantErr: errAttachmentTooMany,
		},
		{
			name: "text-only message is unaffected",
			req:  reqWith(map[string]interface{}{"type": "text", "text": "no attachments"}),
		},
		{
			name: "request without messages is unaffected",
			req:  map[string]interface{}{"model": "m"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRequestAttachments(tc.req)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("want %v, got nil", tc.wantErr)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("want %v, got %v", tc.wantErr, err)
			}
			// The payload must never be echoed back in an error (log hygiene).
			if strings.Contains(err.Error(), tinyPNGBase64) {
				t.Fatalf("error message leaks attachment bytes: %v", err)
			}
		})
	}
}

// pngWithDimensions builds the base64 of a minimal PNG header declaring the
// given width/height. Only the IHDR is written — image.DecodeConfig reads
// exactly that far, and the upstream validators we mirror do the same.
func pngWithDimensions(width, height int) (string, error) {
	// PNG signature + IHDR chunk. Fields: width, height (big-endian uint32),
	// bit depth 8, color type 0 (grayscale), the rest zero.
	chunk := make([]byte, 0, 33)
	chunk = append(chunk, 0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n')
	ihdr := make([]byte, 13)
	ihdr[0] = byte(width >> 24)
	ihdr[1] = byte(width >> 16)
	ihdr[2] = byte(width >> 8)
	ihdr[3] = byte(width)
	ihdr[4] = byte(height >> 24)
	ihdr[5] = byte(height >> 16)
	ihdr[6] = byte(height >> 8)
	ihdr[7] = byte(height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type: truecolor RGB
	// length 13, type "IHDR", data, CRC (computed below).
	buf := bytes.NewBuffer(chunk)
	buf.Write([]byte{0, 0, 0, 13})
	buf.WriteString("IHDR")
	buf.Write(ihdr)
	crc := crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...))
	buf.Write([]byte{byte(crc >> 24), byte(crc >> 16), byte(crc >> 8), byte(crc)})
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// TestUpstreamError_VisionRejection verifies an image request rejected by a
// vision-less model surfaces a readable sentinel rather than the raw body,
// while every other failure keeps the pre-existing message.
func TestUpstreamError_VisionRejection(t *testing.T) {
	visionBody := []byte(`{"error":{"message":"This model does not support image input.","type":"invalid_request_error"}}`)

	err := upstreamError(400, visionBody, true)
	if !errors.Is(err, errAttachmentUnsupportedByModel) {
		t.Fatalf("want unsupported-by-model sentinel, got %v", err)
	}
	if strings.Contains(err.Error(), "{\"error\"") {
		t.Fatalf("raw upstream JSON leaked into the error: %v", err)
	}
	if !strings.Contains(err.Error(), "does not support image input") {
		t.Fatalf("human-readable upstream detail was dropped: %v", err)
	}

	// Same body, but the request had no images: unchanged legacy behaviour.
	err = upstreamError(400, visionBody, false)
	if !strings.HasPrefix(err.Error(), "HTTP 400: ") {
		t.Fatalf("non-attachment error changed: %v", err)
	}

	// An attachment request failing for an unrelated reason keeps the detail.
	err = upstreamError(400, []byte(`{"error":{"message":"max_tokens is too large"}}`), true)
	if !strings.HasPrefix(err.Error(), "HTTP 400: ") {
		t.Fatalf("unrelated 400 was misclassified: %v", err)
	}
}

// TestUpstreamError_PixelLimitRejection verifies a "frame too large" refusal
// from a provider with a tighter pixel cap than the local pre-flight gets the
// pixel sentinel (so the UI can suggest downscaling), not the no-vision one.
func TestUpstreamError_PixelLimitRejection(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "dimension wording",
			body: `{"error":{"message":"image dimensions exceed the maximum allowed 4096x4096","type":"invalid_request_error"}}`,
		},
		{
			name: "resolution wording",
			body: `{"error":{"message":"The image resolution is too high","type":"invalid_request_error"}}`,
		},
		{
			name: "exceed wording",
			body: `{"error":{"message":"Image size exceeds maximum"}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := upstreamError(400, []byte(tc.body), true)
			if !errors.Is(err, errAttachmentTooLargePixels) {
				t.Fatalf("want pixel-limit sentinel, got %v", err)
			}
			if strings.HasPrefix(err.Error(), "HTTP 400") {
				t.Fatalf("raw upstream body leaked: %v", err)
			}
		})
	}

	// "too large" about something else entirely must not be classified as an
	// image problem just because the request carried an image.
	err := upstreamError(400, []byte(`{"error":{"message":"max_tokens is too large"}}`), true)
	if !strings.HasPrefix(err.Error(), "HTTP 400: ") {
		t.Fatalf("unrelated size error was misclassified: %v", err)
	}

	// No image in the request: legacy behaviour regardless of wording.
	err = upstreamError(400, []byte(cases[0].body), false)
	if !strings.HasPrefix(err.Error(), "HTTP 400: ") {
		t.Fatalf("text-only request was misclassified: %v", err)
	}
}

// TestChatCompletionWireFormats exercises all three protocol paths end to end
// against a stub upstream and inspects the JSON that actually goes on the wire.
func TestChatCompletionWireFormats(t *testing.T) {
	pngDataURL := "data:image/png;base64," + tinyPNGBase64
	textFileBody := "[Attached file: notes.log]\n----- begin notes.log -----\nboom\n----- end notes.log -----"

	reqBody := func() map[string]interface{} {
		return map[string]interface{}{
			"max_tokens": 1024,
			"messages": []interface{}{
				map[string]interface{}{
					"role": "user",
					"content": []interface{}{
						map[string]interface{}{"type": "text", "text": "why did it crash?"},
						imageBlock("image/png", tinyPNGBase64),
						map[string]interface{}{"type": "text", "text": textFileBody},
					},
				},
			},
		}
	}

	cases := []struct {
		name     string
		path     string
		protocol string
		call     func(a *App, base string, body map[string]interface{}, c *http.Client) (string, error)
		// assert inspects the decoded upstream request body.
		assert func(t *testing.T, sent map[string]interface{})
	}{
		{
			name:     "anthropic messages",
			path:     "/v1/messages",
			protocol: "anthropic",
			call: func(a *App, base string, body map[string]interface{}, c *http.Client) (string, error) {
				return a.chatCompletionAnthropic("k", base, "claude", body, "test", "", "", c)
			},
			assert: func(t *testing.T, sent map[string]interface{}) {
				block := firstUserBlock(t, sent, "messages")
				if block["type"] != "image" {
					t.Fatalf("anthropic block type = %v, want image", block["type"])
				}
				src, _ := block["source"].(map[string]interface{})
				if src["type"] != "base64" || src["media_type"] != "image/png" || src["data"] != tinyPNGBase64 {
					t.Fatalf("anthropic image source wrong: %+v", src)
				}
			},
		},
		{
			name:     "openai chat completions",
			path:     "/chat/completions",
			protocol: "openai",
			call: func(a *App, base string, body map[string]interface{}, c *http.Client) (string, error) {
				return a.chatCompletionOpenAI("k", base, "gpt", body, "test", "", "", c)
			},
			assert: func(t *testing.T, sent map[string]interface{}) {
				block := firstUserBlock(t, sent, "messages")
				if block["type"] != "image_url" {
					t.Fatalf("openai block type = %v, want image_url", block["type"])
				}
				inner, _ := block["image_url"].(map[string]interface{})
				if inner["url"] != pngDataURL {
					t.Fatalf("openai image_url.url = %v, want %v", inner["url"], pngDataURL)
				}
			},
		},
		{
			name:     "openai responses",
			path:     "/responses",
			protocol: "responses",
			call: func(a *App, base string, body map[string]interface{}, c *http.Client) (string, error) {
				return a.chatCompletionResponses("k", base, "gpt", body, "test", "", "", c)
			},
			assert: func(t *testing.T, sent map[string]interface{}) {
				block := firstUserBlock(t, sent, "input")
				if block["type"] != "input_image" {
					t.Fatalf("responses block type = %v, want input_image", block["type"])
				}
				if block["image_url"] != pngDataURL {
					t.Fatalf("responses image_url = %v, want flat data URL %v", block["image_url"], pngDataURL)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var captured []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					t.Errorf("upstream path = %s, want %s", r.URL.Path, tc.path)
				}
				captured, _ = io.ReadAll(r.Body)
				w.Header().Set("Content-Type", sseContentType)
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer srv.Close()

			_, _ = tc.call(&App{}, srv.URL, reqBody(), srv.Client())

			var sent map[string]interface{}
			if err := json.Unmarshal(captured, &sent); err != nil {
				t.Fatalf("upstream body is not JSON: %v (%s)", err, captured)
			}
			tc.assert(t, sent)

			// Text attachments must ride along as plain text, never base64.
			if !strings.Contains(string(captured), "why did it crash?") {
				t.Fatalf("user text missing from upstream body")
			}
			if !strings.Contains(string(captured), "boom") {
				t.Fatalf("text attachment body missing from upstream payload")
			}
			if strings.Contains(string(captured), base64.StdEncoding.EncodeToString([]byte(textFileBody))) {
				t.Fatalf("text attachment was base64-encoded")
			}
		})
	}
}

// firstUserBlock returns the first non-text content part of the first user
// message in a protocol payload (Anthropic/OpenAI use `messages`, Responses
// uses `input`).
func firstUserBlock(t *testing.T, sent map[string]interface{}, field string) map[string]interface{} {
	t.Helper()
	items, ok := sent[field].([]interface{})
	if !ok || len(items) == 0 {
		t.Fatalf("payload has no %s array: %+v", field, sent)
	}
	for _, item := range items {
		msg, ok := item.(map[string]interface{})
		if !ok || msg["role"] != "user" {
			continue
		}
		parts, ok := msg["content"].([]interface{})
		if !ok {
			continue
		}
		for _, p := range parts {
			block, ok := p.(map[string]interface{})
			if !ok {
				continue
			}
			if block["type"] != "text" && block["type"] != "input_text" {
				return block
			}
		}
	}
	t.Fatalf("no image block found in %s: %+v", field, items)
	return nil
}

// TestChatCompletionRejectsOversizedAttachmentBeforeSending verifies the guard
// rail fires before any network call: the stub server must never be hit.
func TestChatCompletionRejectsOversizedAttachmentBeforeSending(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
	}))
	defer srv.Close()

	oversized := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, AttachmentMaxImageBytes+1))
	_, err := (&App{}).ChatCompletion("k", srv.URL, "m", mustJSON(t, map[string]interface{}{
		"messages": []interface{}{
			map[string]interface{}{"role": "user", "content": []interface{}{imageBlock("image/png", oversized)}},
		},
	}), "openai", "test", "", "", "")
	if !errors.Is(err, errAttachmentTooLarge) {
		t.Fatalf("want %v, got %v", errAttachmentTooLarge, err)
	}
	if hit {
		t.Fatal("oversized attachment reached the upstream API")
	}
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMCPClientUpdateRenamesWithoutCreatingDuplicate(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: dir, mcpClientStore: store.NewMCPClientStore(dir)}
	defer func() {
		if a.mcpClient != nil {
			a.mcpClient.CloseAll()
		}
	}()
	cfg := store.MCPClientConfig{Name: "before", Transport: store.MCPTransportStdio, Command: "npx", Args: []string{"-y", "example"}, Enabled: false}
	if err := a.SaveMCPClient(cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Name = "after"
	cfg.Args = []string{"-y", "updated", "path with spaces"}
	if err := a.UpdateMCPClient("before", cfg); err != nil {
		t.Fatal(err)
	}
	all, err := a.mcpClientStore.Load()
	if err != nil || len(all) != 1 || all[0].Name != "after" || all[0].Enabled || all[0].Args[2] != "path with spaces" {
		t.Fatalf("edit did not preserve config: %+v %v", all, err)
	}
	other := cfg
	other.Name = "other"
	if err := a.SaveMCPClient(other); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateMCPClient("other", cfg); err == nil {
		t.Fatal("rename overwrote another client")
	}
	if err := a.UpdateMCPClient("missing", cfg); err == nil {
		t.Fatal("stale edit created a client")
	}
	all, err = a.mcpClientStore.Load()
	if err != nil || len(all) != 2 {
		t.Fatalf("failed rename changed store: %+v %v", all, err)
	}
}

func TestSummarizeAIContextProtocols(t *testing.T) {
	neutral := map[string]interface{}{
		"model":      "test-model",
		"max_tokens": 16384,
		"system":     "chat system",
		"messages": []interface{}{
			map[string]interface{}{"role": "user", "content": "history to summarize"},
		},
		"tools": []interface{}{
			map[string]interface{}{"name": "run", "description": "run it", "input_schema": map[string]interface{}{"type": "object"}},
		},
	}
	requestJSON, err := json.Marshal(neutral)
	if err != nil {
		t.Fatal(err)
	}
	for _, protocol := range []string{"anthropic", "openai", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				if body["stream"] != false {
					t.Error("summary must be non-streaming")
				}
				if r.Header.Get("User-Agent") != "test-agent" {
					t.Error("user agent lost")
				}
				switch protocol {
				case "anthropic":
					if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-key" {
						t.Error("wrong Anthropic endpoint/auth")
					}
					if body["system"] != "chat system" {
						t.Error("system prompt must match the chat request")
					}
					if body["max_tokens"] != float64(16384) {
						t.Error("summary output budget lost")
					}
					tc, _ := body["tool_choice"].(map[string]interface{})
					if tc["type"] != "none" {
						t.Error("tool_choice none missing")
					}
					msgs, _ := body["messages"].([]interface{})
					if len(msgs) != 1 {
						t.Error("history messages lost")
					}
					fmt.Fprint(w, `{"stop_reason":"end_turn","content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":"handoff"}]}`)
				case "responses":
					if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer test-key" {
						t.Error("wrong Responses endpoint/auth")
					}
					if body["instructions"] != "chat system" {
						t.Error("system prompt must match the chat request")
					}
					if body["tool_choice"] != "none" {
						t.Error("tool_choice none missing")
					}
					input, _ := body["input"].([]interface{})
					if len(input) == 0 {
						t.Error("history messages lost")
					}
					fmt.Fprint(w, `{"status":"completed","output":[{"type":"reasoning","summary":[]},{"type":"message","content":[{"type":"output_text","text":"handoff"}]}]}`)
				default:
					if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
						t.Error("wrong Chat Completions endpoint/auth")
					}
					if body["tool_choice"] != "none" {
						t.Error("tool_choice none missing")
					}
					msgs, _ := body["messages"].([]interface{})
					if len(msgs) < 2 {
						t.Error("system + history messages lost")
					}
					fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"handoff"}}]}`)
				}
			}))
			defer server.Close()
			app := &App{}
			var chatCancelled atomic.Bool
			chatCancel := context.CancelFunc(func() { chatCancelled.Store(true) })
			app.chatCancel.Store(&chatCancel)
			got, err := app.SummarizeAIContext("test-key", server.URL+"/v1", "test-model", protocol, "test-agent", "", "request", string(requestJSON), "", "")
			if err != nil || got != "handoff" {
				t.Fatalf("summary = %q, %v", got, err)
			}
			if chatCancelled.Load() || app.chatCancel.Load() != &chatCancel {
				t.Fatal("summary changed chat cancellation")
			}
			if _, exists := app.compactionCancels.Load("request"); exists {
				t.Fatal("request cancellation leaked")
			}
		})
	}
}

// TestSummarizeAIContextSessionHeader verifies the compaction summary request
// carries the model's configured session header, exactly like the chat
// request: a gateway that requires it rejects the summary with a 4xx
// otherwise, and compaction silently degrades on long sessions.
func TestSummarizeAIContextSessionHeader(t *testing.T) {
	tests := []struct {
		name       string
		sessionID  string
		header     string
		wantHeader string
		wantValue  string
	}{
		{"configured header", "session-7", "session-id", "Session-Id", "session-7"},
		{"header without session", "", "session-id", "", ""},
		{"no header configured", "session-7", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got http.Header
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Clone()
				fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"handoff"}}]}`)
			}))
			defer server.Close()

			app := &App{}
			requestJSON := `{"model":"m","messages":[{"role":"user","content":"history"}]}`
			gotSummary, err := app.SummarizeAIContext("k", server.URL, "m", "openai", "", "", "request", requestJSON, tt.sessionID, tt.header)
			if err != nil || gotSummary != "handoff" {
				t.Fatalf("summary = %q, %v", gotSummary, err)
			}
			if got == nil {
				t.Fatal("no HTTP request sent")
			}
			if tt.wantHeader != "" {
				if value := got.Get(tt.wantHeader); value != tt.wantValue {
					t.Fatalf("%s = %q, want %q", tt.wantHeader, value, tt.wantValue)
				}
			}
			// No header may be invented when the model configures none, and the
			// built-in opencode fallback stays off for non-opencode hosts.
			if tt.wantHeader != "Session-Id" && got.Values("Session-Id") != nil {
				t.Fatal("Session-Id must be absent")
			}
			if got.Values("x-opencode-session") != nil {
				t.Fatal("x-opencode-session must be absent for a non-opencode base URL")
			}
		})
	}
}

func TestSummarizeAIContextRetriesWithoutToolChoice(t *testing.T) {
	// A relay that rejects tool_choice must not fail the compaction: the
	// request is retried once without the parameter.
	var attempts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		attempts++
		if _, present := body["tool_choice"]; attempts == 1 && present {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"tool_choice not supported"}`)
			return
		}
		if attempts == 1 && body["tool_choice"] != nil {
			t.Error("first attempt must carry tool_choice none")
		}
		fmt.Fprint(w, `{"stop_reason":"end_turn","content":[{"type":"text","text":"handoff"}]}`)
	}))
	defer server.Close()
	app := &App{}
	neutral := map[string]interface{}{
		"model":    "m",
		"system":   "s",
		"messages": []interface{}{map[string]interface{}{"role": "user", "content": "h"}},
		"tools":    []interface{}{map[string]interface{}{"name": "run"}},
	}
	requestJSON, _ := json.Marshal(neutral)
	got, err := app.SummarizeAIContext("k", server.URL, "m", "anthropic", "", "", "request", string(requestJSON), "", "")
	if err != nil || got != "handoff" {
		t.Fatalf("summary = %q, %v", got, err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestSummarizeAIContextCancellationIsIsolated(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	app := &App{}
	otherCtx, otherCancel := context.WithCancel(context.Background())
	defer otherCancel()
	app.compactionCancels.Store("other-request", otherCancel)
	done := make(chan error, 1)
	go func() {
		_, err := app.SummarizeAIContext("k", server.URL, "m", "openai", "", "", "cancel-me", `{"messages":[{"role":"user","content":"history"}]}`, "", "")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	app.CancelAICompaction("cancel-me")
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want cancelled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not finish")
	}
	if otherCtx.Err() != nil {
		t.Fatal("cancelled another summary")
	}
	app.CancelAICompaction("already-finished")
}

func TestParseAISummaryRejectsIncompleteResults(t *testing.T) {
	cases := []struct{ protocol, data string }{
		{"openai", `{"choices":[{"finish_reason":"length","message":{"content":"partial"}}]}`},
		{"openai", `{"choices":[{"finish_reason":"stop","message":{"content":""}}]}`},
		{"anthropic", `{"stop_reason":"max_tokens","content":[{"type":"text","text":"partial"}]}`},
		{"responses", `{"status":"incomplete","output":[{"type":"message","content":[{"type":"output_text","text":"partial"}]}]}`},
		{"responses", `{"error":{"message":"failed"}}`},
		{"openai", `not json`},
	}
	for _, c := range cases {
		if _, err := parseAISummary([]byte(c.data), c.protocol); err == nil {
			t.Errorf("accepted invalid %s summary", c.protocol)
		}
	}
}

func TestParseAISummaryAcceptsSubstantialTruncatedHandoff(t *testing.T) {
	long := strings.Repeat("x", 600)
	if _, err := parseAISummary([]byte(`{"stop_reason":"max_tokens","content":[{"type":"thinking","thinking":"long"},{"type":"text","text":"`+long+`"}]}`), "anthropic"); err != nil {
		t.Fatalf("rejected truncated anthropic handoff: %v", err)
	}
	if _, err := parseAISummary([]byte(`{"choices":[{"finish_reason":"length","message":{"content":"`+long+`"}}]}`), "openai"); err != nil {
		t.Fatalf("rejected truncated chat handoff: %v", err)
	}
	// Short truncations are useless and keep failing.
	if _, err := parseAISummary([]byte(`{"stop_reason":"max_tokens","content":[{"type":"text","text":"partial"}]}`), "anthropic"); err == nil {
		t.Fatal("accepted short anthropic truncation")
	}
	if _, err := parseAISummary([]byte(`{"choices":[{"finish_reason":"length","message":{"content":"partial"}}]}`), "openai"); err == nil {
		t.Fatal("accepted short chat truncation")
	}
	// Truncation acceptance never widens to other stop reasons.
	if _, err := parseAISummary([]byte(`{"stop_reason":"stop_sequence","content":[{"type":"text","text":"`+long+`"}]}`), "anthropic"); err == nil {
		t.Fatal("accepted stop_sequence result")
	}
	if _, err := parseAISummary([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"content":"`+long+`"}}]}`), "openai"); err == nil {
		t.Fatal("accepted tool_calls result")
	}
}

func TestOpenAIConversionPreservesHandoffAndUserText(t *testing.T) {
	for _, role := range []string{"user", "assistant"} {
		messages := convertAnthropicMessageToOpenAI(map[string]interface{}{
			"role": role,
			"content": []interface{}{
				map[string]interface{}{"type": "text", "text": "historical handoff"},
				map[string]interface{}{"type": "text", "text": "current user request"},
			},
		})
		if len(messages) != 1 || messages[0]["content"] != "historical handoff\n\ncurrent user request" {
			t.Fatalf("lost text blocks: %#v", messages)
		}
	}
}

func TestAISummaryClientAllowsSlowNonStreamingHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"handoff"}]}]}`)
	}))
	defer server.Close()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // Local fixture must not populate the process-wide env proxy cache.
	transport.ResponseHeaderTimeout = 20 * time.Millisecond
	shared := &http.Client{Transport: transport, Timeout: 50 * time.Millisecond}
	defer shared.CloseIdleConnections()
	// Reproduce the old path: it fails before the non-streaming answer is ready.
	if response, err := shared.Get(server.URL); err == nil {
		response.Body.Close()
		t.Fatal("expected the original short header timeout")
	}
	client := aiSummaryClient(shared)
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	response, err := client.Do(req)
	if err != nil {
		t.Fatalf("summary inherited streaming timeout: %v", err)
	}
	response.Body.Close()
	if transport.ResponseHeaderTimeout != 20*time.Millisecond || shared.Timeout != 50*time.Millisecond {
		t.Fatal("summary mutated the shared chat client")
	}
	// Removing the early header timeout must still honor cancellation/deadline.
	expired, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	req, _ = http.NewRequestWithContext(expired, http.MethodGet, server.URL, nil)
	if response, err := client.Do(req); err == nil {
		response.Body.Close()
		t.Fatal("summary ignored its request deadline")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected deadline error: %v", err)
	}
}

func TestAISummaryClientPreservesNegotiatedHTTPProtocols(t *testing.T) {
	for _, h2 := range []bool{true, false} {
		t.Run(fmt.Sprintf("http2=%v", h2), func(t *testing.T) {
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, "summary response")
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()
			shared := server.Client()
			transport := shared.Transport.(*http.Transport)
			transport.ForceAttemptHTTP2 = h2
			if !h2 {
				transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
			}
			response, err := shared.Get(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, response.Body)
			response.Body.Close()
			wanted := response.ProtoMajor
			if h2 && wanted != 2 {
				t.Fatal("fixture did not negotiate HTTP/2")
			}
			// The app's standard transport automatically enables h2 with this
			// flag false. Model that initialized state with the fixture TLS roots.
			transport.ForceAttemptHTTP2 = false
			client := aiSummaryClient(shared)
			defer client.CloseIdleConnections()
			response, err = client.Get(server.URL)
			if err != nil {
				t.Fatalf("cloned summary client lost protocol support: %v", err)
			}
			defer response.Body.Close()
			if response.ProtoMajor != wanted {
				t.Fatalf("protocol changed: %s, wanted HTTP/%d", response.Proto, wanted)
			}
		})
	}
}

func TestResponsesStreamErrorDetails(t *testing.T) {
	cases := []struct {
		name, data string
		want       []string
	}{
		{"top-level", `{"type":"error","code":"ModelResponseError","message":"generation failed","param":"input"}`, []string{"ModelResponseError", "generation failed", "input"}},
		{"nested", `{"type":"error","error":{"code":"RateLimitExceeded","message":"try later","request_id":"body-id"}}`, []string{"RateLimitExceeded", "try later"}},
		{"failed-response", `{"type":"response.failed","response":{"id":"resp-1","error":{"code":"context_length_exceeded","message":"input too long"},"output":[{"text":"PRIVATE_OUTPUT"}],"input":"PRIVATE_INPUT"}}`, []string{"context_length_exceeded", "input too long", "resp-1"}},
		{"incomplete", `{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}}`, []string{"incomplete", "max_output_tokens"}},
		{"message-only", `{"type":"error","error":"provider unavailable"}`, []string{"provider unavailable"}},
		{"no-details", `{"type":"error"}`, []string{"without code or message"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := responsesStreamError([]byte(tc.data), "error", "trace-id").Error()
			for _, part := range append(tc.want, "trace-id") {
				if !strings.Contains(got, part) {
					t.Errorf("missing %q in %s", part, got)
				}
			}
			if strings.Contains(got, "PRIVATE_") || strings.Contains(got, "output_index") {
				t.Fatalf("unrelated payload fields leaked: %s", got)
			}
		})
	}
}

func TestResponsesStreamFailureEvents(t *testing.T) {
	cases := []struct{ name, stream, want string }{
		{"upstream error", "data: {\"type\":\"error\",\"code\":\"ModelResponseError\",\"message\":\"generation failed\"}\n\n", "ModelResponseError"},
		{"event name without space", "event: error\ndata:{\"error\":{\"code\":\"TooManyRequests\",\"message\":\"slow down\"}}\n\n", "TooManyRequests"},
		{"response failed", "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"code\":\"InternalError\",\"message\":\"backend failure\"}}}\n\n", "InternalError"},
		{"response incomplete", "data: {\"type\":\"response.incomplete\",\"response\":{\"incomplete_details\":{\"reason\":\"max_output_tokens\"}}}\n\n", "max_output_tokens"},
		{"EOF after tool", "data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"function_call\",\"call_id\":\"c\",\"name\":\"execute_command\"}}\n\ndata: {\"type\":\"response.function_call_arguments.delta\",\"output_index\":0,\"delta\":\"{}\"}\n\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0}\n\n", "stream ended without response.completed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("X-Tt-Logid", "volc-trace-id")
				fmt.Fprint(w, tc.stream)
			}))
			defer srv.Close()
			result, err := (&App{}).chatCompletionResponses("k", srv.URL, "glm-5.3-flash", map[string]interface{}{}, "test", "", "", srv.Client())
			if err == nil || result != "" {
				t.Fatalf("incomplete response accepted: result=%s error=%v", result, err)
			}
			if !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "volc-trace-id") {
				t.Fatalf("lost diagnosis: %v", err)
			}
		})
	}
}

func TestResponsesCompletedStreamStillSucceeds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"message\"}}\n\ndata: {\"type\":\"response.output_text.delta\",\"output_index\":0,\"delta\":\"hello\"}\n\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0}\n\ndata: {\"type\":\"response.completed\"}\n\n")
	}))
	defer srv.Close()
	result, err := (&App{}).chatCompletionResponses("k", srv.URL, "glm-5.3-flash", map[string]interface{}{}, "test", "", "", srv.Client())
	if err != nil || !strings.Contains(result, "hello") {
		t.Fatalf("completed stream failed: %s, %v", result, err)
	}
}

// Regression: ai:block_start payloads must be snapshots. The SSE parsers
// mutate the block map after emitting block_start (streamed deltas are
// accumulated into it), while Wails serializes the emitted payload on a
// separate goroutine. Handing the live map to emit crashed the app with
// "fatal error: concurrent map iteration and map write".
func TestSnapshotJSONMapIsolatesMutations(t *testing.T) {
	block := map[string]interface{}{
		"type":  "text",
		"text":  "",
		"input": map[string]interface{}{"a": []interface{}{float64(1), "x"}},
	}
	snap := snapshotJSONMap(block)

	// Mutate the original deeply, the way the parsers do after emitting.
	block["text"] = "streamed text"
	block["input"].(map[string]interface{})["a"] = "replaced"
	block["extra"] = map[string]interface{}{"k": "v"}

	if snap["text"] != "" {
		t.Fatalf("snapshot text mutated: %v", snap["text"])
	}
	want := map[string]interface{}{"a": []interface{}{float64(1), "x"}}
	if !reflect.DeepEqual(snap["input"], want) {
		t.Fatalf("snapshot input not isolated: %v", snap["input"])
	}
	if _, ok := snap["extra"]; ok {
		t.Fatal("snapshot gained a key added after snapshotting")
	}
}

func TestSnapshotJSONValueScalarsPassThrough(t *testing.T) {
	for _, c := range []any{nil, "s", float64(3), true} {
		if got := snapshotJSONValue(c); got != c {
			t.Fatalf("scalar changed: %v -> %v", c, got)
		}
	}
}

func TestCopilotPlatformAvailabilityIsDesktopOnly(t *testing.T) {
	for _, test := range []struct {
		platform string
		want     bool
	}{
		{platform: "windows", want: true},
		{platform: "darwin", want: true},
		{platform: "linux", want: true},
		{platform: "android", want: false},
		{platform: "ios", want: false},
		{platform: "freebsd", want: false},
	} {
		t.Run(test.platform, func(t *testing.T) {
			if got := copilotPlatformSupported(test.platform); got != test.want {
				t.Fatalf("copilotPlatformSupported(%q) = %v, want %v", test.platform, got, test.want)
			}
		})
	}
}

type chatGPTTestSecrets map[string]string

func (s chatGPTTestSecrets) Get(key string) (string, error) {
	value, ok := s[key]
	if !ok {
		return "", credentials.ErrKeychainNotFound
	}
	return value, nil
}

func (s chatGPTTestSecrets) Set(key, value string) error {
	s[key] = value
	return nil
}

func (s chatGPTTestSecrets) Delete(key string) error {
	delete(s, key)
	return nil
}

func TestChatCompletionChatGPTPlanUsesAccountTokenAndRestrictedPayload(t *testing.T) {
	var sent map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer account-access" {
			t.Errorf("Authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", sseContentType)
		fmt.Fprint(w, "data: {\"type\":\"response.completed\"}\n\n")
	}))
	defer server.Close()

	secrets := chatGPTTestSecrets{}
	accountID, err := siwc.SaveAccount(secrets, siwc.Account{
		ClientID: "client-id", Subject: "subject", AccessToken: "account-access",
		RefreshToken: "refresh-token", IDToken: "id-token", TokenType: "Bearer",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: siwc.RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := siwc.NewManagerWithEndpoints(secrets, server.Client(), nil, siwc.Endpoints{
		Responses: server.URL + "/v1/responses",
	})
	app := &App{chatGPTManager: manager}

	neutral := map[string]interface{}{
		"system":      "Act as a careful terminal assistant.",
		"max_tokens":  4096,
		"temperature": 0.2,
		"messages": []interface{}{
			map[string]interface{}{"role": "user", "content": "inspect this"},
			map[string]interface{}{"role": "assistant", "content": []interface{}{
				map[string]interface{}{"type": "tool_use", "id": "call_1", "name": "execute_command", "input": map[string]interface{}{"command": "pwd"}},
			}},
			map[string]interface{}{"role": "user", "content": []interface{}{
				map[string]interface{}{"type": "tool_result", "tool_use_id": "call_1", "content": "C:/repo"},
			}},
		},
		"tools": []interface{}{
			map[string]interface{}{"name": "execute_command", "description": "Run a local command", "input_schema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{"command": map[string]interface{}{"type": "string"}}}},
		},
	}
	requestJSON, err := json.Marshal(neutral)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ChatCompletion(accountID, "", "gpt-account-model", string(requestJSON), "chatgpt", "test-agent", "", "session", ""); err != nil {
		t.Fatalf("ChatCompletion() error = %v", err)
	}

	if sent["model"] != "gpt-account-model" || sent["stream"] != true || sent["store"] != false {
		t.Fatalf("request model/stream/store = %v/%v/%v", sent["model"], sent["stream"], sent["store"])
	}
	if sent["instructions"] != "Act as a careful terminal assistant." {
		t.Fatalf("instructions = %v", sent["instructions"])
	}
	for _, unsupported := range []string{"max_output_tokens", "temperature", "tools", "tool_choice", "previous_response_id"} {
		if _, ok := sent[unsupported]; ok {
			t.Errorf("unsupported top-level field %q was sent", unsupported)
		}
	}
	input, ok := sent["input"].([]interface{})
	if !ok || len(input) != 4 {
		t.Fatalf("input = %#v, want additional_tools plus three history items", sent["input"])
	}
	toolItem, ok := input[0].(map[string]interface{})
	if !ok || toolItem["type"] != "additional_tools" || toolItem["role"] != "developer" {
		t.Fatalf("first input item = %#v, want developer additional_tools", input[0])
	}
	toolDefs, ok := toolItem["tools"].([]interface{})
	if !ok || len(toolDefs) != 1 {
		t.Fatalf("additional_tools.tools = %#v", toolItem["tools"])
	}
	if !strings.Contains(fmt.Sprint(input), "function_call_output") || !strings.Contains(fmt.Sprint(input), "function_call") {
		t.Errorf("tool-call history was not preserved in input: %#v", input)
	}
}

func TestSummarizeAIContextChatGPTUsesStatelessStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer account-access" {
			t.Errorf("Authorization = %q", got)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if body["stream"] != true || body["store"] != false {
			t.Errorf("stream/store = %v/%v", body["stream"], body["store"])
		}
		for _, key := range []string{"tools", "tool_choice", "max_output_tokens", "temperature"} {
			if _, ok := body[key]; ok {
				t.Errorf("unsupported summary field %q was sent", key)
			}
		}
		input, ok := body["input"].([]interface{})
		if !ok || len(input) != 2 {
			t.Errorf("input = %#v, want two history messages", body["input"])
		}
		w.Header().Set("Content-Type", sseContentType)
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Summary preserved.\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\"}\n\n")
	}))
	defer server.Close()

	secrets := chatGPTTestSecrets{}
	accountID, err := siwc.SaveAccount(secrets, siwc.Account{
		ClientID: "client-id", Subject: "subject", AccessToken: "account-access",
		RefreshToken: "refresh-token", IDToken: "id-token", TokenType: "Bearer",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: siwc.RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := siwc.NewManagerWithEndpoints(secrets, server.Client(), nil, siwc.Endpoints{
		Responses: server.URL + "/v1/responses",
	})
	app := &App{chatGPTManager: manager}
	neutral, err := json.Marshal(map[string]interface{}{
		"system": "summarize the prior context",
		"messages": []interface{}{
			map[string]interface{}{"role": "user", "content": "history"},
			map[string]interface{}{"role": "user", "content": "summary instruction"},
		},
		"tools": []interface{}{
			map[string]interface{}{"name": "execute_command", "description": "local command", "input_schema": map[string]interface{}{"type": "object"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := app.SummarizeAIContext(accountID, "", "gpt-account-model", "chatgpt", "test-agent", "", "request-id", string(neutral), "", "")
	if err != nil {
		t.Fatalf("SummarizeAIContext() error = %v", err)
	}
	if !strings.Contains(got, "Summary preserved") {
		t.Fatalf("summary = %q", got)
	}
}

// TestChatCompletionConnectivityProbe verifies the settings dialog's
// connection test (issue #1738): with the probe marker set, ChatCompletion
// succeeds on the first well-formed stream event without waiting for the
// stream to complete, reports a leading in-stream error, and never forwards
// the marker key upstream.
func TestChatCompletionConnectivityProbe(t *testing.T) {
	// streamingHandler writes the given SSE lines, flushes, then blocks until
	// the client disconnects — a probe must return before the handler does.
	streamingHandler := func(lines ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if body, err := io.ReadAll(r.Body); err == nil && strings.Contains(string(body), "_uniterm_connectivity_probe") {
				t.Errorf("connectivity probe marker leaked to the upstream request body: %s", body)
			}
			w.Header().Set("Content-Type", sseContentType)
			for _, line := range lines {
				fmt.Fprint(w, line+"\n\n")
			}
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}
	}
	probeJSON := fmt.Sprintf(`{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"hi"}],"%s":true}`, connectivityProbeMarker)

	for _, tc := range []struct {
		protocol string
		lines    []string
		wantErr  string
	}{
		{
			protocol: "anthropic",
			lines:    []string{`data: {"type":"message_start","message":{"role":"assistant"}}`},
		},
		{
			protocol: "openai",
			lines:    []string{`data: {"choices":[{"delta":{"content":""}}]}`},
		},
		{
			protocol: "responses",
			lines:    []string{`data: {"type":"response.created"}`},
		},
		{
			protocol: "anthropic",
			lines:    []string{`data: {"type":"error","error":{"message":"boom"}}`},
			wantErr:  `stream error: boom`,
		},
		{
			protocol: "openai",
			lines:    []string{`data: {"error":{"message":"boom"}}`},
			wantErr:  `stream error: boom`,
		},
		{
			protocol: "responses",
			lines:    []string{`data: {"type":"response.failed","response":{"error":{"message":"boom"}}}`},
			wantErr:  `boom`,
		},
	} {
		t.Run(tc.protocol+"/"+fmt.Sprint(len(tc.lines))+"/"+tc.wantErr, func(t *testing.T) {
			srv := httptest.NewServer(streamingHandler(tc.lines...))
			defer srv.Close()
			app := &App{}
			_, err := app.ChatCompletion("k", srv.URL, "m", probeJSON, tc.protocol, "test", "", "", "")
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("probe should succeed on the first stream event, got: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("probe error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

// TestChatCompletionProbeTimesOutOnSilentUpstream verifies the probe still
// honors the request timeout when the upstream returns 200 but never sends a
// stream event.
func TestChatCompletionProbeTimesOutOnSilentUpstream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sseContentType)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	app := &App{}
	probeJSON := fmt.Sprintf(`{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"hi"}],"%s":true,"request_timeout_seconds":1,"retry_count":0}`, connectivityProbeMarker)
	_, err := app.ChatCompletion("k", srv.URL, "m", probeJSON, "anthropic", "test", "", "", "")
	if err == nil {
		t.Fatal("probe should fail when the upstream never streams an event")
	}
	if !strings.Contains(err.Error(), "AI_REQUEST_TIMEOUT") {
		t.Fatalf("probe error = %v, want AI_REQUEST_TIMEOUT", err)
	}
}
func retrySuccessStream(protocol string) string {
	switch protocol {
	case "anthropic":
		return "data: {\"type\":\"message_stop\"}\n\n"
	case "responses":
		return "data: {\"type\":\"response.completed\"}\n\n"
	default:
		return "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"
	}
}

func retryChat(app *App, baseURL, protocol, id string, count, interval, timeout int) (string, error) {
	body := fmt.Sprintf(`{"messages":[{"role":"user","content":"hi"}],"system":"sys","tools":[],"max_tokens":16,"client_request_id":%q,"retry_count":%d,"retry_interval_seconds":%d,"request_timeout_seconds":%d}`, id, count, interval, timeout)
	return app.ChatCompletion("key", baseURL, "model", body, protocol, "retry-test", "", "session", "x-session")
}

func TestAIRequestRetryHTTPAndBody(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "responses", "copilot"} {
		for _, status := range []int{429, 503, 400, 401} {
			t.Run(fmt.Sprintf("%s/%d", protocol, status), func(t *testing.T) {
				var calls atomic.Int32
				var original atomic.Value
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body, _ := io.ReadAll(r.Body)
					var parsed map[string]interface{}
					if err := json.Unmarshal(body, &parsed); err != nil {
						t.Error(err)
					}
					for _, key := range []string{"client_request_id", "retry_count", "retry_interval_seconds", "request_timeout_seconds"} {
						if _, exists := parsed[key]; exists {
							t.Errorf("internal metadata leaked: %s", key)
						}
					}
					if n := calls.Add(1); n == 1 {
						original.Store(string(body))
						w.WriteHeader(status)
						fmt.Fprint(w, `{"error":{"message":"failure"}}`)
						return
					}
					if original.Load() != string(body) {
						t.Errorf("retry body changed: %s -> %s", original.Load(), body)
					}
					if protocol == "copilot" {
						fmt.Fprint(w, retrySuccessStream("openai"))
					} else {
						if r.Header.Get("x-session") != "session" {
							t.Error("session header changed")
						}
						fmt.Fprint(w, retrySuccessStream(protocol))
					}
				}))
				defer server.Close()
				app := &App{}
				key := "key"
				if protocol == "copilot" {
					app = copilotTimeoutTestApp(t, server.URL)
					key = "test"
				}
				body := `{"messages":[{"role":"user","content":"hi"}],"client_request_id":"http-test","retry_count":2,"retry_interval_seconds":0,"request_timeout_seconds":2}`
				_, err := app.ChatCompletion(key, server.URL, "model", body, protocol, "test", "", "session", "x-session")
				want := int32(1)
				if status == 429 || status == 503 {
					want = 2
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil {
					t.Fatal("permanent HTTP failure succeeded")
				}
				if calls.Load() != want {
					t.Fatalf("attempts = %d, want %d", calls.Load(), want)
				}
			})
		}
	}
}

func TestAIRequestRetryCopilotPreparation(t *testing.T) {
	for _, failure := range []string{"auth", "models", "inference"} {
		t.Run(failure, func(t *testing.T) {
			var authCalls, modelCalls, inferenceCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["model"] != "resolved-model" {
					t.Errorf("model changed: %v", body["model"])
				}
				if inferenceCalls.Add(1) == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				fmt.Fprint(w, retrySuccessStream("openai"))
			}))
			defer server.Close()
			authClient := &http.Client{Transport: llmRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				var body string
				switch req.URL.Path {
				case "/copilot_internal/v2/token":
					authCalls.Add(1)
					if failure == "auth" {
						return nil, io.ErrUnexpectedEOF
					}
					body = fmt.Sprintf(`{"token":"test-token","api":%q,"expires_at":%d}`, server.URL, time.Now().Add(time.Hour).Unix())
				case "/models":
					modelCalls.Add(1)
					if failure == "models" {
						return nil, io.ErrUnexpectedEOF
					}
					body = `{"data":[{"id":"resolved-model"}]}`
				default:
					t.Errorf("unexpected authentication request: %s", req.URL.Path)
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			app := copilotTimeoutTestApp(t, server.URL)
			secrets := chatGPTTestSecrets{"copilot/account/test": `{"id":"test","githubToken":"test-oauth"}`}
			app.copilotManager = copilot.NewManager(secrets, authClient, nil)
			body := `{"messages":[{"role":"user","content":"hi"}],"retry_count":2,"retry_interval_seconds":0}`
			_, err := app.ChatCompletion("test", "", "auto", body, "copilot", "test", "", "", "")
			if authCalls.Load() != 1 {
				t.Fatalf("authentication replayed: %d calls", authCalls.Load())
			}
			if failure == "inference" {
				if err != nil || modelCalls.Load() != 1 || inferenceCalls.Load() != 2 {
					t.Fatalf("inference retry changed preparation: models=%d inference=%d err=%v", modelCalls.Load(), inferenceCalls.Load(), err)
				}
			} else if err == nil || modelCalls.Load() > 1 || inferenceCalls.Load() != 0 {
				t.Fatalf("preparation retried: models=%d inference=%d err=%v", modelCalls.Load(), inferenceCalls.Load(), err)
			}
		})
	}
}

func TestAIRequestRetryLimit(t *testing.T) {
	for _, count := range []int{0, 2} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(503)
		}))
		_, err := retryChat(&App{}, server.URL, "anthropic", "limit", count, 0, 2)
		server.Close()
		if err == nil || calls.Load() != int32(count+1) {
			t.Fatalf("count %d: attempts=%d, err=%v", count, calls.Load(), err)
		}
	}
}

func TestAIRequestRetryIndependentAttemptTimeout(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "responses", "copilot"} {
		for _, opened := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opened=%t", protocol, opened), func(t *testing.T) {
				t.Parallel()
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					if calls.Add(1) == 1 {
						if opened {
							fmt.Fprint(w, ": heartbeat\n\n")
							w.(http.Flusher).Flush()
						}
						<-r.Context().Done()
						return
					}
					fmt.Fprint(w, retrySuccessStream(protocol))
				}))
				defer server.Close()
				app := &App{}
				key := "key"
				if protocol == "copilot" {
					app, key = copilotTimeoutTestApp(t, server.URL), "test"
				}
				body := `{"messages":[{"role":"user","content":"hi"}],"client_request_id":"timeout","retry_count":1,"retry_interval_seconds":0,"request_timeout_seconds":1}`
				start := time.Now()
				_, err := app.ChatCompletion(key, server.URL, "model", body, protocol, "test", "", "", "")
				if err != nil || calls.Load() != 2 {
					t.Fatalf("second attempt did not get a fresh timeout: attempts=%d, err=%v", calls.Load(), err)
				}
				if elapsed := time.Since(start); elapsed < time.Second || elapsed > 4*time.Second {
					t.Fatalf("elapsed %v, want one timed-out attempt then success", elapsed)
				}
			})
		}
	}
}

func TestAIRequestRetryPartialOutputNeverReplays(t *testing.T) {
	streams := map[string][]string{
		"anthropic": {
			`{"type":"content_block_start","content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","delta":{"type":"text_delta","text":"partial"}}`,
			`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"hmm"}}`,
			`{"type":"content_block_delta","delta":{"type":"signature_delta","signature":"sig"}}`,
			`{"type":"content_block_start","content_block":{"type":"tool_use","id":"tool","name":"run","input":{}}}`,
			`{"type":"future_content","data":{}}`,
		},
		"openai": {
			`{"choices":[{"delta":{"content":"partial"}}]}`,
			`{"choices":[{"delta":{"reasoning_content":"hmm"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"tool","function":{"name":"run","arguments":"{"}}]}}]}`,
			`{"choices":[{"delta":{"unknown_content":{"foo":1}}}]}`,
			`{"choices":[{"delta":{},"logprobs":{"content":[{"token":"hidden","logprob":-0.1}]}}]}`,
		},
		"responses": {
			`{"type":"response.output_text.delta","delta":"partial"}`,
			`{"type":"response.reasoning_summary_text.delta","delta":"hmm"}`,
			`{"type":"response.output_item.added","item":{"type":"function_call","call_id":"tool","name":"run"}}`,
			`{"type":"response.function_call_arguments.delta","delta":"{"}`,
			`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
		},
	}
	streams["copilot"] = streams["openai"]
	for protocol, payloads := range streams {
		for index, payload := range payloads {
			t.Run(fmt.Sprintf("%s/%d", protocol, index), func(t *testing.T) {
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					// Clean EOF without the terminal event is still an interrupted stream.
					fmt.Fprintf(w, "data: %s\n\n", payload)
				}))
				defer server.Close()
				app, key := &App{}, "key"
				if protocol == "copilot" {
					app, key = copilotTimeoutTestApp(t, server.URL), "test"
				}
				body := `{"messages":[{"role":"user","content":"hi"}],"client_request_id":"partial","retry_count":2,"retry_interval_seconds":0}`
				result, err := app.ChatCompletion(key, server.URL, "model", body, protocol, "test", "", "", "")
				if err == nil || result != "" || calls.Load() != 1 {
					t.Fatalf("interrupted output replayed or returned tools: calls=%d result=%s err=%v", calls.Load(), result, err)
				}
			})
		}
	}
}

func TestAIRequestRetryCancelWaitAndIdentity(t *testing.T) {
	app := &App{}
	state, cleanup, err := app.newAIRequest(map[string]interface{}{"client_request_id": "one", "retry_count": float64(2), "retry_interval_seconds": float64(60)})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	other, cleanupOther, err := app.newAIRequest(map[string]interface{}{"client_request_id": "two"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanupOther()
	if _, _, err := app.newAIRequest(map[string]interface{}{"client_request_id": "one"}); err == nil {
		t.Fatal("duplicate request ID replaced an active request")
	}
	attempted := make(chan struct{})
	done := make(chan error, 1)
	var calls atomic.Int32
	go func() {
		_, err := state.run(app, func() (string, error) {
			calls.Add(1)
			close(attempted)
			return "", upstreamError(503, nil, false)
		})
		done <- err
	}()
	<-attempted
	app.CancelAIRequest("one")
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || calls.Load() != 1 {
			t.Fatalf("wait cancellation failed: calls=%d err=%v", calls.Load(), err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not interrupt retry wait")
	}
	if other.ctx.Err() != nil {
		t.Fatal("cancel crossed request identities")
	}
	app.CancelChatStream()
	if !errors.Is(other.ctx.Err(), context.Canceled) {
		t.Fatal("legacy cancellation did not target latest request")
	}
	app.CancelAIRequest("missing")
}

func TestAIRequestRetryHTTPCancelWait(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			responded := make(chan struct{})
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				number := calls.Add(1)
				w.WriteHeader(503)
				w.(http.Flusher).Flush()
				if number == 1 {
					close(responded)
				}
			}))
			defer server.Close()
			app := &App{}
			done := make(chan error, 1)
			go func() {
				_, err := retryChat(app, server.URL, "anthropic", "waiting", 2, 60, 2)
				done <- err
			}()
			<-responded
			if legacy {
				app.CancelChatStream()
			} else {
				app.CancelAIRequest("waiting")
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) || calls.Load() != 1 {
					t.Fatalf("HTTP retry wait not cancelled: calls=%d err=%v", calls.Load(), err)
				}
			case <-time.After(time.Second):
				t.Fatal("cancellation waited for retry interval")
			}
		})
	}
}

func TestAIRequestRetryPermanentStreamErrors(t *testing.T) {
	for _, protocol := range []string{"anthropic", "openai", "responses", "copilot"} {
		t.Run(protocol, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				fmt.Fprint(w, "data: {\"type\":\"error\",\"error\":{\"message\":\"invalid parameter\"}}\n\n")
			}))
			defer server.Close()
			app, key := &App{}, "key"
			if protocol == "copilot" {
				app, key = copilotTimeoutTestApp(t, server.URL), "test"
			}
			_, err := app.ChatCompletion(key, server.URL, "model", `{"messages":[{"role":"user","content":"hi"}],"retry_count":2,"retry_interval_seconds":0}`, protocol, "test", "", "", "")
			if err == nil || calls.Load() != 1 {
				t.Fatalf("permanent stream error replayed: calls=%d err=%v", calls.Load(), err)
			}
		})
	}
}

func TestAIRequestRetryClassification(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{context.Canceled, false}, {aiTimeoutError{}, true},
		{upstreamError(429, nil, false), true}, {upstreamError(500, nil, false), true},
		{upstreamError(400, []byte("HTTP 503"), false), false},
		{errors.New("HTTP 503: not structured"), false},
		{io.ErrUnexpectedEOF, true}, {syscall.ECONNRESET, true},
		{&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, false},
		{tls.RecordHeaderError{}, false}, {x509.HostnameError{}, false},
		{&json.SyntaxError{}, false},
	} {
		if got := aiRetryable(tc.err); got != tc.want {
			t.Errorf("aiRetryable(%T)=%v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestAIRequestRetryMetadataAndObservation(t *testing.T) {
	app := &App{}
	state, cleanup, err := app.newAIRequest(map[string]interface{}{"client_request_id": "x", "retry_count": float64(5), "retry_interval_seconds": float64(0), "request_timeout_seconds": float64(7)})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if state.timeout != 7*time.Second || state.maxRetries != 5 || state.interval != 0 {
		t.Fatalf("bad state: %+v", state)
	}
	for _, protocol := range []string{"anthropic", "openai", "responses"} {
		s := &aiRequestState{}
		payload := map[string]string{"anthropic": `{"type":"message_start","message":{"role":"assistant","content":[]}}`, "openai": `{"choices":[{"delta":{"role":"assistant","content":""}}]}`, "responses": `{"type":"response.created","response":{"output":[]}}`}[protocol]
		s.observe(protocol, payload)
		if s.outputObserved {
			t.Fatalf("%s metadata counted as output", protocol)
		}
		s.observe(protocol, "{malformed")
		s.observe(protocol, payload)
		if !s.outputObserved {
			t.Fatal("observation is not monotonic")
		}
	}
	for _, value := range []interface{}{nil, float64(-1), float64(1.5), float64(11), "5"} {
		body := map[string]interface{}{"retry_count": value}
		if aiRetryInteger(body, "retry_count", 0, 10) != 0 || len(body) != 0 {
			t.Errorf("invalid retry count was not consumed: %v", value)
		}
	}
	if !strings.Contains(aiTimeoutError{}.Error(), "AI_REQUEST_TIMEOUT") {
		t.Fatal("timeout display contract changed")
	}
}

func TestBuildModelFetchURLs(t *testing.T) {
	cases := []struct {
		name     string
		base     string
		protocol string
		want     []string
	}{
		{
			name:     "origin only",
			base:     "https://api.siliconflow.cn",
			protocol: "openai",
			want:     []string{"https://api.siliconflow.cn/v1/models"},
		},
		{
			name:     "v1 suffix",
			base:     "https://api.openai.com/v1",
			protocol: "openai",
			want:     []string{"https://api.openai.com/v1/models"},
		},
		{
			name:     "non-v1 version segment",
			base:     "https://open.bigmodel.cn/api/coding/paas/v4",
			protocol: "openai",
			want: []string{
				"https://open.bigmodel.cn/api/coding/paas/v4/models",
				"https://open.bigmodel.cn/api/coding/paas/v4/v1/models",
			},
		},
		{
			name:     "baidu qianfan payg",
			base:     "https://qianfan.baidubce.com/v2",
			protocol: "openai",
			want: []string{
				"https://qianfan.baidubce.com/v2/models",
				"https://qianfan.baidubce.com/v2/v1/models",
				"https://qianfan.baidubce.com/v1/models",
			},
		},
		{
			name:     "baidu qianfan token plan",
			base:     "https://qianfan.baidubce.com/v2/tokenplan/personal",
			protocol: "openai",
			want: []string{
				"https://qianfan.baidubce.com/v2/tokenplan/personal/v1/models",
				"https://qianfan.baidubce.com/v2/tokenplan/personal/models",
				"https://qianfan.baidubce.com/v1/models",
			},
		},
		{
			name:     "baidu qianfan anthropic plan alias",
			base:     "https://qianfan.baidubce.com/anthropic/tokenplan/personal",
			protocol: "anthropic",
			want: []string{
				"https://qianfan.baidubce.com/anthropic/tokenplan/personal/v1/models",
				"https://qianfan.baidubce.com/anthropic/tokenplan/personal/models",
				"https://qianfan.baidubce.com/v2/tokenplan/personal/models",
				"https://qianfan.baidubce.com/v1/models",
			},
		},
		{
			name:     "ark coding plan does not probe payg root",
			base:     "https://ark.cn-beijing.volces.com/api/coding",
			protocol: "anthropic",
			want: []string{
				"https://ark.cn-beijing.volces.com/api/coding/v1/models",
				"https://ark.cn-beijing.volces.com/api/coding/models",
			},
		},
		{
			name:     "ark agent plan openai",
			base:     "https://ark.cn-beijing.volces.com/api/plan/v3",
			protocol: "openai",
			want: []string{
				"https://ark.cn-beijing.volces.com/api/plan/v3/models",
				"https://ark.cn-beijing.volces.com/api/plan/v3/v1/models",
			},
		},
		{
			name:     "ark agent plan anthropic",
			base:     "https://ark.cn-beijing.volces.com/api/plan",
			protocol: "anthropic",
			want: []string{
				"https://ark.cn-beijing.volces.com/api/plan/v1/models",
				"https://ark.cn-beijing.volces.com/api/plan/models",
			},
		},
		{
			name:     "anthropic compat suffix",
			base:     "https://api.minimax.cn/anthropic",
			protocol: "anthropic",
			want: []string{
				"https://api.minimax.cn/anthropic/v1/models",
				"https://api.minimax.cn/v1/models",
				"https://api.minimax.cn/models",
			},
		},
		{
			name:     "full endpoint url",
			base:     "https://proxy.example.com/v1/chat/completions",
			protocol: "openai",
			want:     []string{"https://proxy.example.com/v1/models"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildModelFetchURLs(tc.base, tc.protocol)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("buildModelFetchURLs(%q) = %v, want %v", tc.base, got, tc.want)
			}
		})
	}
}

func TestFetchModelListFallsBackAcrossCandidates(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/anthropic/v1/models":
			http.NotFound(w, r)
		case "/v1/models":
			if r.Header.Get("x-api-key") != "secret" || r.Header.Get("anthropic-version") == "" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			writeJSONResponse(w, map[string]any{
				"data": []map[string]string{{"id": "claude-x", "display_name": "Claude X"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	models, err := fetchModelList(context.Background(), srv.Client(), "secret", srv.URL+"/anthropic", "anthropic")
	if err != nil {
		t.Fatalf("fetchModelList: %v", err)
	}
	if len(models) != 1 || models[0].ID != "claude-x" || models[0].DisplayName != "Claude X" {
		t.Fatalf("unexpected models: %+v", models)
	}
	if len(paths) < 2 || paths[0] != "/anthropic/v1/models" || paths[1] != "/v1/models" {
		t.Fatalf("unexpected probe order: %v", paths)
	}
}

func TestFetchModelListAnthropicRetriesWithBearer(t *testing.T) {
	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/coding/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-api-key") != "" {
			auths = append(auths, "x-api-key")
			http.Error(w, "invalid api key", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") == "Bearer tok" {
			auths = append(auths, "bearer")
			writeJSONResponse(w, map[string]any{
				"data": []map[string]string{{"id": "ark-code-latest"}},
			})
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	models, err := fetchModelList(context.Background(), srv.Client(), "tok", srv.URL+"/api/coding", "anthropic")
	if err != nil {
		t.Fatalf("fetchModelList: %v", err)
	}
	if len(models) != 1 || models[0].ID != "ark-code-latest" {
		t.Fatalf("unexpected models: %+v", models)
	}
	if !reflect.DeepEqual(auths, []string{"x-api-key", "bearer"}) {
		t.Fatalf("auth sequence = %v", auths)
	}
}

func TestFetchModelListParsesCatalogModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		writeJSONResponse(w, map[string]any{
			"models": []map[string]any{
				{"slug": "glm-4.7"},
				{"id": "qwen", "name": "Qwen"},
				{"name": "models/gemini-x"},
				{"name": "not-a-model-id"},
				{"slug": 12, "id": nil},
			},
		})
	}))
	defer srv.Close()

	models, err := fetchModelList(context.Background(), srv.Client(), "key", srv.URL, "openai")
	if err != nil {
		t.Fatalf("fetchModelList: %v", err)
	}
	gotIDs := make([]string, 0, len(models))
	for _, model := range models {
		gotIDs = append(gotIDs, model.ID)
	}
	wantIDs := []string{"gemini-x", "glm-4.7", "qwen"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("ids = %v, want %v", gotIDs, wantIDs)
	}
	for _, model := range models {
		if model.ID == "qwen" && model.DisplayName != "Qwen" {
			t.Fatalf("qwen display name = %q", model.DisplayName)
		}
	}
}

func TestFetchModelListPaginatesAnthropic(t *testing.T) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		queries = append(queries, r.URL.RawQuery)
		switch r.URL.Query().Get("after_id") {
		case "":
			writeJSONResponse(w, map[string]any{
				"data":     []map[string]string{{"id": "model-00"}, {"id": "model-01"}},
				"has_more": true,
				"last_id":  "model-01",
			})
		case "model-01":
			if r.URL.Query().Get("limit") == "1000" {
				http.Error(w, "limit too large", http.StatusBadRequest)
				return
			}
			writeJSONResponse(w, map[string]any{
				"data":     []map[string]string{{"id": "model-02"}, {"id": "model-01"}},
				"has_more": false,
				"last_id":  "model-02",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	models, err := fetchModelList(context.Background(), srv.Client(), "key", srv.URL, "anthropic")
	if err != nil {
		t.Fatalf("fetchModelList: %v", err)
	}
	if len(models) != 3 || models[0].ID != "model-00" || models[2].ID != "model-02" {
		t.Fatalf("unexpected models: %+v", models)
	}
	if len(queries) != 3 ||
		queries[0] != "" ||
		queries[1] != "after_id=model-01&limit=1000" ||
		queries[2] != "after_id=model-01&limit=100" {
		t.Fatalf("unexpected page queries: %v", queries)
	}
}

func TestFetchModelListBaiduPaygUsesV1Catalog(t *testing.T) {
	var paths []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/v2/models":
			return textResponse(r, http.StatusForbidden, `{"code":"AccessDenied"}`), nil
		case "/v2/v1/models":
			return textResponse(r, http.StatusNotFound, `not found`), nil
		case "/v1/models":
			return textResponse(r, http.StatusOK, `{"data":[{"id":"deepseek-v4-flash","name":"Baidu Qianfan: DeepSeek-V4-Flash"}]}`), nil
		default:
			return textResponse(r, http.StatusNotFound, `not found`), nil
		}
	})}

	models, err := fetchModelList(context.Background(), client, "key", "https://qianfan.baidubce.com/v2", "openai")
	if err != nil {
		t.Fatalf("fetchModelList: %v", err)
	}
	if len(models) != 1 || models[0].ID != "deepseek-v4-flash" || models[0].DisplayName != "Baidu Qianfan: DeepSeek-V4-Flash" {
		t.Fatalf("unexpected models: %+v", models)
	}
	wantPaths := []string{"/v2/models", "/v2/v1/models", "/v1/models"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("paths = %v, want %v", paths, wantPaths)
	}
}

func TestFetchModelListArkAgentPlanDoesNotProbeOtherPlans(t *testing.T) {
	var requested []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		return textResponse(r, http.StatusNotFound, `not found`), nil
	})}

	if _, err := fetchModelList(context.Background(), client, "key", "https://ark.cn-beijing.volces.com/api/plan/v3", "openai"); err == nil {
		t.Fatal("expected Agent Plan fetch to fail without a models endpoint")
	}
	for _, endpoint := range requested {
		if strings.Contains(endpoint, "/api/coding") || strings.Contains(endpoint, "/api/v3") {
			t.Fatalf("Agent Plan must not probe other billing endpoints: %v", requested)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func textResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
		Request:    req,
	}
}

func writeJSONResponse(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
