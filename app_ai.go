package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	stdsync "sync"
	"syscall"
	"time"

	_ "golang.org/x/image/webp" // registered for image.DecodeConfig
	"image"
	_ "image/gif"  // registered for image.DecodeConfig
	_ "image/jpeg" // registered for image.DecodeConfig
	_ "image/png"  // registered for image.DecodeConfig

	"github.com/mattn/go-ieproxy"
	"github.com/ys-ll/uniterm/backend/ai/copilot"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/ai/mcpclient"
	"github.com/ys-ll/uniterm/backend/ai/siwc"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/backend/sync"
)

// llmProxy is the Proxy function for the shared LLM transport. It resolves
// the OS system proxy (Windows registry / macOS system config, including PAC
// scripts) and falls back to the HTTP_PROXY/HTTPS_PROXY environment
// variables — http.ProxyFromEnvironment alone misses users who enable
// "system proxy" mode in tools like Clash, which never sets env vars.
// ieproxy caches the system config on first read, so refresh it periodically
// via ReloadConf to pick up toggles made while the app is running.
// ReloadConf is not goroutine-safe, so all access is serialized here.
const llmProxyRefreshInterval = 30 * time.Second

const (
	defaultAIRequestTimeoutSeconds = 600
	maxAIRequestTimeoutSeconds     = 86400
)

func aiRequestTimeout(body map[string]interface{}) time.Duration {
	seconds, ok := body["request_timeout_seconds"].(float64)
	delete(body, "request_timeout_seconds")
	if !ok || seconds < 1 || seconds > maxAIRequestTimeoutSeconds || seconds != float64(int(seconds)) {
		seconds = defaultAIRequestTimeoutSeconds
	}
	return time.Duration(int(seconds)) * time.Second
}

var (
	llmProxyMu      stdsync.Mutex
	llmProxyFn      func(*http.Request) (*url.URL, error)
	llmProxyRefresh time.Time
)

func normalizeToolInput(input interface{}) map[string]interface{} {
	if obj, ok := input.(map[string]interface{}); ok && obj != nil {
		return obj
	}
	if s, ok := input.(string); ok {
		var obj map[string]interface{}
		if json.Unmarshal([]byte(s), &obj) == nil && obj != nil {
			return obj
		}
	}
	return map[string]interface{}{}
}

// A stream's malformed/truncated arguments must not become an executable {}.
func parseAIStreamToolInput(input interface{}) (map[string]interface{}, error) {
	if input == nil {
		return map[string]interface{}{}, nil
	}
	if object, ok := input.(map[string]interface{}); ok && object != nil {
		return object, nil
	}
	if raw, ok := input.(string); ok {
		if strings.TrimSpace(raw) == "" {
			return map[string]interface{}{}, nil
		}
		var object map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &object); err != nil {
			return nil, fmt.Errorf("decode streamed tool arguments: %w", err)
		}
		if object != nil {
			return object, nil
		}
	}
	return nil, errors.New("streamed tool arguments must be an object")
}

func llmProxy(req *http.Request) (*url.URL, error) {
	llmProxyMu.Lock()
	defer llmProxyMu.Unlock()
	if llmProxyFn == nil || time.Since(llmProxyRefresh) >= llmProxyRefreshInterval {
		ieproxy.ReloadConf()
		llmProxyFn = ieproxy.GetProxyFunc()
		llmProxyRefresh = time.Now()
	}
	return llmProxyFn(req)
}

// llmDirectClient returns the package-level client for the "direct" proxy
// selection. Proxy is deliberately nil: direct means bypassing the system
// proxy AND the HTTP(S)_PROXY env vars. Separate from the system-proxy pool
// so both connection caches stay warm independently.
var (
	llmDirectOnce            stdsync.Once
	llmDirectShared          *http.Client
	llmDirectInferenceOnce   stdsync.Once
	llmDirectInferenceShared *http.Client
)

func llmDirectClient() *http.Client {
	llmDirectOnce.Do(func() {
		llmDirectShared = &http.Client{Transport: &http.Transport{
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			ExpectContinueTimeout: 2 * time.Second,
		}}
	})
	return llmDirectShared
}

func llmDirectInferenceClient() *http.Client {
	llmDirectInferenceOnce.Do(func() {
		llmDirectInferenceShared = aiSummaryClient(llmDirectClient())
	})
	return llmDirectInferenceShared
}

// llmHTTPClient returns the reusable system-proxy client with the standard
// response-header deadline. Inference keeps a separate cloned connection pool.
func (a *App) llmHTTPClient() *http.Client {
	a.httpClientOnce.Do(func() {
		tr := &http.Transport{
			Proxy:                 llmProxy,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			ExpectContinueTimeout: 2 * time.Second,
		}
		a.httpClient = &http.Client{Transport: tr}
	})
	return a.httpClient
}

// injectCacheControl adds ephemeral cache_control breakpoints on the
// static system prompt and tools array so Anthropic's prompt caching
// beta actually caches them across turns. Without this the
// prompt-caching-2024-07-31 header is sent but the request body has
// no breakpoints, so every turn re-ships and re-bills the static
// prefix (~3 KB in typical Claude Code sessions). F-303.
func injectCacheControl(reqBody map[string]interface{}) {
	if sys, ok := reqBody["system"].(string); ok && sys != "" {
		reqBody["system"] = []map[string]interface{}{{
			"type":          "text",
			"text":          sys,
			"cache_control": map[string]string{"type": "ephemeral"},
		}}
	}
	if tools, ok := reqBody["tools"].([]interface{}); ok && len(tools) > 0 {
		if last, ok := tools[len(tools)-1].(map[string]interface{}); ok {
			last["cache_control"] = map[string]string{"type": "ephemeral"}
		}
	}
}

// ChatCompletion streams the Anthropic API response via SSE, emitting Wails
// events for each token while collecting the full message. It returns the
// complete message JSON when the stream ends (backward-compatible).
func (a *App) ChatCompletion(apiKey, baseURL, model string, requestJSON string, protocol string, userAgent string, proxyID string, sessionID string, sessionHeader string) (string, error) {
	// Parse the incoming request body (always Anthropic format from frontend)
	var reqBody map[string]interface{}
	if err := json.Unmarshal([]byte(requestJSON), &reqBody); err != nil {
		return "", fmt.Errorf("invalid request JSON: %w", err)
	}

	if userAgent == "" {
		userAgent = "uniTerm"
	}

	// Attachment guard rail: validate image blocks before anything is sent so
	// an oversized / malformed / over-count attachment produces a readable
	// error instead of an upstream 400 (FR-3, FR-6).
	if err := validateRequestAttachments(reqBody); err != nil {
		return "", err
	}
	state, cleanup, err := a.newAIRequest(reqBody)
	if err != nil {
		return "", err
	}
	defer cleanup()
	if protocol == "copilot" {
		return a.chatCompletionCopilot(apiKey, model, reqBody, state)
	}

	client, err := a.llmInferenceClientFor(proxyID)
	if err != nil {
		return "", err
	}
	if proxyID != "" && proxyID != session.ProxyIDSystem {
		defer client.CloseIdleConnections()
	}

	// Authentication is not model inference and must never be replayed by retry.
	if protocol == "chatgpt" {
		manager, err := a.chatGPTAuthManager()
		if err != nil {
			return "", err
		}
		shared, err := a.llmClientFor(proxyID)
		if err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(state.ctx, 30*time.Second)
		defer cancel()
		accessToken, err := manager.AccountTokenWithClient(ctx, apiKey, shared)
		if err != nil {
			return "", err
		}
		reqBody[chatGPTPlanRequestMarker] = true
		apiKey, baseURL, protocol = accessToken, manager.ResponsesEndpoint(), "responses"
		sessionID, sessionHeader = "", ""
	}
	return state.run(a, func() (string, error) {
		// Adapters consume backend metadata and may set stream. Every attempt
		// starts from the same parameters; no tool/agent work is replayed.
		body := make(map[string]interface{}, len(reqBody))
		for key, value := range reqBody {
			body[key] = value
		}
		switch protocol {
		case "openai":
			return a.chatCompletionOpenAI(apiKey, baseURL, model, body, userAgent, sessionID, sessionHeader, client, state)
		case "responses":
			return a.chatCompletionResponses(apiKey, baseURL, model, body, userAgent, sessionID, sessionHeader, client, state)
		default:
			return a.chatCompletionAnthropic(apiKey, baseURL, model, body, userAgent, sessionID, sessionHeader, client, state)
		}
	})
}

// applySessionHeader stamps the model's configured per-session header (issue
// #1170) onto the outgoing request with the current chat session's ID as the
// value, for gateways that key prompt caching / sticky routing on it. A model
// with no header configured still gets the built-in x-opencode-session on
// opencode.ai endpoints so existing configs keep working.
func applySessionHeader(req *http.Request, sessionHeader, sessionID, baseURL string) {
	if sessionHeader != "" && sessionID != "" {
		req.Header.Set(http.CanonicalHeaderKey(sessionHeader), sessionID)
		return
	}
	if sessionID != "" && isOpenCodeGoBaseURL(baseURL) {
		req.Header.Set("x-opencode-session", sessionID)
	}
}

// llmInferenceClientFor returns a client whose context controls the complete
// model request. Direct and system-proxy clients keep their own connection
// pools; saved proxy clients retain the existing per-call lifecycle.
func (a *App) llmInferenceClientFor(proxyID string) (*http.Client, error) {
	switch proxyID {
	case "":
		return llmDirectInferenceClient(), nil
	case session.ProxyIDSystem:
		a.inferenceClientOnce.Do(func() {
			a.inferenceClient = aiSummaryClient(a.llmHTTPClient())
		})
		return a.inferenceClient, nil
	default:
		shared, err := a.llmClientFor(proxyID)
		if err != nil {
			return nil, err
		}
		return aiSummaryClient(shared), nil
	}
}

// llmClientFor returns the HTTP client for the model's proxy selection:
// an empty reference dials direct, session.ProxyIDSystem uses the shared
// system-proxy client (see llmProxy), and a saved proxy ID builds a client
// routed through that proxy (F-208 connection reuse applies per client).
func (a *App) llmClientFor(proxyID string) (*http.Client, error) {
	switch proxyID {
	case "":
		return llmDirectClient(), nil
	case session.ProxyIDSystem:
		return a.llmHTTPClient(), nil
	}
	resolve, err := a.proxyResolver()
	if err != nil {
		return nil, err
	}
	p, ok := resolve(proxyID)
	if !ok {
		return nil, fmt.Errorf("referenced proxy not found or disabled: %s", proxyID)
	}
	return llmHTTPClientFor(&p), nil
}

// llmHTTPClientFor returns an *http.Client whose transport routes through the
// given upstream proxy (HTTP CONNECT for https URLs, SOCKS5 natively).
func llmHTTPClientFor(proxy *session.SocksProxy) *http.Client {
	tr := &http.Transport{
		Proxy: func(*http.Request) (*url.URL, error) {
			return proxyTransportURL(proxy)
		},
		// Do not reuse proxied connections: a proxy/firewall can tear down a
		// CONNECT tunnel silently, and Go then writes the TLS ClientHello onto
		// the stale connection and gets a plaintext HTTP reply
		// ("server gave HTTP response to HTTPS client"). A fresh connection per
		// request avoids the poisoned pool entirely.
		DisableKeepAlives:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}
	return &http.Client{Transport: tr}
}

// proxyTransportURL renders a saved SOCKS5/HTTP proxy as a proxy URL for
// http.Transport. http.Transport natively speaks SOCKS5 via the socks5 scheme.
func proxyTransportURL(p *session.SocksProxy) (*url.URL, error) {
	u := &url.URL{Scheme: p.Kind, Host: net.JoinHostPort(p.Host, strconv.Itoa(p.Port))}
	if p.User != "" {
		u.User = url.UserPassword(p.User, p.Pass)
	}
	return u, nil
}

// chatCompletionAnthropic handles the native Anthropic Messages API with SSE streaming.
func (a *App) chatCompletionAnthropic(apiKey, baseURL, model string, reqBody map[string]interface{}, userAgent string, sessionID string, sessionHeader string, client *http.Client, states ...*aiRequestState) (string, error) {
	// Computed once so a non-200 response can be reported as a readable
	// attachment error when the request carried images (FR-6).
	hasImages := requestHasImageAttachment(reqBody)
	timeout := aiRequestTimeout(reqBody)
	probe, _ := reqBody[connectivityProbeMarker].(bool)
	delete(reqBody, connectivityProbeMarker)

	reqBody["stream"] = true

	modifiedJSON, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal modified request: %w", err)
	}

	// Anthropic base URL conventionally omits /v1 (client appends /v1/messages).
	// Tolerate legacy configs that already include the /v1 suffix.
	base := strings.TrimRight(baseURL, "/")
	var url string
	if strings.HasSuffix(base, "/v1") {
		url = base + "/messages"
	} else {
		url = base + "/v1/messages"
	}

	state, ctx, cleanup := a.aiAttempt(timeout, states)
	defer cleanup()

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(modifiedJSON))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", "prompt-caching-2024-07-31")
	req.Header.Set("User-Agent", userAgent)
	applySessionHeader(req, sessionHeader, sessionID, baseURL)

	// Use the shared client so this path honors the same system/env proxy
	// resolution and connection pool as the OpenAI/Responses paths.
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		// F-305: cap error-body reads at 64 KiB.
		body, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
		// A vision-less model answers a multimodal request with a 4xx; report
		// that as a readable attachment error instead of the raw upstream body.
		return "", upstreamError(res.StatusCode, body, hasImages)
	}

	var contentBlocks []map[string]interface{}
	var currentBlock map[string]interface{}
	var messageRole string
	var usage map[string]interface{}
	currentBlockIndex := -1

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		dataStr := line[6:]

		state.observe("anthropic", dataStr)
		var event map[string]interface{}
		if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
			return "", fmt.Errorf("decode Anthropic stream: %w", err)
		}

		eventType, _ := event["type"].(string)

		// Connectivity probe (issue #1738): the first well-formed stream event
		// proves the upstream accepted the request and is answering. Return
		// immediately — no completion required, no wasted output tokens.
		if probe && eventType != "" && eventType != "error" {
			return "", nil
		}

		switch eventType {
		case "message_start":
			if msg, ok := event["message"].(map[string]interface{}); ok {
				messageRole, _ = msg["role"].(string)
				if u, ok := msg["usage"].(map[string]interface{}); ok {
					usage = mergeUsageMaps(usage, u)
				}
			}

		case "content_block_start":
			currentBlockIndex++
			if block, ok := event["content_block"].(map[string]interface{}); ok {
				currentBlock = block
				state.emit(a, "ai:block_start", map[string]interface{}{
					"index":         currentBlockIndex,
					"content_block": snapshotJSONMap(block),
				})
			}

		case "content_block_delta":
			delta, _ := event["delta"].(map[string]interface{})
			deltaType, _ := delta["type"].(string)

			if deltaType == "text_delta" {
				text, _ := delta["text"].(string)
				if currentBlock != nil {
					if currentBlock["text"] == nil {
						currentBlock["text"] = ""
					}
					currentBlock["text"] = currentBlock["text"].(string) + text
				}
				state.emit(a, "ai:token", map[string]interface{}{
					"text":  text,
					"index": currentBlockIndex,
				})
			}
			if deltaType == "thinking_delta" && currentBlock != nil {
				thinking, _ := delta["thinking"].(string)
				if thinking == "" {
					continue
				}
				if s, ok := currentBlock["thinking"].(string); ok {
					currentBlock["thinking"] = s + thinking
				} else {
					currentBlock["thinking"] = thinking
				}
				state.emit(a, "ai:thinking", aiThinkingEvent{
					Text:  thinking,
					Index: currentBlockIndex,
				})
			}
			if deltaType == "signature_delta" && currentBlock != nil {
				sig, _ := delta["signature"].(string)
				if s, ok := currentBlock["signature"].(string); ok {
					currentBlock["signature"] = s + sig
				} else {
					currentBlock["signature"] = sig
				}
			}
			if deltaType == "input_json_delta" && currentBlock != nil {
				partial, _ := delta["partial_json"].(string)
				if partial == "" {
					continue
				}
				if currentBlock["input"] == nil || fmt.Sprintf("%T", currentBlock["input"]) != "string" {
					currentBlock["input"] = ""
				}
				if s, ok := currentBlock["input"].(string); ok {
					currentBlock["input"] = s + partial
				}
			}

		case "content_block_stop":
			if currentBlock != nil {
				if blockType, _ := currentBlock["type"].(string); blockType == "tool_use" {
					input, err := parseAIStreamToolInput(currentBlock["input"])
					if err != nil {
						return "", err
					}
					currentBlock["input"] = input
				}
				contentBlocks = append(contentBlocks, currentBlock)
				currentBlock = nil
			}

		case "message_delta":
			if u, ok := event["usage"].(map[string]interface{}); ok {
				usage = mergeUsageMaps(usage, u)
			}
			if delta, ok := event["delta"].(map[string]interface{}); ok {
				if stopReason, ok := delta["stop_reason"].(string); ok {
					donePayload := map[string]interface{}{
						"message": map[string]interface{}{
							"role":    messageRole,
							"content": contentBlocks,
						},
						"stop_reason": stopReason,
					}
					if normalized := normalizeAnthropicUsage(usage); normalized != nil {
						donePayload["usage"] = usageToMap(normalized)
					}
					state.emit(a, "ai:done", donePayload)
				}
			}

		case "message_stop":
			if currentBlock != nil {
				return "", errors.New("Anthropic stream ended before content block completed")
			}
			fullMessage := map[string]interface{}{
				"role":    messageRole,
				"content": contentBlocks,
			}
			if normalized := normalizeAnthropicUsage(usage); normalized != nil {
				fullMessage["usage"] = normalized
			}
			resultJSON, err := json.Marshal(fullMessage)
			if err != nil {
				return "", fmt.Errorf("marshal full message: %w", err)
			}
			return string(resultJSON), nil

		case "error":
			errData, _ := event["error"].(map[string]interface{})
			errMsg, _ := errData["message"].(string)
			return "", fmt.Errorf("stream error: %s", errMsg)
		}
	}

	if err := scanner.Err(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}

	if probe {
		return "", fmt.Errorf("stream ended without any response events")
	}
	return "", fmt.Errorf("stream ended without message_stop: %w", io.ErrUnexpectedEOF)
}

// marshalAnthropicFinalMessage encodes a final message using a pooled
// *bytes.Buffer to avoid per-turn allocator churn in heavy sessions.
func marshalAnthropicFinalMessage(msg map[string]interface{}) ([]byte, error) {
	buf := finalMsgPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer finalMsgPool.Put(buf)
	enc := json.NewEncoder(buf)
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}
	// json.Encoder always appends a trailing newline; trim it.
	out := buf.Bytes()
	if n := len(out); n > 0 && out[n-1] == '\n' {
		out = out[:n-1]
	}
	return out, nil
}

func anthropicToolToOpenAI(t map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"type": "function",
		"function": map[string]interface{}{
			"name":        t["name"],
			"description": t["description"],
			"parameters":  t["input_schema"],
		},
	}
}

// convertAnthropicMessageToOpenAI converts one Anthropic-format message to OpenAI format.
func convertAnthropicMessageToOpenAI(msg map[string]interface{}) []map[string]interface{} {
	role, _ := msg["role"].(string)
	content := msg["content"]

	var results []map[string]interface{}

	switch role {
	case "user":
		out := map[string]interface{}{"role": "user"}
		// Image attachments force OpenAI's multi-part content form. Text-only
		// messages keep the plain string form they have always used, so the
		// existing text/tool_result behaviour is untouched.
		var parts []map[string]interface{}
		hasImage := false
		if contentStr, ok := content.(string); ok {
			out["content"] = contentStr
		} else if contentBlocks, ok := content.([]interface{}); ok {
			for _, block := range contentBlocks {
				if b, ok := block.(map[string]interface{}); ok {
					if bType, _ := b["type"].(string); bType == "text" {
						if hasImage {
							parts = append(parts, map[string]interface{}{"type": "text", "text": toString(b["text"])})
						} else {
							text := toString(b["text"])
							if previous, ok := out["content"].(string); ok && previous != "" {
								text = previous + "\n\n" + text
							}
							out["content"] = text
						}
					}
					if bType, _ := b["type"].(string); bType == "image" {
						dataURL, err := anthropicImageBlockToDataURL(b)
						if err != nil {
							// Validated before dispatch; skip rather than emit a
							// half-built request if a caller bypassed that guard.
							continue
						}
						if !hasImage {
							hasImage = true
							// Re-seed any text seen before the first image so
							// block order (and therefore prompt order) survives.
							if s, ok := out["content"].(string); ok && s != "" {
								parts = append(parts, map[string]interface{}{"type": "text", "text": s})
							}
							delete(out, "content")
						}
						parts = append(parts, map[string]interface{}{
							"type":      "image_url",
							"image_url": map[string]interface{}{"url": dataURL},
						})
					}
					if bType, _ := b["type"].(string); bType == "tool_result" {
						toolMsg := map[string]interface{}{
							"role":         "tool",
							"tool_call_id": b["tool_use_id"],
							"content":      toString(b["content"]),
						}
						results = append(results, toolMsg)
					}
				}
			}
		}
		if hasImage {
			out["content"] = parts
		}
		// Emit tool messages first, then any text user message. An OpenAI-format
		// assistant message with tool_calls must be immediately followed by the
		// matching tool messages; a user text block placed before them triggers a
		// 400 "insufficient tool messages following tool_calls" error.
		if _, hasContent := out["content"]; hasContent {
			results = append(results, out)
		}

	case "assistant":
		out := map[string]interface{}{"role": "assistant"}
		var toolCalls []map[string]interface{}
		if contentStr, ok := content.(string); ok {
			out["content"] = contentStr
		} else if contentBlocks, ok := content.([]interface{}); ok {
			for _, block := range contentBlocks {
				if b, ok := block.(map[string]interface{}); ok {
					if bType, _ := b["type"].(string); bType == "text" {
						text := toString(b["text"])
						if previous, ok := out["content"].(string); ok && previous != "" {
							text = previous + "\n\n" + text
						}
						out["content"] = text
					}
					if bType, _ := b["type"].(string); bType == "tool_use" {
						argsStr := "{}"
						if input, ok := b["input"]; ok {
							argsBytes, _ := json.Marshal(input)
							argsStr = string(argsBytes)
						}
						toolCalls = append(toolCalls, map[string]interface{}{
							"id":   b["id"],
							"type": "function",
							"function": map[string]interface{}{
								"name":      b["name"],
								"arguments": argsStr,
							},
						})
					}
				}
			}
		}
		if len(toolCalls) > 0 {
			out["tool_calls"] = toolCalls
		}
		// A message whose only blocks were thinking/signature would otherwise
		// serialize with neither content nor tool_calls and be rejected.
		if _, hasContent := out["content"]; !hasContent && len(toolCalls) == 0 {
			out["content"] = ""
		}
		results = append([]map[string]interface{}{out}, results...)

	default:
		out := map[string]interface{}{"role": role}
		if contentStr, ok := content.(string); ok {
			out["content"] = contentStr
		}
		results = append([]map[string]interface{}{out}, results...)
	}

	return results
}

func toString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func isOpenCodeGoBaseURL(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}

	if !strings.EqualFold(u.Hostname(), "opencode.ai") {
		return false
	}

	path := strings.TrimRight(u.Path, "/")
	for _, prefix := range []string{"/zen/go/v1", "/inference/go/openai/v1"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// chatCompletionOpenAI converts the Anthropic-format request to OpenAI,
// calls the OpenAI Chat Completions API with SSE streaming, and converts
// the response back to Anthropic format so the frontend sees no difference.
func (a *App) chatCompletionOpenAI(apiKey, baseURL, model string, reqBody map[string]interface{}, userAgent string, sessionID string, sessionHeader string, client *http.Client, states ...*aiRequestState) (string, error) {
	// Computed once so a non-200 response can be reported as a readable
	// attachment error when the request carried images (FR-6).
	hasImages := requestHasImageAttachment(reqBody)
	timeout := aiRequestTimeout(reqBody)
	probe, _ := reqBody[connectivityProbeMarker].(bool)

	url := strings.TrimRight(baseURL, "/") + "/chat/completions"

	// --- Build OpenAI-format request body ---
	openaiBody := map[string]interface{}{
		"model":      model,
		"stream":     true,
		"max_tokens": reqBody["max_tokens"],
	}
	if !probe {
		openaiBody["stream_options"] = map[string]interface{}{
			"include_usage": true,
		}
	}
	for _, key := range []string{"thinking", "reasoning_effort"} {
		if value, ok := reqBody[key]; ok {
			openaiBody[key] = value
		}
	}
	// Native OpenAI reasoning models use a combined reasoning/answer limit.
	if isOfficialOpenAIURL(baseURL) && (strings.HasPrefix(model, "gpt-5") || strings.HasPrefix(model, "gpt-6") || strings.HasPrefix(model, "o1") || strings.HasPrefix(model, "o3") || strings.HasPrefix(model, "o4")) {
		delete(openaiBody, "max_tokens")
		openaiBody["max_completion_tokens"] = reqBody["max_tokens"]
	}

	// Convert tools
	if tools, ok := reqBody["tools"].([]interface{}); ok {
		var oaiTools []map[string]interface{}
		for _, t := range tools {
			if tm, ok := t.(map[string]interface{}); ok {
				oaiTools = append(oaiTools, anthropicToolToOpenAI(tm))
			}
		}
		if len(oaiTools) > 0 {
			openaiBody["tools"] = oaiTools
		}
	}

	// Convert messages + system
	var oaiMessages []map[string]interface{}
	if system, ok := reqBody["system"].(string); ok && system != "" {
		oaiMessages = append(oaiMessages, map[string]interface{}{
			"role":    "system",
			"content": system,
		})
	}
	if msgs, ok := reqBody["messages"].([]interface{}); ok {
		for _, m := range msgs {
			if mm, ok := m.(map[string]interface{}); ok {
				converted := convertAnthropicMessageToOpenAI(mm)
				oaiMessages = append(oaiMessages, converted...)
			}
		}
	}
	openaiBody["messages"] = oaiMessages

	requestJSON, err := json.Marshal(openaiBody)
	if err != nil {
		return "", fmt.Errorf("marshal openai request: %w", err)
	}

	state, ctx, cleanup := a.aiAttempt(timeout, states)
	defer cleanup()

	sendOpenAIReq := func(payload []byte) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("User-Agent", userAgent)
		applySessionHeader(req, sessionHeader, sessionID, baseURL)
		return client.Do(req)
	}

	res, err := sendOpenAIReq(requestJSON)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}

	if res.StatusCode != http.StatusOK {
		// F-305: cap the error-body read at 64 KiB so a hostile or
		// buggy upstream returning a multi-GB error body can't OOM
		// the Go process.
		body, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
		res.Body.Close()
		// Some older OpenAI-compatible relays reject stream_options. Retry once
		// without it so streaming continues to work seamlessly (usage falls back
		// to local estimation on the frontend).
		if !probe && shouldRetryWithoutStreamOptions(res.StatusCode, body) {
			delete(openaiBody, "stream_options")
			retryJSON, marshalErr := json.Marshal(openaiBody)
			if marshalErr == nil {
				res, err = sendOpenAIReq(retryJSON)
				if err != nil {
					if ctx.Err() == context.DeadlineExceeded {
						return "", aiTimeoutError{}
					}
					return "", err
				}
				if res.StatusCode != http.StatusOK {
					retryBody, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
					res.Body.Close()
					return "", upstreamError(res.StatusCode, retryBody, hasImages)
				}
			} else {
				return "", upstreamError(res.StatusCode, body, hasImages)
			}
		} else {
			// A vision-less model answers a multimodal request with a 4xx; report
			// that as a readable attachment error instead of the raw upstream body.
			return "", upstreamError(res.StatusCode, body, hasImages)
		}
	}
	defer res.Body.Close()

	// --- Parse OpenAI SSE stream, emit Anthropic-format events ---
	var contentBlocks []map[string]interface{}
	var currentBlock map[string]interface{}
	var messageRole = "assistant"
	currentBlockIndex := -1
	activeToolCalls := make(map[int]map[string]interface{}) // index -> accumulating tool_call
	var inferredToolIndex bool
	var currentTextBuf bytes.Buffer
	// Per-tool input buffer so each tool_call's argument concat stays
	// O(n). Keyed by the tool's index — multiple tool_calls can run
	// in parallel (one per idx).
	toolInputBufs := make(map[int]*bytes.Buffer)

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	// Accumulating buffer for an open "thinking" block (OpenAI-compatible
	// reasoning models stream delta.reasoning_content before/around content).
	var reasoningBuf bytes.Buffer

	flushCurrentTextBlock := func() {
		if currentBlock == nil {
			return
		}
		switch t, _ := currentBlock["type"].(string); t {
		case "text":
			if currentTextBuf.Len() > 0 {
				currentBlock["text"] = currentTextBuf.String()
			}
			currentTextBuf.Reset()
		case "thinking":
			if reasoningBuf.Len() > 0 {
				currentBlock["thinking"] = reasoningBuf.String()
			}
			reasoningBuf.Reset()
		}
		contentBlocks = append(contentBlocks, currentBlock)
		currentBlock = nil
	}

	// Emit message_start at the beginning
	// F-320: typed payload (frontend reads event.message.role).
	state.emit(a, "ai:message_start", aiMessageStartEvent{
		Role: "assistant",
	})

	var lastUsage *store.AITokenUsage
	finished := false
	finishedStopReason := "end_turn"

	finishOpenAI := func(stopReason string) (string, error) {
		if inferredToolIndex || stopReason == "max_tokens" {
			outputTokens := -1 // Usage may be absent on local servers.
			if lastUsage != nil {
				outputTokens = lastUsage.OutputTokens
			}
			log.Writef("[ai] OpenAI stream stop_reason=%s inferred_tool_index=%t output_tokens=%d", stopReason, inferredToolIndex, outputTokens)
		}
		state.emit(a, "ai:done", aiDoneEvent{
			Message: map[string]interface{}{
				"role":    messageRole,
				"content": contentBlocks,
			},
			Usage:      usageToMap(lastUsage),
			StopReason: stopReason,
		})

		fullMessage := map[string]interface{}{
			"role":        messageRole,
			"content":     contentBlocks,
			"stop_reason": stopReason,
		}
		if lastUsage != nil {
			fullMessage["usage"] = lastUsage
		}
		resultJSON, _ := json.Marshal(fullMessage)
		return string(resultJSON), nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		dataStr := line[6:]

		if strings.TrimSpace(dataStr) == "[DONE]" {
			if finished {
				return finishOpenAI(finishedStopReason)
			}
			if len(activeToolCalls) > 0 {
				return "", errors.New("OpenAI stream ended before tool calls completed")
			}
			// Emit content_block_stop for any open block
			if currentBlock != nil {
				flushCurrentTextBlock()
				state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
					Index: currentBlockIndex,
				})
			}
			return finishOpenAI("end_turn")
		}

		state.observe("openai", dataStr)
		var ev openaiStreamEvent
		if err := json.Unmarshal([]byte(dataStr), &ev); err != nil {
			return "", fmt.Errorf("decode OpenAI stream: %w", err)
		}
		if len(ev.Error) > 0 && string(ev.Error) != "null" {
			return "", fmt.Errorf("stream error: %s", upstreamErrorDetail([]byte(dataStr)))
		}
		// Connectivity probe (issue #1738): the first well-formed chunk proves
		// the upstream accepted the request and is answering. A chunk carrying
		// an error object still counts as a failure.
		if probe {
			var raw map[string]interface{}
			if json.Unmarshal([]byte(dataStr), &raw) == nil && len(raw) > 0 {
				if _, isErr := raw["error"]; isErr {
					return "", fmt.Errorf("stream error: %s", upstreamErrorDetail([]byte(dataStr)))
				}
				return "", nil
			}
		}
		// Capture usage before checking choices: with stream_options.include_usage,
		// OpenAI and DeepSeek emit a trailing chunk with choices=[] and usage={...}.
		if ev.Usage != nil {
			if u := normalizeOpenAIUsage(ev.Usage); u != nil {
				lastUsage = u
			}
		}
		if finished || len(ev.Choices) == 0 {
			continue
		}
		choice := ev.Choices[0]
		delta := choice.Delta

		// Handle reasoning/thinking content (DeepSeek-R1, QwQ, o-series via
		// compatible gateways). Accumulated into a thinking block so it is
		// preserved in message history, and streamed live via ai:thinking.
		if delta.ReasoningContent != "" {
			if currentBlock == nil || currentBlock["type"] != "thinking" {
				// Close previous block if any
				if currentBlock != nil {
					flushCurrentTextBlock()
					state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
						Index: currentBlockIndex,
					})
				}
				currentBlockIndex++
				currentBlock = map[string]interface{}{
					"type":     "thinking",
					"thinking": "",
				}
				reasoningBuf.Reset()
				state.emit(a, "ai:block_start", aiBlockStartEvent{
					Index:        currentBlockIndex,
					ContentBlock: map[string]interface{}{"type": "thinking"},
				})
			}
			reasoningBuf.WriteString(delta.ReasoningContent)
			state.emit(a, "ai:thinking", aiThinkingEvent{
				Text:  delta.ReasoningContent,
				Index: currentBlockIndex,
			})
		}

		// Handle text content
		if delta.Content != "" {
			if currentBlock == nil || currentBlock["type"] != "text" {
				// Close previous block if any
				if currentBlock != nil {
					flushCurrentTextBlock()
					state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
						Index: currentBlockIndex,
					})
				}
				currentBlockIndex++
				currentBlock = map[string]interface{}{
					"type": "text",
					"text": "",
				}
				currentTextBuf.Reset()
				// F-320: typed payload.
				state.emit(a, "ai:block_start", aiBlockStartEvent{
					Index:        currentBlockIndex,
					ContentBlock: snapshotJSONMap(currentBlock),
				})
			}
			currentTextBuf.WriteString(delta.Content)
			// F-320: typed struct + dropped unused fields — see
			// chatCompletionAnthropic for rationale.
			state.emit(a, "ai:token", aiTokenEvent{
				Text:  delta.Content,
				Index: currentBlockIndex,
			})
		}

		// Handle tool_calls in delta
		for _, tc := range delta.ToolCalls {
			// Some local servers omit index on a single call or its fragments.
			// Never guess which parallel call owns an argument fragment.
			idx := 0
			if tc.Index == nil {
				if len(delta.ToolCalls) != 1 || len(activeToolCalls) > 1 {
					return "", errors.New("OpenAI stream: missing tool call index for parallel calls")
				}
				for existing := range activeToolCalls {
					idx = existing
				}
				inferredToolIndex = true
			} else {
				idx = *tc.Index
			}
			if inferredToolIndex && len(activeToolCalls) > 0 && activeToolCalls[idx] == nil {
				return "", errors.New("OpenAI stream: ambiguous tool call after missing index")
			}

			if _, exists := activeToolCalls[idx]; !exists {
				// Close current text block if open
				if currentBlock != nil {
					flushCurrentTextBlock()
					state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
						Index: currentBlockIndex,
					})
				}
				currentBlockIndex++
				activeToolCalls[idx] = map[string]interface{}{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  "",
					"input": map[string]interface{}{},
				}
				// F-320: typed payload.
				state.emit(a, "ai:block_start", aiBlockStartEvent{
					Index: currentBlockIndex,
					ContentBlock: map[string]interface{}{
						"type": "tool_use",
						"id":   tc.ID,
					},
				})
			}

			atc := activeToolCalls[idx]
			if tc.ID != "" {
				if atc["id"] != "" && atc["id"] != tc.ID {
					return "", errors.New("OpenAI stream: conflicting tool call IDs at the same index")
				}
				atc["id"] = tc.ID
			}
			if tc.Function.Name != "" {
				if atc["name"] != "" && atc["name"] != tc.Function.Name {
					return "", errors.New("OpenAI stream: conflicting tool names at the same index")
				}
				atc["name"] = tc.Function.Name
			}
			if args := tc.Function.Arguments; args != "" {
				// F-307: append to a per-tool *bytes.Buffer instead of
				// string concat (O(n²) over a long tool-args stream).
				buf, ok := toolInputBufs[idx]
				if !ok {
					buf = &bytes.Buffer{}
					toolInputBufs[idx] = buf
				}
				buf.WriteString(args)
				// F-320: typed payload.
				state.emit(a, "ai:input_json_delta", aiInputJsonDeltaEvent{
					PartialJSON: args,
				})
			}
		}

		// Handle finish_reason on the choice level
		finishReason := choice.FinishReason
		if finishReason != "" && finishReason != "null" {
			if finishReason == "tool_calls" && len(activeToolCalls) == 0 {
				return "", errors.New("OpenAI stream ended with tool_calls but no calls were received. Check the server's tool parser and chat template")
			}
			if len(activeToolCalls) > 0 && finishReason != "tool_calls" && finishReason != "stop" {
				return "", errors.New("OpenAI tool call was truncated")
			}
			// Close any open text block
			if currentBlock != nil {
				flushCurrentTextBlock()
				state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
					Index: currentBlockIndex,
				})
			}
			// Close tool_use blocks and parse their input JSON
			for idx, tc := range activeToolCalls {
				if tc["name"] == "" || tc["id"] == "" {
					return "", errors.New("OpenAI stream: missing tool call name or ID")
				}
				if buf, ok := toolInputBufs[idx]; ok && buf.Len() > 0 {
					tc["input"] = buf.String()
				}
				input, err := parseAIStreamToolInput(tc["input"])
				if err != nil {
					return "", err
				}
				tc["input"] = input
				contentBlocks = append(contentBlocks, tc)
				state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
					Index: idx,
				})
			}
			stopReason := "end_turn"
			if len(activeToolCalls) > 0 {
				stopReason = "tool_use"
			} else if finishReason == "length" {
				stopReason = "max_tokens"
			}
			activeToolCalls = nil
			toolInputBufs = nil

			// Do not return immediately: with stream_options.include_usage,
			// the trailing usage chunk arrives after finish_reason and before [DONE].
			finished = true
			finishedStopReason = stopReason
		}
	}

	if err := scanner.Err(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}

	if finished {
		return finishOpenAI(finishedStopReason)
	}

	if probe {
		return "", fmt.Errorf("stream ended without any response events")
	}
	return "", fmt.Errorf("stream ended without completion: %w", io.ErrUnexpectedEOF)
}

const chatGPTPlanRequestMarker = "_uniterm_chatgpt_plan"

// connectivityProbeMarker is set by the settings dialog's connection test
// (issue #1738). A probe only verifies that the upstream accepts the request
// and begins streaming; the stream is abandoned at the first event, so
// reasoning models whose output would never fit the probe's tiny max_tokens
// budget (e.g. Kimi For Coding) still pass the test.
const connectivityProbeMarker = "_uniterm_connectivity_probe"

// buildChatGPTPlanRequestBody creates the restricted plan-inference payload.
// ChatGPT plan inference requires stateless streaming; unlike the standard
// Responses endpoint it does not accept arbitrary top-level request fields or
// hosted tools. Local functions are supplied as an additional_tools input item.
func buildChatGPTPlanRequestBody(model string, reqBody map[string]interface{}) map[string]interface{} {
	result := map[string]interface{}{
		"model":  model,
		"stream": true,
		"store":  false,
	}
	if system, ok := reqBody["system"].(string); ok && system != "" {
		result["instructions"] = system
	}
	var input []map[string]interface{}
	if tools, ok := reqBody["tools"].([]interface{}); ok {
		var definitions []map[string]interface{}
		for _, tool := range tools {
			if definition, ok := tool.(map[string]interface{}); ok {
				definitions = append(definitions, anthropicToolToResponses(definition))
			}
		}
		if len(definitions) > 0 {
			input = append(input, map[string]interface{}{
				"type":  "additional_tools",
				"role":  "developer",
				"tools": definitions,
			})
		}
	}
	if messages, ok := reqBody["messages"].([]interface{}); ok {
		for _, message := range messages {
			if item, ok := message.(map[string]interface{}); ok {
				input = append(input, convertAnthropicMessageToResponses(item)...)
			}
		}
	}
	result["input"] = input
	return result
}

// anthropicToolToResponses converts an Anthropic tool definition to the
// Responses API function format (flat, unlike Chat Completions' nested form).
func anthropicToolToResponses(t map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"type":        "function",
		"name":        t["name"],
		"description": t["description"],
		"parameters":  t["input_schema"],
	}
}

// convertAnthropicMessageToResponses converts one Anthropic-format message to
// Responses API input items. Use simple string content for assistant history.
// vLLM validates output_text parts as full output messages, which require
// provider-generated metadata such as id and status that we don't store (#562).
func convertAnthropicMessageToResponses(msg map[string]interface{}) []map[string]interface{} {
	role, _ := msg["role"].(string)
	content := msg["content"]

	var results []map[string]interface{}

	if contentStr, ok := content.(string); ok {
		if contentStr != "" {
			if role != "assistant" {
				content = []map[string]interface{}{{"type": "input_text", "text": contentStr}}
			}
			results = append(results, map[string]interface{}{"role": role, "content": content})
		}
		return results
	}

	contentBlocks, ok := content.([]interface{})
	if !ok {
		return results
	}

	var assistantText strings.Builder
	var textParts []map[string]interface{}
	for _, block := range contentBlocks {
		b, ok := block.(map[string]interface{})
		if !ok {
			continue
		}
		switch b["type"] {
		case "text":
			if txt, _ := b["text"].(string); txt != "" {
				if role == "assistant" {
					assistantText.WriteString(txt)
				} else {
					textParts = append(textParts, map[string]interface{}{"type": "input_text", "text": txt})
				}
			}
		case "image":
			// Images are only ever sent by the user; the Responses API takes a
			// flat input_image part whose image_url is the data URL itself
			// (unlike Chat Completions' nested image_url object).
			if role == "assistant" {
				continue
			}
			dataURL, err := anthropicImageBlockToDataURL(b)
			if err != nil {
				// Validated before dispatch; skip rather than emit a malformed item.
				continue
			}
			textParts = append(textParts, map[string]interface{}{
				"type":      "input_image",
				"image_url": dataURL,
			})
		case "tool_use":
			argsStr := "{}"
			if input, ok := b["input"]; ok {
				argsBytes, _ := json.Marshal(input)
				argsStr = string(argsBytes)
			}
			results = append(results, map[string]interface{}{
				"type":      "function_call",
				"call_id":   b["id"],
				"name":      b["name"],
				"arguments": argsStr,
			})
		case "tool_result":
			results = append(results, map[string]interface{}{
				"type":    "function_call_output",
				"call_id": b["tool_use_id"],
				"output":  toString(b["content"]),
			})
		}
	}

	if assistantText.Len() > 0 {
		msgItem := map[string]interface{}{"role": role, "content": assistantText.String()}
		results = append([]map[string]interface{}{msgItem}, results...)
	} else if len(textParts) > 0 {
		results = append(results, map[string]interface{}{"role": role, "content": textParts})
	}

	return results
}

// chatCompletionResponses converts the Anthropic-format request to the OpenAI
// Responses API, calls /responses with SSE streaming, and converts the response
// events back to Anthropic-format events so the frontend sees no difference.
// Stateless: full history is sent as `input` each turn; reasoning items are ignored.
func (a *App) chatCompletionResponses(apiKey, baseURL, model string, reqBody map[string]interface{}, userAgent string, sessionID string, sessionHeader string, client *http.Client, states ...*aiRequestState) (string, error) {
	// Computed once so a non-200 response can be reported as a readable
	// attachment error when the request carried images (FR-6).
	hasImages := requestHasImageAttachment(reqBody)
	timeout := aiRequestTimeout(reqBody)
	probe, _ := reqBody[connectivityProbeMarker].(bool)

	chatGPTPlan, _ := reqBody[chatGPTPlanRequestMarker].(bool)
	url := strings.TrimRight(baseURL, "/") + "/responses"
	if chatGPTPlan {
		url = strings.TrimRight(baseURL, "/")
	}

	// --- Build Responses-format request body ---
	var respBody map[string]interface{}
	if chatGPTPlan {
		respBody = buildChatGPTPlanRequestBody(model, reqBody)
	} else {
		respBody = map[string]interface{}{
			"model":  model,
			"stream": true,
		}
		for _, key := range []string{"thinking", "reasoning"} {
			if value, ok := reqBody[key]; ok {
				respBody[key] = value
			}
		}
		if mt, ok := reqBody["max_tokens"]; ok {
			respBody["max_output_tokens"] = mt
		}
		if system, ok := reqBody["system"].(string); ok && system != "" {
			respBody["instructions"] = system
		}
		if tools, ok := reqBody["tools"].([]interface{}); ok {
			var respTools []map[string]interface{}
			for _, t := range tools {
				if tm, ok := t.(map[string]interface{}); ok {
					respTools = append(respTools, anthropicToolToResponses(tm))
				}
			}
			if len(respTools) > 0 {
				respBody["tools"] = respTools
			}
		}
		var input []map[string]interface{}
		if msgs, ok := reqBody["messages"].([]interface{}); ok {
			for _, m := range msgs {
				if mm, ok := m.(map[string]interface{}); ok {
					input = append(input, convertAnthropicMessageToResponses(mm)...)
				}
			}
		}
		respBody["input"] = input
	}

	requestJSON, err := json.Marshal(respBody)
	if err != nil {
		return "", fmt.Errorf("marshal responses request: %w", err)
	}

	state, ctx, cleanup := a.aiAttempt(timeout, states)
	defer cleanup()

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(requestJSON))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("User-Agent", userAgent)
	applySessionHeader(req, sessionHeader, sessionID, baseURL)

	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		// F-305: cap the error-body read at 64 KiB so a hostile or
		// buggy upstream returning a multi-GB error body can't OOM
		// the Go process.
		body, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
		// A vision-less model answers a multimodal request with a 4xx; report
		// that as a readable attachment error instead of the raw upstream body.
		return "", upstreamError(res.StatusCode, body, hasImages)
	}

	// --- Parse Responses SSE stream, emit Anthropic-format events ---
	requestID := responsesRequestID(res.Header)
	var contentBlocks []map[string]interface{}
	// Map Responses output_index -> our content block index / accumulating block.
	blockByOutputIdx := make(map[int]map[string]interface{})
	idxByOutputIdx := make(map[int]int)
	nextBlockIndex := 0
	// F-307: parallel maps of *bytes.Buffer so text/input accumulation
	// is O(n) instead of O(n²) string concat per token. Outputs may run
	// in parallel (different output_index) so a single shared buffer
	// doesn't work — keep one per output_index.
	textBufs := make(map[int]*bytes.Buffer)
	inputBufs := make(map[int]*bytes.Buffer)
	// Reasoning summary accumulation, keyed by output_index like the others.
	reasoningBufs := make(map[int]*bytes.Buffer)

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	// F-320: typed payload.
	state.emit(a, "ai:message_start", aiMessageStartEvent{
		Role: "assistant",
	})

	finish := func(stopReason string, usage *store.AITokenUsage) (string, error) {
		fullMessage := map[string]interface{}{
			"role":    "assistant",
			"content": contentBlocks,
		}
		if usage != nil {
			fullMessage["usage"] = usage
		}
		resultJSON, err := json.Marshal(fullMessage)
		if err != nil {
			return "", fmt.Errorf("marshal final message: %w", err)
		}
		donePayload := map[string]interface{}{
			"message":     json.RawMessage(resultJSON),
			"stop_reason": stopReason,
		}
		if usage != nil {
			donePayload["usage"] = usageToMap(usage)
		}
		// F-320: typed payload with json.RawMessage so the
		// already-marshaled message bytes pass through untouched.
		state.emit(a, "ai:done", donePayload)
		return string(resultJSON), nil
	}

	var eventType string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			eventType = ""
			continue
		}
		if name, ok := strings.CutPrefix(line, "event:"); ok {
			eventType = strings.TrimSpace(name)
			continue
		}
		dataStr, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		dataStr = strings.TrimSpace(dataStr)
		if dataStr == "[DONE]" {
			continue
		}

		state.observe("responses", dataStr, eventType)
		var ev responsesStreamEvent
		if err := json.Unmarshal([]byte(dataStr), &ev); err != nil {
			return "", fmt.Errorf("decode Responses stream: %w", err)
		}
		if ev.Type == "" {
			ev.Type = eventType
		}

		// Connectivity probe (issue #1738): the first non-error stream event
		// proves the upstream accepted the request and is answering.
		if probe && ev.Type != "" {
			switch ev.Type {
			case "error", "response.failed", "response.incomplete", "response.cancelled":
				// Fall through to the stream-error handling below.
			default:
				return "", nil
			}
		}

		switch ev.Type {
		case "response.output_item.added":
			var item responsesStreamItem
			if err := json.Unmarshal(ev.Item, &item); err != nil {
				continue
			}
			switch item.Type {
			case "message":
				block := map[string]interface{}{"type": "text", "text": ""}
				blockByOutputIdx[ev.OutputIndex] = block
				idxByOutputIdx[ev.OutputIndex] = nextBlockIndex
				// F-320: typed payload.
				state.emit(a, "ai:block_start", aiBlockStartEvent{
					Index:        nextBlockIndex,
					ContentBlock: snapshotJSONMap(block),
				})
				nextBlockIndex++
			case "reasoning":
				// Reasoning items: keep the summary text as a thinking block
				// (mirrors the OpenAI path) and stream it live via ai:thinking.
				block := map[string]interface{}{"type": "thinking", "thinking": ""}
				blockByOutputIdx[ev.OutputIndex] = block
				idxByOutputIdx[ev.OutputIndex] = nextBlockIndex
				state.emit(a, "ai:block_start", aiBlockStartEvent{
					Index:        nextBlockIndex,
					ContentBlock: map[string]interface{}{"type": "thinking"},
				})
				nextBlockIndex++
			case "function_call":
				block := map[string]interface{}{
					"type":  "tool_use",
					"id":    item.CallID,
					"name":  item.Name,
					"input": map[string]interface{}{},
				}
				blockByOutputIdx[ev.OutputIndex] = block
				idxByOutputIdx[ev.OutputIndex] = nextBlockIndex
				// F-320: typed payload.
				state.emit(a, "ai:block_start", aiBlockStartEvent{
					Index: nextBlockIndex,
					ContentBlock: map[string]interface{}{
						"type": "tool_use",
						"id":   item.CallID,
						"name": item.Name,
					},
				})
				nextBlockIndex++
			}

		case "response.output_text.delta":
			block := blockByOutputIdx[ev.OutputIndex]
			if block == nil {
				continue
			}
			if ev.Delta == "" {
				continue
			}
			// F-307: append to per-block *bytes.Buffer instead of
			// O(n²) string concatenation. Flushed on output_item.done.
			buf, ok := textBufs[ev.OutputIndex]
			if !ok {
				buf = &bytes.Buffer{}
				textBufs[ev.OutputIndex] = buf
			}
			buf.WriteString(ev.Delta)
			// F-320: typed struct + dropped unused fields — see
			// chatCompletionAnthropic for rationale.
			state.emit(a, "ai:token", aiTokenEvent{
				Text:  ev.Delta,
				Index: idxByOutputIdx[ev.OutputIndex],
			})

		case "response.reasoning_summary_text.delta":
			block := blockByOutputIdx[ev.OutputIndex]
			if block == nil || ev.Delta == "" {
				continue
			}
			buf, ok := reasoningBufs[ev.OutputIndex]
			if !ok {
				buf = &bytes.Buffer{}
				reasoningBufs[ev.OutputIndex] = buf
			}
			buf.WriteString(ev.Delta)
			state.emit(a, "ai:thinking", aiThinkingEvent{
				Text:  ev.Delta,
				Index: idxByOutputIdx[ev.OutputIndex],
			})

		case "response.function_call_arguments.delta":
			block := blockByOutputIdx[ev.OutputIndex]
			if block == nil {
				continue
			}
			if ev.Delta == "" {
				continue
			}
			buf, ok := inputBufs[ev.OutputIndex]
			if !ok {
				buf = &bytes.Buffer{}
				inputBufs[ev.OutputIndex] = buf
			}
			buf.WriteString(ev.Delta)
			// F-320: typed payload.
			state.emit(a, "ai:input_json_delta", aiInputJsonDeltaEvent{
				PartialJSON: ev.Delta,
			})

		case "response.output_item.done":
			block := blockByOutputIdx[ev.OutputIndex]
			if block == nil {
				continue
			}
			// F-307: flush per-block buffers once into the block map.
			if buf, ok := textBufs[ev.OutputIndex]; ok {
				if buf.Len() > 0 {
					block["text"] = buf.String()
				}
				delete(textBufs, ev.OutputIndex)
			}
			if buf, ok := inputBufs[ev.OutputIndex]; ok {
				if buf.Len() > 0 {
					block["input"] = buf.String()
				}
				delete(inputBufs, ev.OutputIndex)
			}
			if block["type"] == "tool_use" {
				block["input"] = normalizeToolInput(block["input"])
			}
			if buf, ok := reasoningBufs[ev.OutputIndex]; ok {
				if buf.Len() > 0 && block["type"] == "thinking" {
					block["thinking"] = buf.String()
				}
				delete(reasoningBufs, ev.OutputIndex)
			}
			contentBlocks = append(contentBlocks, block)
			// F-320: typed payload.
			state.emit(a, "ai:content_block_stop", aiContentBlockStopEvent{
				Index: idxByOutputIdx[ev.OutputIndex],
			})
			delete(blockByOutputIdx, ev.OutputIndex)

		case "response.completed":
			stopReason := "end_turn"
			for _, b := range contentBlocks {
				if b["type"] == "tool_use" {
					stopReason = "tool_use"
					break
				}
			}
			var completedUsage *store.AITokenUsage
			if len(ev.Response) > 0 {
				var respObj struct {
					Usage *responsesUsagePayload `json:"usage"`
				}
				if json.Unmarshal(ev.Response, &respObj) == nil {
					completedUsage = normalizeResponsesUsage(respObj.Usage)
				}
			}
			return finish(stopReason, completedUsage)

		case "response.failed", "response.incomplete", "response.cancelled", "error":
			return "", responsesStreamError([]byte(dataStr), ev.Type, requestID)
		}
	}

	if err := scanner.Err(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}

	// Completed output items do not imply a completed response. In particular,
	// never dispatch a tool call from a stream that disconnected before its
	// terminal event.
	if probe {
		return "", fmt.Errorf("stream ended without any response events")
	}
	return "", fmt.Errorf("%v: %w", responsesStreamError([]byte(`{"message":"stream ended without response.completed"}`), "stream_ended", requestID), io.ErrUnexpectedEOF)
}

// Clone the transport so model generation can wait for headers up to its
// context deadline without changing the shared 30s client used by other calls.
func aiSummaryClient(shared *http.Client) *http.Client {
	client := *shared
	client.Timeout = 0 // The request context owns the full generation deadline.
	if transport, ok := shared.Transport.(*http.Transport); ok {
		cloned := transport.Clone()
		cloned.ResponseHeaderTimeout = 0
		// Clone initializes the source's automatic HTTP/2 support, then copies
		// its TLS config but omits the generated TLSNextProto handlers. Without
		// this opt-in, the cloned non-nil TLS config disables automatic HTTP/2
		// while still advertising h2 through ALPN; the peer then closes with EOF.
		// Preserve an enabled h2 handler, without enabling explicitly disabled h2.
		if transport.TLSNextProto["h2"] != nil {
			cloned.ForceAttemptHTTP2 = true
		}
		client.Transport = cloned
	}
	return &client
}

// The compaction summary reuses the main conversation's request shape: the
// frontend sends the same protocol-neutral body it builds for chat, carrying
// the history prefix up to the cut point plus one appended instruction
// message. Sharing the serialization (same system, tools and message blocks)
// lets providers with prefix caching serve the summary request from the
// conversation's cached prefix instead of re-reading the whole history.

// Whole-request guard, not a transcript cap: the body now carries the same
// messages (images included) a chat request carries.
const aiSummaryRequestMaxBytes = 16 * 1024 * 1024

// Output budget for the summary response. Thinking models spend it on hidden
// reasoning before the visible handoff; the summary length itself stays
// bounded by the instruction (~2500 tokens) and the frontend's
// SUMMARY_MAX_TOKENS check.
const aiSummaryMaxTokens = 16384

func isOfficialOpenAIURL(base string) bool {
	u, err := url.Parse(base)
	return err == nil && strings.EqualFold(u.Hostname(), "api.openai.com")
}

// SummarizeAIContext uses non-streaming requests and never emits chat events or
// changes chatCancel. Each request has its own cancellation identity.
// sessionID/sessionHeader mirror the chat path's per-model session header:
// gateways that require it on every inference request reject a summary
// request that arrives without it, which silently breaks compaction exactly
// when the context has grown long enough to need it.
func (a *App) SummarizeAIContext(apiKey, baseURL, model, protocol, userAgent, proxyID, requestID, requestJSON, sessionID, sessionHeader string) (string, error) {
	if requestID == "" || strings.TrimSpace(requestJSON) == "" {
		return "", fmt.Errorf("AI_COMPACTION_INVALID_INPUT")
	}
	if len(requestJSON) > aiSummaryRequestMaxBytes {
		return "", fmt.Errorf("AI_COMPACTION_INPUT_TOO_LARGE")
	}
	var neutral map[string]interface{}
	if err := json.Unmarshal([]byte(requestJSON), &neutral); err != nil {
		return "", fmt.Errorf("AI_COMPACTION_INVALID_INPUT")
	}
	timeout := aiRequestTimeout(neutral)
	ctx, cancel := copilotCallContext(a.ctx, timeout)
	defer cancel()
	if _, loaded := a.compactionCancels.LoadOrStore(requestID, cancel); loaded {
		return "", fmt.Errorf("AI_COMPACTION_DUPLICATE_REQUEST")
	}
	defer a.compactionCancels.Delete(requestID)
	if protocol == "copilot" {
		return a.summarizeCopilot(ctx, apiKey, model, neutral)
	}
	client, err := a.llmInferenceClientFor(proxyID)
	if err != nil {
		return "", err
	}
	if proxyID != "" && proxyID != session.ProxyIDSystem {
		defer client.CloseIdleConnections()
	}

	if protocol == "chatgpt" {
		manager, err := a.chatGPTAuthManager()
		if err != nil {
			return "", err
		}
		shared, err := a.llmClientFor(proxyID)
		if err != nil {
			return "", err
		}
		accessToken, err := manager.AccountTokenWithClient(ctx, apiKey, shared)
		if err != nil {
			return "", err
		}
		return a.summarizeChatGPTPlan(ctx, client, accessToken, manager.ResponsesEndpoint(), model, userAgent, neutral)
	}

	// tool_choice "none" deterministically stops the model from answering the
	// handoff request with a tool call (tools ride along only for cache-prefix
	// identity). Non-standard relays may reject the parameter: retry once
	// without it and fall back to the instruction plus response validation.
	summary, err := a.summarizeAttempt(ctx, client, apiKey, baseURL, model, protocol, userAgent, neutral, sessionID, sessionHeader, requestID, true)
	if err != nil && strings.HasSuffix(err.Error(), "HTTP_400") {
		summary, err = a.summarizeAttempt(ctx, client, apiKey, baseURL, model, protocol, userAgent, neutral, sessionID, sessionHeader, requestID, false)
	}
	return summary, err
}

func (a *App) summarizeChatGPTPlan(ctx context.Context, client *http.Client, accessToken, endpoint, model, userAgent string, neutral map[string]interface{}) (string, error) {
	// Context summaries should not run local tools. Preserve the full message
	// history, including prior function-call results, while omitting declarations.
	request := make(map[string]interface{}, len(neutral))
	for key, value := range neutral {
		if key != "tools" && key != "tool_choice" {
			request[key] = value
		}
	}
	body, err := json.Marshal(buildChatGPTPlanRequestBody(model, request))
	if err != nil {
		return "", fmt.Errorf("AI_COMPACTION_INVALID_INPUT")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("AI_COMPACTION_INVALID_INPUT")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	if userAgent == "" {
		userAgent = "uniTerm"
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return "", fmt.Errorf("AI_COMPACTION_HTTP_%d", resp.StatusCode)
	}

	requestID := responsesRequestID(resp.Header)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var output strings.Builder
	completed := false
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := line[len("data: "):]
		if data == "[DONE]" {
			continue
		}
		var event map[string]interface{}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		eventType, _ := event["type"].(string)
		switch eventType {
		case "response.output_text.delta":
			delta, _ := event["delta"].(string)
			if output.Len()+len(delta) > 64*1024 {
				return "", fmt.Errorf("AI_COMPACTION_RESPONSE_TOO_LARGE")
			}
			output.WriteString(delta)
		case "response.completed":
			completed = true
		case "response.failed", "response.incomplete", "response.cancelled", "error":
			return "", responsesStreamError([]byte(data), eventType, requestID)
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return "", err
	}
	if !completed {
		return "", fmt.Errorf("AI_COMPACTION_INCOMPLETE")
	}
	payload, err := json.Marshal(map[string]interface{}{
		"status": "completed",
		"output": []interface{}{map[string]interface{}{
			"type": "message",
			"content": []interface{}{map[string]interface{}{
				"type": "output_text", "text": output.String(),
			}},
		}},
	})
	if err != nil {
		return "", fmt.Errorf("AI_COMPACTION_INVALID_RESPONSE")
	}
	return parseAISummary(payload, "responses")
}

func (a *App) summarizeAttempt(ctx context.Context, client *http.Client, apiKey, baseURL, model, protocol, userAgent string, neutral map[string]interface{}, sessionID, sessionHeader, requestID string, toolChoiceNone bool) (string, error) {
	body, endpoint := summaryProtocolBody(protocol, model, baseURL, neutral, toolChoiceNone)
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if userAgent == "" {
		userAgent = "uniTerm"
	}
	req.Header.Set("User-Agent", userAgent)
	if protocol == "anthropic" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		// Same beta header as the chat path so relays treat both requests alike.
		req.Header.Set("anthropic-beta", "prompt-caching-2024-07-31")
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	// Same session header as the chat path, so a gateway that keys caching /
	// routing on it accepts the summary request too (retry included).
	applySessionHeader(req, sessionHeader, sessionID, baseURL)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
	if err != nil {
		return "", err
	}
	if len(data) > 2*1024*1024 {
		return "", fmt.Errorf("AI_COMPACTION_RESPONSE_TOO_LARGE")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("AI_COMPACTION_HTTP_%d", resp.StatusCode)
	}
	summary, err := parseAISummary(data, protocol)
	if err != nil {
		return "", err
	}
	if usage := extractSummaryUsage(data, protocol); usage != nil && requestID != "" {
		a.emit("ai:usage", map[string]interface{}{
			"requestId": requestID,
			"usage":     usage,
		})
	}
	return summary, nil
}

// summaryProtocolBody assembles the wire body for the compaction request from
// the protocol-neutral body the frontend builds for chat. Message and tool
// conversion reuse the chat converters, so the serialized history — the part
// provider cache keys are computed over — is identical to the conversation
// request the prefix cache was filled from. The remaining keys (stream,
// max_tokens, tool_choice) do not participate in provider cache keys.
func summaryProtocolBody(protocol, model, baseURL string, neutral map[string]interface{}, toolChoiceNone bool) (map[string]interface{}, string) {
	base := strings.TrimRight(baseURL, "/")
	hasTools := false
	if tools, ok := neutral["tools"].([]interface{}); ok && len(tools) > 0 {
		hasTools = true
	}
	switch protocol {
	case "anthropic":
		// The neutral body is already Anthropic-shaped; clone before patching
		// so a tool_choice retry starts from the untouched body.
		body := make(map[string]interface{}, len(neutral)+1)
		for k, v := range neutral {
			body[k] = v
		}
		body["stream"] = false
		body["max_tokens"] = aiSummaryMaxTokens
		if toolChoiceNone && hasTools {
			body["tool_choice"] = map[string]string{"type": "none"}
		}
		if strings.HasSuffix(base, "/v1") {
			return body, base + "/messages"
		}
		return body, base + "/v1/messages"
	case "responses":
		body := map[string]interface{}{
			"model":             model,
			"stream":            false,
			"max_output_tokens": aiSummaryMaxTokens,
		}
		for _, key := range []string{"thinking", "reasoning"} {
			if value, ok := neutral[key]; ok {
				body[key] = value
			}
		}
		if system, ok := neutral["system"].(string); ok && system != "" {
			body["instructions"] = system
		}
		if tools, ok := neutral["tools"].([]interface{}); ok {
			var respTools []map[string]interface{}
			for _, t := range tools {
				if tm, ok := t.(map[string]interface{}); ok {
					respTools = append(respTools, anthropicToolToResponses(tm))
				}
			}
			if len(respTools) > 0 {
				body["tools"] = respTools
			}
		}
		var input []map[string]interface{}
		if msgs, ok := neutral["messages"].([]interface{}); ok {
			for _, m := range msgs {
				if mm, ok := m.(map[string]interface{}); ok {
					input = append(input, convertAnthropicMessageToResponses(mm)...)
				}
			}
		}
		body["input"] = input
		if toolChoiceNone && hasTools {
			body["tool_choice"] = "none"
		}
		return body, base + "/responses"
	default:
		body := map[string]interface{}{
			"model":  model,
			"stream": false,
		}
		for _, key := range []string{"thinking", "reasoning_effort"} {
			if value, ok := neutral[key]; ok {
				body[key] = value
			}
		}
		// Native OpenAI reasoning models use a combined reasoning/answer limit.
		if isOfficialOpenAIURL(baseURL) && (strings.HasPrefix(model, "gpt-5") || strings.HasPrefix(model, "gpt-6") || strings.HasPrefix(model, "o1") || strings.HasPrefix(model, "o3") || strings.HasPrefix(model, "o4")) {
			body["max_completion_tokens"] = aiSummaryMaxTokens
		} else {
			body["max_tokens"] = aiSummaryMaxTokens
		}
		if tools, ok := neutral["tools"].([]interface{}); ok {
			var oaiTools []map[string]interface{}
			for _, t := range tools {
				if tm, ok := t.(map[string]interface{}); ok {
					oaiTools = append(oaiTools, anthropicToolToOpenAI(tm))
				}
			}
			if len(oaiTools) > 0 {
				body["tools"] = oaiTools
			}
		}
		var oaiMessages []map[string]interface{}
		if system, ok := neutral["system"].(string); ok && system != "" {
			oaiMessages = append(oaiMessages, map[string]interface{}{
				"role":    "system",
				"content": system,
			})
		}
		if msgs, ok := neutral["messages"].([]interface{}); ok {
			for _, m := range msgs {
				if mm, ok := m.(map[string]interface{}); ok {
					oaiMessages = append(oaiMessages, convertAnthropicMessageToOpenAI(mm)...)
				}
			}
		}
		body["messages"] = oaiMessages
		if toolChoiceNone && hasTools {
			body["tool_choice"] = "none"
		}
		return body, base + "/chat/completions"
	}
}

func (a *App) CancelAICompaction(requestID string) {
	if c, ok := a.compactionCancels.Load(requestID); ok {
		c.(context.CancelFunc)()
	}
}

// A truncated handoff is still worth accepting when a substantial part of it
// was written: failing the whole compaction over a cut-off tail costs more
// than the missing ending. Below this length the truncation is treated as
// useless and rejected.
const aiSummaryMinTruncatedChars = 500

func parseAISummary(data []byte, protocol string) (string, error) {
	var payload struct {
		Error      json.RawMessage `json:"error"`
		StopReason string          `json:"stop_reason"`
		Status     string          `json:"status"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", fmt.Errorf("AI_COMPACTION_INVALID_RESPONSE")
	}
	if len(payload.Error) > 0 && string(payload.Error) != "null" {
		return "", fmt.Errorf("AI_COMPACTION_API_ERROR")
	}
	var text strings.Builder
	switch protocol {
	case "anthropic":
		for _, block := range payload.Content {
			if block.Type == "text" {
				text.WriteString(block.Text)
			}
		}
		// Reasoning shares max_tokens with the visible text, so a long
		// thinking pass can end the response with max_tokens mid-handoff.
		if payload.StopReason != "end_turn" &&
			!(payload.StopReason == "max_tokens" &&
				len(strings.TrimSpace(text.String())) >= aiSummaryMinTruncatedChars) {
			return "", fmt.Errorf("AI_COMPACTION_INCOMPLETE")
		}
	case "responses":
		if payload.Status != "completed" {
			return "", fmt.Errorf("AI_COMPACTION_INCOMPLETE")
		}
		for _, item := range payload.Output {
			if item.Type == "message" {
				for _, block := range item.Content {
					if block.Type == "output_text" {
						text.WriteString(block.Text)
					}
				}
			}
		}
	default:
		if len(payload.Choices) != 1 {
			return "", fmt.Errorf("AI_COMPACTION_INCOMPLETE")
		}
		finish := payload.Choices[0].FinishReason
		content := payload.Choices[0].Message.Content
		if finish != "stop" &&
			!(finish == "length" && len(strings.TrimSpace(content)) >= aiSummaryMinTruncatedChars) {
			return "", fmt.Errorf("AI_COMPACTION_INCOMPLETE")
		}
		text.WriteString(content)
	}
	summary := strings.TrimSpace(text.String())
	if summary == "" || len(summary) > 64*1024 {
		return "", fmt.Errorf("AI_COMPACTION_EMPTY_OR_OVERSIZED")
	}
	return summary, nil
}

func responsesRequestID(header http.Header) string {
	for _, key := range []string{"X-Request-Id", "X-Tt-Logid", "Request-Id"} {
		if id := header.Get(key); id != "" {
			return id
		}
	}
	return ""
}

// Decode error details from the original payload, not the intentionally
// narrow streaming delta struct. Do not echo response output or request input.
func responsesStreamError(data []byte, eventType, requestID string) error {
	var event map[string]interface{}
	_ = json.Unmarshal(data, &event)
	details := map[string]string{"type": eventType}
	copyFields := func(object map[string]interface{}, keys ...string) {
		for _, key := range keys {
			var value string
			switch v := object[key].(type) {
			case string:
				value = v
			case float64:
				value = fmt.Sprint(v)
			}
			if value == "" {
				continue
			}
			if len(value) > 2048 {
				value = strings.ToValidUTF8(value[:2048], "") + "..."
			}
			details[key] = value
		}
	}
	copyFields(event, "code", "message", "param", "request_id")
	if message, ok := event["error"].(string); ok {
		copyFields(map[string]interface{}{"message": message}, "message")
	}
	if detail, ok := event["error"].(map[string]interface{}); ok {
		copyFields(detail, "code", "message", "param", "request_id")
	}
	if response, ok := event["response"].(map[string]interface{}); ok {
		copyFields(response, "status", "request_id")
		if id, ok := response["id"].(string); ok {
			copyFields(map[string]interface{}{"response_id": id}, "response_id")
		}
		if detail, ok := response["error"].(map[string]interface{}); ok {
			copyFields(detail, "code", "message", "param", "request_id")
		}
		if detail, ok := response["incomplete_details"].(map[string]interface{}); ok {
			copyFields(detail, "reason")
		}
	}
	if detail, ok := event["incomplete_details"].(map[string]interface{}); ok {
		copyFields(detail, "reason")
	}
	if requestID != "" {
		copyFields(map[string]interface{}{"request_id": requestID}, "request_id")
	}
	if details["message"] == "" && details["code"] == "" && details["reason"] == "" {
		details["message"] = "upstream returned an error without code or message"
	}
	body, _ := json.Marshal(details)
	return fmt.Errorf("responses stream error: %s", body)
}

// CancelChatStream cancels the currently active ChatCompletion stream.
func (a *App) CancelChatStream() {
	if c := a.chatCancel.Load(); c != nil {
		(*c)()
	}
}

// ModelInfo represents a model entry from a models list response.
type ModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

// modelFetchAuth selects the credential header used while probing a model list.
type modelFetchAuth int

const (
	modelFetchAuthBearer modelFetchAuth = iota
	modelFetchAuthAnthropicKey
)

type modelListPage struct {
	Entries []ModelInfo
	HasMore bool
	LastID  string
}

// FetchModels fetches the available model list. openai/responses hit an
// OpenAI-compatible /models endpoint with a Bearer token; anthropic hits
// /v1/models with the x-api-key + anthropic-version headers, falling back to
// Bearer for gateways that only accept auth tokens.
func (a *App) FetchModels(apiKey, baseURL, protocol string, proxyID string) ([]ModelInfo, error) {
	if protocol == "copilot" {
		manager, err := a.copilotAuthManager()
		if err != nil {
			return nil, err
		}
		ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
		defer cancel()
		models, err := manager.ListModels(ctx, apiKey)
		if err != nil {
			return nil, err
		}
		result := make([]ModelInfo, 0, len(models))
		for _, model := range models {
			result = append(result, ModelInfo{ID: model.ID, DisplayName: model.Name})
		}
		return result, nil
	}
	// For the ChatGPT plan provider, apiKey is an opaque local account ID, not
	// a bearer token. Resolve it in the backend keychain and expose only models.
	if protocol == "chatgpt" {
		manager, err := a.chatGPTAuthManager()
		if err != nil {
			return nil, err
		}
		client, err := a.llmClientFor(proxyID)
		if err != nil {
			return nil, err
		}
		models, err := manager.ListModelsWithClient(context.Background(), apiKey, client)
		if err != nil {
			return nil, err
		}
		result := make([]ModelInfo, 0, len(models))
		for _, model := range models {
			result = append(result, ModelInfo{ID: model.ID, DisplayName: model.DisplayName})
		}
		return result, nil
	}

	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("base URL is empty")
	}

	// F-208: share the same transport as the LLM clients so the model
	// list call also benefits from the keep-alive pool; the request
	// itself carries its own deadline via the per-request context —
	// generous enough to cover a slow first proxy handshake.
	client, err := a.llmClientFor(proxyID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return fetchModelList(ctx, client, apiKey, base, protocol)
}

// fetchModelList probes candidate model-list endpoints in order. Providers put
// the list at different paths (version suffix, Anthropic-compatible subpath,
// custom gateway prefix, provider-specific alias), so a single guessed URL
// misses many of them.
func fetchModelList(ctx context.Context, client *http.Client, apiKey, base, protocol string) ([]ModelInfo, error) {
	candidates := buildModelFetchURLs(base, protocol)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("cannot derive models endpoint from base URL")
	}
	authModes := []modelFetchAuth{modelFetchAuthBearer}
	if protocol == "anthropic" {
		authModes = []modelFetchAuth{modelFetchAuthAnthropicKey, modelFetchAuthBearer}
	}

	var lastErr error
	for _, candidate := range candidates {
		for _, auth := range authModes {
			page, status, err := fetchModelPage(ctx, client, candidate, apiKey, auth)
			if err == nil {
				return collectModelPages(ctx, client, candidate, apiKey, auth, page), nil
			}
			lastErr = err
			if status == 0 {
				return nil, err
			}
			if status == http.StatusUnauthorized || status == http.StatusForbidden {
				continue
			}
			if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
				break
			}
			return nil, err
		}
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("failed to fetch models")
}

func fetchModelPage(ctx context.Context, client *http.Client, endpoint, apiKey string, auth modelFetchAuth) (modelListPage, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return modelListPage{}, 0, err
	}
	req.Header.Set("User-Agent", "uniTerm")
	applyModelFetchAuth(req, apiKey, auth)
	res, err := client.Do(req)
	if err != nil {
		return modelListPage{}, 0, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return modelListPage{}, 0, err
	}
	if res.StatusCode != http.StatusOK {
		return modelListPage{}, res.StatusCode, fmt.Errorf("HTTP %d: %s", res.StatusCode, truncateModelFetchBody(string(body)))
	}
	page, err := parseModelListBody(body)
	if err != nil {
		return modelListPage{}, res.StatusCode, err
	}
	return page, res.StatusCode, nil
}

func applyModelFetchAuth(req *http.Request, apiKey string, auth modelFetchAuth) {
	if auth == modelFetchAuthAnthropicKey {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		return
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
}

func parseModelListBody(body []byte) (modelListPage, error) {
	var envelope struct {
		Data    json.RawMessage `json:"data"`
		Models  json.RawMessage `json:"models"`
		HasMore json.RawMessage `json:"has_more"`
		LastID  json.RawMessage `json:"last_id"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return modelListPage{}, fmt.Errorf("failed to parse models response: %w", err)
	}
	page := modelListPage{
		HasMore: strings.TrimSpace(string(envelope.HasMore)) == "true",
		LastID:  rawJSONString(envelope.LastID),
	}
	if entries := parseModelDataEntries(envelope.Data); len(entries) > 0 {
		page.Entries = entries
		return page, nil
	}
	page.Entries = parseModelCatalogEntries(envelope.Models)
	return page, nil
}

// parseModelDataEntries reads OpenAI/Anthropic style data[] entries. Fields
// are decoded individually so an unexpected shape in one field does not drop
// the rest of the list.
func parseModelDataEntries(raw json.RawMessage) []ModelInfo {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil
	}
	models := make([]ModelInfo, 0, len(entries))
	for _, entry := range entries {
		id := firstNonEmpty(rawJSONString(entry["id"]), rawJSONString(entry["slug"]))
		if id == "" {
			continue
		}
		display := firstNonEmpty(rawJSONString(entry["display_name"]), rawJSONString(entry["name"]))
		models = append(models, ModelInfo{ID: id, DisplayName: display})
	}
	return models
}

// parseModelCatalogEntries reads models[] entries used by some gateways and
// Responses catalogs: slug first, then id, then a Google-style models/<id> name.
func parseModelCatalogEntries(raw json.RawMessage) []ModelInfo {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil
	}
	models := make([]ModelInfo, 0, len(entries))
	for _, entry := range entries {
		id := firstNonEmpty(rawJSONString(entry["slug"]), rawJSONString(entry["id"]))
		name := strings.TrimSpace(rawJSONString(entry["name"]))
		if id == "" {
			rest, ok := strings.CutPrefix(name, "models/")
			if !ok || rest == "" {
				continue
			}
			id = rest
			name = ""
		} else if rest, ok := strings.CutPrefix(name, "models/"); ok {
			name = rest
		}
		display := firstNonEmpty(rawJSONString(entry["display_name"]), name)
		models = append(models, ModelInfo{ID: id, DisplayName: display})
	}
	return models
}

func rawJSONString(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return ""
	}
	var value string
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return ""
	}
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// collectModelPages follows Anthropic-style has_more/last_id pagination and
// keeps whatever was already received if a later page fails.
func collectModelPages(ctx context.Context, client *http.Client, endpoint, apiKey string, auth modelFetchAuth, first modelListPage) []ModelInfo {
	all := append([]ModelInfo(nil), first.Entries...)
	if !first.HasMore || first.LastID == "" {
		return dedupeAndSortModelInfos(all)
	}
	seen := make(map[string]struct{}, len(all))
	for _, model := range all {
		seen[model.ID] = struct{}{}
	}
	deadline := time.Now().Add(modelFetchPagingBudget)
	limits := []int{1000, 100, 0}
	limitIdx := 0
	cursor := first.LastID
	for pageNum := 0; pageNum < modelFetchMaxPages; pageNum++ {
		if time.Now().After(deadline) {
			break
		}
		var page modelListPage
		pageOK := false
		for limitIdx < len(limits) {
			pageURL, err := buildModelPageURL(endpoint, cursor, limits[limitIdx])
			if err != nil {
				return dedupeAndSortModelInfos(all)
			}
			pageCtx, cancel := context.WithDeadline(ctx, deadline)
			next, status, err := fetchModelPage(pageCtx, client, pageURL, apiKey, auth)
			cancel()
			if err != nil {
				if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
					limitIdx++
					continue
				}
				return dedupeAndSortModelInfos(all)
			}
			page = next
			pageOK = true
			break
		}
		if !pageOK {
			break
		}
		before := len(all)
		for _, model := range page.Entries {
			if _, exists := seen[model.ID]; exists {
				continue
			}
			seen[model.ID] = struct{}{}
			all = append(all, model)
		}
		if !page.HasMore || page.LastID == "" || len(all) == before {
			break
		}
		cursor = page.LastID
	}
	return dedupeAndSortModelInfos(all)
}

func buildModelPageURL(endpoint, afterID string, limit int) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("after_id", afterID)
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	} else {
		query.Del("limit")
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func dedupeAndSortModelInfos(models []ModelInfo) []ModelInfo {
	seen := make(map[string]struct{}, len(models))
	out := make([]ModelInfo, 0, len(models))
	for _, model := range models {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		model.ID = id
		out = append(out, model)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func truncateModelFetchBody(body string) string {
	const maxChars = 512
	body = strings.TrimSpace(body)
	runes := []rune(body)
	if len(runes) <= maxChars {
		return body
	}
	return string(runes[:maxChars]) + "…"
}

const (
	modelFetchMaxPages     = 20
	modelFetchPagingBudget = 15 * time.Second
)

// Known Anthropic-compatible subpaths; longest first so /api/anthropic wins
// over /anthropic.
var knownModelCompatSuffixes = []string{
	"/api/claudecode",
	"/api/anthropic",
	"/apps/anthropic",
	"/api/coding",
	"/claudecode",
	"/anthropic",
	"/step_plan",
	"/coding",
	"/claude",
}

// buildModelFetchURLs returns candidate model-list URLs in probe order,
// mirroring the conventions of OpenAI-compatible gateways:
//   - version suffix /v{N}: {base}/models, plus {base}/v1/models when N != 1
//   - Anthropic-compatible subpaths stripped to the origin root
//   - custom gateway prefixes probed at {base}/models
//   - provider-specific aliases (Baidu Qianfan)
func buildModelFetchURLs(base, protocol string) []string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil
	}
	if root, ok := modelBaseFromFullEndpoint(base); ok {
		base = root
	}

	var candidates []string
	if endsWithVersionSegment(base) {
		candidates = append(candidates, base+"/models")
		if !strings.HasSuffix(base, "/v1") {
			candidates = append(candidates, base+"/v1/models")
		}
	} else {
		candidates = append(candidates, base+"/v1/models")
	}

	if stripped, ok := stripModelCompatSuffix(base); ok && !isVolcenginePlanOrCodingBase(base) {
		root := strings.TrimRight(stripped, "/")
		if root != "" && strings.Contains(root, "://") {
			candidates = append(candidates, root+"/v1/models", root+"/models")
			if strings.HasSuffix(base, "/apps/anthropic") {
				candidates = append(candidates, root+"/compatible-mode/v1/models")
			}
		}
	} else if !isOriginOnlyURL(base) {
		candidates = append(candidates, base+"/models")
	}

	candidates = append(candidates, baiduQianfanModelURLs(base)...)

	return dedupeStrings(candidates)
}

// modelBaseFromFullEndpoint tolerates configs that store a full endpoint URL
// instead of a base URL.
func modelBaseFromFullEndpoint(base string) (string, bool) {
	u, err := url.Parse(base)
	if err != nil {
		return base, false
	}
	path := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/chat/completions", "/v1/messages", "/messages", "/responses", "/completions"} {
		if strings.HasSuffix(path, suffix) {
			root := strings.TrimSuffix(path, suffix)
			if root == "" {
				root = "/"
			}
			u.Path = root
			u.RawQuery = ""
			return strings.TrimRight(u.String(), "/"), true
		}
	}
	return base, false
}

func stripModelCompatSuffix(base string) (string, bool) {
	for _, suffix := range knownModelCompatSuffixes {
		if strings.HasSuffix(base, suffix) {
			return base[:len(base)-len(suffix)], true
		}
	}
	return "", false
}

func endsWithVersionSegment(raw string) bool {
	path := raw
	if u, err := url.Parse(raw); err == nil {
		path = strings.TrimRight(u.Path, "/")
	}
	idx := strings.LastIndex(path, "/")
	last := path[idx+1:]
	if len(last) < 2 || last[0] != 'v' {
		return false
	}
	for _, r := range last[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isOriginOnlyURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.Trim(u.Path, "/") == ""
}

func isVolcenginePlanOrCodingBase(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, ".volces.com") && !strings.HasSuffix(host, ".bytepluses.com") {
		return false
	}
	path := strings.TrimRight(u.Path, "/")
	return strings.HasPrefix(path, "/api/plan") || strings.HasPrefix(path, "/api/coding")
}

// baiduQianfanModelURLs adds Baidu Qianfan aliases. Its OpenAI-compatible /v2
// base does not expose /models (403), while the catalog lives at /v1/models;
// Anthropic-compatible /anthropic/<plan> entries map to /v2/<plan>/models.
func baiduQianfanModelURLs(base string) []string {
	u, err := url.Parse(base)
	if err != nil || !strings.EqualFold(u.Hostname(), "qianfan.baidubce.com") {
		return nil
	}
	origin := u.Scheme + "://" + u.Host
	path := strings.TrimRight(u.Path, "/")
	var urls []string
	if rest, ok := strings.CutPrefix(path, "/anthropic/"); ok && rest != "" {
		urls = append(urls, origin+"/v2/"+rest+"/models")
	}
	urls = append(urls, origin+"/v1/models")
	return urls
}

func dedupeStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		duplicate := false
		for _, existing := range out {
			if existing == value {
				duplicate = true
				break
			}
		}
		if !duplicate {
			out = append(out, value)
		}
	}
	return out
}

// SkillsStore methods

func (a *App) ListSkills() ([]store.SkillMeta, error) {
	if a.skillsStore == nil {
		return nil, fmt.Errorf("skills store not initialized")
	}
	return a.skillsStore.List()
}

func (a *App) GetSkillBody(name string) (string, error) {
	if a.skillsStore == nil {
		return "", fmt.Errorf("skills store not initialized")
	}
	return a.skillsStore.GetBody(name)
}

func (a *App) GetSkillFile(name, relPath string) (string, error) {
	if a.skillsStore == nil {
		return "", fmt.Errorf("skills store not initialized")
	}
	return a.skillsStore.GetSkillFile(name, relPath)
}

func (a *App) ListSkillFiles(name string) (store.SkillFileList, error) {
	if a.skillsStore == nil {
		return store.SkillFileList{}, fmt.Errorf("skills store not initialized")
	}
	return a.skillsStore.ListSkillFiles(name)
}

func (a *App) SetSkillEnabled(name string, enabled bool) error {
	if a.skillsStore == nil {
		return fmt.Errorf("skills store not initialized")
	}
	err := a.skillsStore.SetEnabled(name, enabled)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) SetSkillLocked(name string, locked bool) error {
	if a.skillsStore == nil {
		return fmt.Errorf("skills store not initialized")
	}
	err := a.skillsStore.SetLocked(name, locked)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) SetSkillSortOrder(name string, order int) error {
	if a.skillsStore == nil {
		return fmt.Errorf("skills store not initialized")
	}
	err := a.skillsStore.SetSortOrder(name, order)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) DeleteSkill(name string) error {
	if a.skillsStore == nil {
		return fmt.Errorf("skills store not initialized")
	}
	err := a.skillsStore.Delete(name)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) ImportSkillFromDir(srcDir string) (string, error) {
	if a.skillsStore == nil {
		return "", fmt.Errorf("skills store not initialized")
	}
	srcDir, err := a.confineLocalPath(srcDir)
	if err != nil {
		return "", err
	}
	name, err := a.skillsStore.ImportFromDir(srcDir)
	if err == nil {
		a.triggerAutoSync()
	}
	return name, err
}

func (a *App) ImportSkillFromZip(zipPath string) (string, error) {
	if a.skillsStore == nil {
		return "", fmt.Errorf("skills store not initialized")
	}
	zipPath, err := a.confineLocalPath(zipPath)
	if err != nil {
		return "", err
	}
	name, err := a.skillsStore.ImportFromZip(zipPath)
	if err == nil {
		a.triggerAutoSync()
	}
	return name, err
}

func (a *App) CreateSkill(name, description, body string) error {
	if a.skillsStore == nil {
		return fmt.Errorf("skills store not initialized")
	}
	err := a.skillsStore.CreateSkill(name, description, body)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) SaveSkill(name, description, body string) error {
	if a.skillsStore == nil {
		return fmt.Errorf("skills store not initialized")
	}
	err := a.skillsStore.SaveSkill(name, description, body)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

// RecentStore methods

// F-320: typed payloads for the ai:* Wails events. Replacing the
// per-token `map[string]interface{}` literal with a fixed struct saves
// the alloc per event; the json.Marshal on the Wails side now writes
// the same JSON shape (lowercase keys) so the frontend contract is
// unchanged.
type aiTokenEvent struct {
	RequestID string `json:"requestId,omitempty"`
	Text      string `json:"text"`
	Index     int    `json:"index"`
}

type aiBlockStartEvent struct {
	RequestID    string                 `json:"requestId,omitempty"`
	Index        int                    `json:"index"`
	ContentBlock map[string]interface{} `json:"content_block"`
}

type aiContentBlockStopEvent struct {
	RequestID string `json:"requestId,omitempty"`
	Index     int    `json:"index"`
}

type aiInputJsonDeltaEvent struct {
	RequestID   string `json:"requestId,omitempty"`
	PartialJSON string `json:"partial_json"`
}

// aiThinkingEvent carries streamed reasoning/thinking text (Anthropic
// thinking_delta, OpenAI delta.reasoning_content, or Responses reasoning
// summary deltas). The frontend appends these to the current assistant
// message's thinking buffer and renders them in the collapsible thinking box.
type aiThinkingEvent struct {
	RequestID string `json:"requestId,omitempty"`
	Text      string `json:"text"`
	Index     int    `json:"index"`
}

type aiMessageStartEvent struct {
	RequestID string `json:"requestId,omitempty"`
	Role      string `json:"role"`
}

type aiDoneEvent struct {
	RequestID  string                 `json:"requestId,omitempty"`
	Message    map[string]interface{} `json:"message"`
	Usage      map[string]interface{} `json:"usage,omitempty"`
	StopReason string                 `json:"stop_reason"`
}

var finalMsgPool = stdsync.Pool{
	New: func() any {
		b := &bytes.Buffer{}
		b.Grow(4 * 1024)
		return b
	},
}

// F-306: typed SSE shapes for OpenAI Chat Completions. Only the few
// fields the loop reads (delta.content, delta.tool_calls[], choice.finish_reason)
// get decoded; the rest is discarded by the json decoder.
type openaiDeltaToolCall struct {
	Index    *int   `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type openaiStreamDelta struct {
	Content          string                `json:"content"`
	ReasoningContent string                `json:"reasoning_content"`
	ToolCalls        []openaiDeltaToolCall `json:"tool_calls"`
}

type openaiStreamChoice struct {
	Delta        openaiStreamDelta `json:"delta"`
	FinishReason string            `json:"finish_reason"`
}

type openaiStreamEvent struct {
	Choices []openaiStreamChoice `json:"choices"`
	Usage   *openaiUsagePayload  `json:"usage,omitempty"`
	Error   json.RawMessage      `json:"error"`
}

// F-306: typed SSE shapes for OpenAI Responses events. The wrapper
// captures the discriminator + output_index; nested item fields are
// decoded lazily per branch so we skip the ~99% of fields the loop
// discards.
type responsesStreamItem struct {
	Type   string `json:"type"`
	CallID string `json:"call_id"`
	Name   string `json:"name"`
}

type responsesStreamEvent struct {
	Type        string          `json:"type"`
	OutputIndex int             `json:"output_index"`
	Item        json.RawMessage `json:"item"`
	Response    json.RawMessage `json:"response"`
	Delta       string          `json:"delta"`
}

// --- Attachment support (merged from app_ai_attachment.go) ---

// Attachment support for the AI assistant.
//
// uniTerm is a model proxy: it never performs OCR, image recognition or any
// other multimodal inference itself. Attachments are validated here and then
// forwarded verbatim to the upstream multimodal model, which does the actual
// understanding. The frontend builds Anthropic-format content blocks; this
// file is the backend half — the safety net that keeps a malformed or
// oversized payload from reaching (and being rejected by) the upstream API,
// plus the block translation the OpenAI / Responses converters need.
//
// The limits below are mirrored in frontend/src/services/attachments.ts
// (ATTACHMENT_LIMITS). Keep both in sync: the frontend owns the user-facing
// validation messages, this file owns the enforcement that cannot be bypassed
// from the renderer.
const (
	// AttachmentMaxImageBytes caps one image attachment (5 MiB decoded).
	AttachmentMaxImageBytes = 5 * 1024 * 1024
	// AttachmentMaxTextBytes caps one text-file attachment (5 MiB).
	AttachmentMaxTextBytes = 5 * 1024 * 1024
	// AttachmentMaxImageSide is the longest-edge pixel cap for one image.
	// Providers reject oversized frames independently of byte size —
	// Anthropic refuses anything above 8000 x 8000 px — and a tall or wide
	// screenshot can easily be under the byte cap yet over this one.
	AttachmentMaxImageSide = 8000
	// AttachmentMaxImagesPerMessage is the hard ceiling on images inside one
	// upstream message. The product rule is AttachmentImagesPerMessage (see
	// below), but a single API message can legitimately carry more: aiStore
	// merges consecutive user messages when an assistant turn produced nothing
	// (a failed request, a cancelled turn), so two pasted screenshots from two
	// turns become one message. This ceiling only stops a runaway payload; it
	// is deliberately above the product rule so that legitimate history is
	// never rejected.
	AttachmentMaxImagesPerMessage = 8
	// AttachmentMaxTextFilesPerMessage caps text files per user message.
	AttachmentMaxTextFilesPerMessage = 3
)

// Sentinel errors surfaced to the frontend. The renderer matches on these
// prefixes and renders a localized, human-readable message — upstream 400
// bodies are never shown to the user for attachment failures.
var (
	errAttachmentTooLarge        = errors.New("AI_ATTACHMENT_TOO_LARGE")
	errAttachmentUnsupportedType = errors.New("AI_ATTACHMENT_UNSUPPORTED_TYPE")
	errAttachmentTooMany         = errors.New("AI_ATTACHMENT_TOO_MANY")
	errAttachmentEmpty           = errors.New("AI_ATTACHMENT_EMPTY")
	errAttachmentInvalid         = errors.New("AI_ATTACHMENT_INVALID")
	// errAttachmentTooLargePixels is the pixel-side counterpart of
	// errAttachmentTooLarge: the bytes fit but the frame does not.
	errAttachmentTooLargePixels = errors.New("AI_ATTACHMENT_TOO_LARGE_PIXELS")
	// errAttachmentUnsupportedByModel is returned instead of the raw upstream
	// body when a request carrying images is rejected in a way that indicates
	// the target model / endpoint has no vision support.
	errAttachmentUnsupportedByModel = errors.New("AI_ATTACHMENT_UNSUPPORTED_BY_MODEL")
)

// attachmentImageMediaTypes is the image whitelist. Mirrors
// ATTACHMENT_IMAGE_TYPES in the frontend service.
var attachmentImageMediaTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/jpg":  true,
	"image/gif":  true,
	"image/webp": true,
}

// anthropicImageBlockToDataURL renders an Anthropic image content block as a
// data URL and enforces the image whitelist / size cap.
//
//	{"type":"image","source":{"type":"base64","media_type":"image/png","data":"..."}}
//	  -> "data:image/png;base64,..."
//
// Only base64 sources are accepted: the renderer always inlines clipboard and
// file bytes, so a remote URL source would mean the model fetches an
// arbitrary address on the user's behalf.
func anthropicImageBlockToDataURL(block map[string]interface{}) (string, error) {
	source, ok := block["source"].(map[string]interface{})
	if !ok {
		return "", errAttachmentInvalid
	}
	if srcType, _ := source["type"].(string); srcType != "base64" {
		return "", errAttachmentUnsupportedType
	}

	mediaType := strings.ToLower(strings.TrimSpace(stringField(source, "media_type")))
	if !attachmentImageMediaTypes[mediaType] {
		return "", errAttachmentUnsupportedType
	}

	data := strings.TrimSpace(stringField(source, "data"))
	if data == "" {
		return "", errAttachmentEmpty
	}

	// Decode to measure the *real* byte count: base64 length alone is a poor
	// proxy (padding would push a file that is exactly at the limit over it).
	// This also rejects payloads that are not valid base64 before they reach
	// the upstream API.
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", errAttachmentInvalid
	}
	if len(decoded) == 0 {
		return "", errAttachmentEmpty
	}
	if len(decoded) > AttachmentMaxImageBytes {
		return "", errAttachmentTooLarge
	}

	// Byte size is only half of the upstream contract: providers also cap the
	// frame itself (Anthropic: 8000 x 8000 px), and a long screenshot is often
	// tiny in bytes yet thousands of pixels tall. DecodeConfig reads just the
	// image header, so this stays cheap. The whitelist has already pinned the
	// media type to png/jpeg, so the registered decoders cover every payload
	// that can get here; an undecodable header means the "image" is corrupt
	// and would be rejected upstream anyway.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(decoded))
	if err != nil {
		return "", errAttachmentInvalid
	}
	if cfg.Width > AttachmentMaxImageSide || cfg.Height > AttachmentMaxImageSide {
		return "", errAttachmentTooLargePixels
	}

	return "data:" + mediaType + ";base64," + data, nil
}

func stringField(m map[string]interface{}, key string) string {
	s, _ := m[key].(string)
	return s
}

// validateRequestAttachments walks every message in an Anthropic-format
// request and enforces the per-message attachment limits. Runs before any
// upstream call so the user gets a readable, localized message instead of a
// provider 400.
func validateRequestAttachments(reqBody map[string]interface{}) error {
	msgs, ok := reqBody["messages"].([]interface{})
	if !ok {
		return nil
	}
	for _, m := range msgs {
		msg, ok := m.(map[string]interface{})
		if !ok {
			continue
		}
		blocks, ok := msg["content"].([]interface{})
		if !ok {
			continue
		}

		images := 0
		for _, raw := range blocks {
			block, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			if bType, _ := block["type"].(string); bType != "image" {
				continue
			}
			images++
			if images > AttachmentMaxImagesPerMessage {
				return errAttachmentTooMany
			}
			if _, err := anthropicImageBlockToDataURL(block); err != nil {
				return err
			}
		}
	}
	return nil
}

// requestHasImageAttachment reports whether any message carries an image
// block. Used to decide how to phrase an upstream rejection.
func requestHasImageAttachment(reqBody map[string]interface{}) bool {
	msgs, ok := reqBody["messages"].([]interface{})
	if !ok {
		return false
	}
	for _, m := range msgs {
		msg, ok := m.(map[string]interface{})
		if !ok {
			continue
		}
		blocks, ok := msg["content"].([]interface{})
		if !ok {
			continue
		}
		for _, raw := range blocks {
			if block, ok := raw.(map[string]interface{}); ok {
				if bType, _ := block["type"].(string); bType == "image" {
					return true
				}
			}
		}
	}
	return false
}

// visionRejectionPhrases are the ways providers say "I can't take an image".
var (
	visionSubjectWords     = []string{"image", "vision", "multimodal", "content type"}
	visionRejectionPhrases = []string{
		"not support", "unsupported", "not allowed", "invalid", "unknown", "unrecognized",
	}
	// sizeRejectionPhrases are the ways providers say "this image is too
	// big" — in pixels, since bytes are already capped before dispatch.
	// Both halves must match: an image subject and a size phrase, so a
	// "max_tokens is too large" error is never misclassified.
	sizeRejectionPhrases = []string{
		"exceed", "too large", "dimension", "resolution", "width", "height", "pixel",
	}
)

// isImageSizeRejection reports whether an upstream error message means "the
// image frame is over the provider's pixel limits" rather than "no vision".
// The local pre-flight uses the Anthropic limits, but other providers cap
// tighter, so a frame that passes locally can still be refused upstream.
func isImageSizeRejection(detail string) bool {
	lower := strings.ToLower(detail)
	if !isVisionSubject(lower) {
		return false
	}
	for _, phrase := range sizeRejectionPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// isVisionSubject reports whether the error text is about images at all.
func isVisionSubject(lower string) bool {
	for _, word := range visionSubjectWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// isVisionRejection reports whether an upstream error message means "this model
// cannot take images" rather than a genuine request bug. Providers word this
// both ways round ("does not support image input", "invalid image_url"), so the
// check is order-independent.
func isVisionRejection(detail string) bool {
	lower := strings.ToLower(detail)
	if !isVisionSubject(lower) {
		return false
	}
	for _, phrase := range visionRejectionPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// upstreamError turns a non-200 upstream response into an error the UI can
// render. Attachment-bearing requests that fail with a vision-related 4xx are
// reported as errAttachmentUnsupportedByModel (plus the upstream's own
// human-readable `error.message`, never the raw JSON/HTML envelope); a
// pixel-limit refusal gets its own sentinel so the UI can suggest downscaling.
// Everything else keeps the pre-existing "HTTP <code>: <body>" behaviour.
func upstreamError(status int, body []byte, hasImages bool) error {
	if hasImages && status >= 400 && status < 500 {
		detail := upstreamErrorDetail(body)
		if isVisionRejection(detail) {
			return fmt.Errorf("%w: %s", errAttachmentUnsupportedByModel, detail)
		}
		if isImageSizeRejection(detail) {
			return fmt.Errorf("%w: %s", errAttachmentTooLargePixels, detail)
		}
	}
	return &aiHTTPError{status: status, err: fmt.Errorf("HTTP %d: %s", status, string(body))}
}

// upstreamErrorDetail extracts the human-readable message from an OpenAI- or
// Anthropic-shaped error body, collapsing whitespace and truncating so a
// hostile or HTML-returning gateway cannot flood the chat panel.
func upstreamErrorDetail(body []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	detail := ""
	if json.Unmarshal(body, &parsed) == nil {
		switch {
		case parsed.Error.Message != "":
			detail = parsed.Error.Message
		case parsed.Message != "":
			detail = parsed.Message
		}
	}
	detail = strings.Join(strings.Fields(detail), " ")
	if len(detail) > 300 {
		detail = detail[:300] + "…"
	}
	return detail
}

// --- Local file drag-drop (merged from app_ai_attachment_file.go) ---
// Local file drag-drop support for the AI composer.
//
// The webview never receives dropped file content: the window runs with
// EnableFileDrop, so OS drops are intercepted at the native layer and arrive
// in the renderer as absolute paths (see the WindowFilesDropped re-emit in
// main.go). The renderer hands each dropped path to this binding, which reads
// the file off disk and returns its bytes base64-encoded; the renderer wraps
// them in a File and reuses the regular attachment pipeline (whitelist,
// per-kind caps, count limits, pixel check — attachments.ts). The caps here
// are the same un-bypassable guard rails as validateRequestAttachments.

// errAttachmentIsDirectory marks a dropped path that is a directory rather
// than a file; the renderer maps it to its own localized message.
var errAttachmentIsDirectory = errors.New("AI_ATTACHMENT_IS_DIRECTORY")

// maxLocalAttachmentReadBytes caps one dropped file read. Mirrors
// AttachmentMaxImageBytes / AttachmentMaxTextBytes (the same value) — the
// renderer owns the per-kind user-facing messages, this owns the enforcement.
const maxLocalAttachmentReadBytes = AttachmentMaxImageBytes

// LocalAttachmentFile is one local file handed to the AI composer's
// drag-drop flow.
type LocalAttachmentFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	DataB64 string `json:"dataB64"`
}

// ReadLocalAttachmentFile reads a local file dropped onto the AI composer.
// Directories, empty files and files over the size cap are rejected before
// reading; anything else is returned with its content base64-encoded.
func (a *App) ReadLocalAttachmentFile(path string) (LocalAttachmentFile, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return LocalAttachmentFile{}, errAttachmentInvalid
	}
	path, err := a.confineLocalPath(path)
	if err != nil {
		return LocalAttachmentFile{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return LocalAttachmentFile{}, err
	}
	if info.IsDir() {
		return LocalAttachmentFile{}, errAttachmentIsDirectory
	}
	if info.Size() == 0 {
		return LocalAttachmentFile{}, errAttachmentEmpty
	}
	if info.Size() > maxLocalAttachmentReadBytes {
		return LocalAttachmentFile{}, errAttachmentTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return LocalAttachmentFile{}, err
	}
	return LocalAttachmentFile{
		Name:    info.Name(),
		Size:    info.Size(),
		DataB64: base64.StdEncoding.EncodeToString(data),
	}, nil
}

// MCP client wiring: uniTerm connects to external MCP servers and feeds their
// tools into the built-in AI assistant. This is the CLIENT half; the SERVER
// half (uniTerm exposed to external agents) lives in app_mcp.go / backend/mcp.
// The two share no state and persist independently.

// ensureMCPClient lazily builds the manager over mcp_clients.json.
func (a *App) ensureMCPClient() *mcpclient.Manager {
	a.mcpClientOnce.Do(func() {
		if a.mcpClientStore == nil {
			a.mcpClientStore = store.NewMCPClientStore(a.dataDir)
			if a.credentialStore != nil {
				a.mcpClientStore.SetPasswordStore(a.credentialStore)
			}
		}
		a.mcpClient = mcpclient.NewManager(a.mcpClientStore)
	})
	return a.mcpClient
}

// StartMCPClient loads persisted external servers and connects the enabled
// ones. Called after stores are ready (alongside StartMCP).
func (a *App) StartMCPClient() {
	if !serverMCPClientProcessEnabled() {
		log.Writef("[serverpolicy] MCP client auto-connect skipped: mcpClientProcess is denied")
		return
	}
	if a.dataDir == "" {
		return
	}
	mgr := a.ensureMCPClient()
	// Connect in the background: Reload walks every enabled server with a 30s
	// budget, and one unreachable address must not delay startup (the web
	// gateway pays this cost on every cold worker start). The manager is
	// mutex-guarded, so the AI panel sees connections arrive progressively.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		mgr.Reload(ctx)
	}()
}

// reloadMCPClientsAfterSync re-lists the persisted servers into the UI and
// reconnects the live manager when a sync pull rewrote mcp_clients.json.
// The manager may legitimately be nil (user never opened the AI panel) —
// the next ensureMCPClient picks the new config up from disk.
func (a *App) reloadMCPClientsAfterSync() {
	a.emit("store:mcpClients:changed", nil)
	if !serverMCPClientProcessEnabled() {
		return
	}
	if a.mcpClient == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	go func() {
		defer cancel()
		a.mcpClient.Reload(ctx)
	}()
}

// ListMCPClients returns every persisted external server config.
func (a *App) ListMCPClients() ([]store.MCPClientConfig, error) {
	a.ensureMCPClient()
	return a.mcpClientStore.Load()
}

// SaveMCPClient upserts one external server by name, persists, and reloads
// live connections (a newly added/enabled server connects immediately; a
// disabled/edited one is dropped and re-dialed as needed).
func (a *App) SaveMCPClient(cfg store.MCPClientConfig) error {
	return a.saveMCPClient(cfg, "")
}

// UpdateMCPClient edits or renames an existing server in one store save.
func (a *App) UpdateMCPClient(originalName string, cfg store.MCPClientConfig) error {
	if strings.TrimSpace(originalName) == "" {
		return errors.New("original MCP client name is required")
	}
	return a.saveMCPClient(cfg, originalName)
}

func (a *App) saveMCPClient(cfg store.MCPClientConfig, originalName string) error {
	cfg.Name = strings.TrimSpace(cfg.Name)
	if err := cfg.Validate(); err != nil {
		return err
	}
	mgr := a.ensureMCPClient()
	all, err := a.mcpClientStore.Load()
	if err != nil {
		return err
	}
	replaced := false
	if originalName != "" {
		for _, c := range all {
			if c.Name == cfg.Name && c.Name != originalName {
				return errors.New("an MCP server with this name already exists")
			}
		}
	}
	for i := range all {
		if (originalName == "" && all[i].Name == cfg.Name) || all[i].Name == originalName {
			all[i] = cfg
			replaced = true
			break
		}
	}
	if !replaced {
		if originalName != "" {
			return errors.New("MCP server no longer exists")
		}
		all = append(all, cfg)
	}
	if err := a.mcpClientStore.Save(all); err != nil {
		return err
	}
	a.triggerAutoSync()
	if !serverMCPClientProcessEnabled() {
		// Config management stays allowed; only the process/dial side is
		// gated, so a saved stdio server must not start here.
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mgr.Reload(ctx)
	return nil
}

// RemoveMCPClient deletes a persisted server and closes its live connection.
func (a *App) RemoveMCPClient(name string) error {
	mgr := a.ensureMCPClient()
	all, err := a.mcpClientStore.Load()
	if err != nil {
		return err
	}
	kept := all[:0]
	for _, c := range all {
		if c.Name != name {
			kept = append(kept, c)
		}
	}
	if err := a.mcpClientStore.Save(kept); err != nil {
		return err
	}
	a.triggerAutoSync()
	if !serverMCPClientProcessEnabled() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mgr.Reload(ctx)
	return nil
}

// TestMCPClient dials a candidate config once, lists its tools, and closes —
// used by the settings "test" button without persisting first.
func (a *App) TestMCPClient(cfg store.MCPClientConfig) ([]mcpclient.DiscoveredTool, error) {
	if !serverMCPClientProcessEnabled() {
		return nil, fmt.Errorf("blocked by server policy: mcpClientProcess is disabled (set mcpClientProcess:true and iAcceptRisk:true)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return a.ensureMCPClient().TestConnection(ctx, cfg)
}

// ListMCPTools flattens healthy external servers' tools for the AI panel.
// Never errors out: a broken connection degrades to "no tools from it".
func (a *App) ListMCPTools() ([]mcpclient.DiscoveredTool, error) {
	if a.dataDir == "" {
		return []mcpclient.DiscoveredTool{}, nil
	}
	return a.ensureMCPClient().ListTools(), nil
}

// CallMCPTool invokes an external tool by its qualified name and returns text.
func (a *App) CallMCPTool(qualified string, args map[string]any) (string, error) {
	if !serverMCPClientProcessEnabled() {
		return "", fmt.Errorf("blocked by server policy: mcpClientProcess is disabled (set mcpClientProcess:true and iAcceptRisk:true)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return a.ensureMCPClient().CallTool(ctx, qualified, args)
}

// MCPClientStatuses reports per-server health for the settings UI.
func (a *App) MCPClientStatuses() []mcpclient.ConnStatus {
	if a.dataDir == "" {
		return nil
	}
	mgr := a.ensureMCPClient()
	configs, err := a.mcpClientStore.Load()
	if err != nil {
		log.Writef("mcpclient: statuses: %v", err)
		return nil
	}
	return mgr.Statuses(configs)
}

// --- AI event payload snapshots ---
//
// Wails v3 serializes event payloads asynchronously: emit() hands the
// payload to the runtime, which marshals it to JSON on a mailbox
// goroutine at an arbitrary later time (CustomEvent.ToJSON in the
// DispatchWailsEvent path). The SSE stream parsers keep accumulating
// into their block maps after emitting ai:block_start, so handing the
// live map to emit raced the serialization goroutine and crashed the
// whole app with "fatal error: concurrent map iteration and map write"
// while an AI session was streaming. Payload maps handed to emit must
// be snapshots (deep copies) that are never mutated afterwards.

// snapshotJSONMap returns a deep copy of a JSON-shaped map so it can be
// handed to emit while the producer keeps mutating the original.
func snapshotJSONMap(m map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = snapshotJSONValue(v)
	}
	return out
}

// snapshotJSONValue deep-copies JSON-shaped values (maps, slices) and
// passes JSON scalars through - they are immutable.
func snapshotJSONValue(v any) any {
	switch t := v.(type) {
	case map[string]interface{}:
		return snapshotJSONMap(t)
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, e := range t {
			out[i] = snapshotJSONValue(e)
		}
		return out
	default:
		return v
	}
}

// chatGPTAuthManager is desktop-only: ChatGPT subscription credentials belong
// to the local OS keychain and must never be exposed through the remote server.
func (a *App) chatGPTAuthManager() (*siwc.Manager, error) {
	if serverMode {
		return nil, errors.New("Sign in with ChatGPT is only available in the desktop app")
	}
	if a.chatGPTManager != nil {
		return a.chatGPTManager, nil
	}
	a.chatGPTOnce.Do(func() {
		if a.app == nil || a.app.Browser == nil {
			a.chatGPTManagerErr = errors.New("ChatGPT sign-in is unavailable before the desktop app starts")
			return
		}
		a.chatGPTManager = siwc.NewManager(sync.NewKeychain(), a.llmHTTPClient(), func(target string) error {
			return a.app.Browser.OpenURL(target)
		})
	})
	if a.chatGPTManagerErr != nil {
		return nil, a.chatGPTManagerErr
	}
	if a.chatGPTManager == nil {
		return nil, errors.New("ChatGPT sign-in is unavailable")
	}
	return a.chatGPTManager, nil
}

// GetChatGPTAccounts returns non-secret account summaries for Settings.
func (a *App) GetChatGPTAccounts() ([]siwc.AccountSummary, error) {
	manager, err := a.chatGPTAuthManager()
	if err != nil {
		return nil, err
	}
	return manager.Accounts()
}

// SignInWithChatGPT opens the system browser for the official local OAuth flow.
// Pass an existing account ID to reconnect that registration; leave it empty to
// add another ChatGPT account.
func (a *App) SignInWithChatGPT(existingAccountID string) (siwc.AccountSummary, error) {
	manager, err := a.chatGPTAuthManager()
	if err != nil {
		return siwc.AccountSummary{}, err
	}
	return manager.SignIn(a.ctx, existingAccountID)
}

// DisconnectChatGPTAccount revokes the refresh token and removes local secrets.
func (a *App) DisconnectChatGPTAccount(accountID string) error {
	manager, err := a.chatGPTAuthManager()
	if err != nil {
		return err
	}
	return manager.Disconnect(a.ctx, accountID)
}

// copilotAuthManager is desktop-only. Copilot credentials live in the OS
// keychain; uniTerm exposes only safe account metadata.
func (a *App) copilotAuthManager() (*copilot.Manager, error) {
	if serverMode {
		return nil, errors.New("GitHub Copilot sign-in is only available in the desktop app")
	}
	if !copilotPlatformSupported(runtime.GOOS) {
		return nil, errors.New("GitHub Copilot sign-in is supported on Windows, macOS, and Linux desktop apps only")
	}
	if a.copilotManager != nil {
		return a.copilotManager, nil
	}
	a.copilotOnce.Do(func() {
		if a.app == nil || a.app.Browser == nil {
			a.copilotManagerErr = errors.New("GitHub Copilot sign-in is unavailable before the desktop app starts")
			return
		}
		a.copilotManager = copilot.NewManager(sync.NewKeychain(), a.llmHTTPClient(), func(target string) error {
			return a.app.Browser.OpenURL(target)
		})
	})
	if a.copilotManagerErr != nil {
		return nil, a.copilotManagerErr
	}
	if a.copilotManager == nil {
		return nil, errors.New("GitHub Copilot sign-in is unavailable")
	}
	return a.copilotManager, nil
}

func copilotPlatformSupported(platform string) bool {
	switch platform {
	case "windows", "darwin", "linux":
		return true
	default:
		return false
	}
}

func copilotCallContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, timeout)
}

// GetCopilotAccounts returns GitHub account metadata without credential values.
func (a *App) GetCopilotAccounts() ([]copilot.AccountSummary, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return nil, err
	}
	ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
	defer cancel()
	return manager.Accounts(ctx)
}

// BeginCopilotSignIn opens GitHub's device authorization page and returns a
// short-lived one-time code for the UI to display.
func (a *App) BeginCopilotSignIn() (copilot.LoginChallenge, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return copilot.LoginChallenge{}, err
	}
	ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
	defer cancel()
	return manager.BeginSignIn(ctx)
}

// CompleteCopilotSignIn polls GitHub until the user authorizes the one-time
// device code, then stores the resulting credentials in the OS keychain.
func (a *App) CompleteCopilotSignIn(flowID string) ([]copilot.AccountSummary, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return nil, err
	}
	ctx, cancel := copilotCallContext(a.ctx, 15*time.Minute)
	defer cancel()
	return manager.CompleteSignIn(ctx, flowID)
}

// DisconnectCopilotAccount removes the selected account from the local
// keychain without returning or persisting token material.
func (a *App) DisconnectCopilotAccount(accountID string) error {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return err
	}
	ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
	defer cancel()
	return manager.DisconnectAccount(ctx, accountID)
}

// chatCompletionCopilot translates uniTerm's Anthropic-shaped model request to
// the Copilot gateway's OpenAI-compatible endpoint and returns an
// Anthropic-shaped response for the existing frontend/tool runner.
func (a *App) chatCompletionCopilot(accountID, model string, request map[string]interface{}, state *aiRequestState) (string, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return "", err
	}
	messages, ok := request["messages"].([]interface{})
	if !ok {
		return "", errors.New("invalid Copilot request: messages must be an array")
	}
	tools, _ := request["tools"].([]interface{})
	system, _ := request["system"].(string)
	client, err := a.llmInferenceClientFor(session.ProxyIDSystem)
	if err != nil {
		return "", err
	}
	// Authentication and model discovery are not inference attempts.
	authCtx, cancelAuth := context.WithTimeout(state.ctx, 30*time.Second)
	prepared, err := manager.PrepareCompletion(authCtx, accountID, model, system, messages, tools)
	cancelAuth()
	if err != nil {
		return "", err
	}
	return state.run(a, func() (string, error) {
		ctx, cancel := context.WithTimeout(state.ctx, state.timeout)
		defer cancel()
		response, err := prepared.Complete(ctx, func(text string) {
			state.emit(a, "ai:token", aiTokenEvent{Text: text, Index: 0})
		}, client, func(payload string) { state.observe("openai", payload) })
		if ctx.Err() == context.DeadlineExceeded {
			return "", aiTimeoutError{}
		}
		return response, err
	})
}

// summarizeCopilot reuses the conversation adapter without exposing tools to the
// summary turn, so compaction cannot execute a local tool.
func (a *App) summarizeCopilot(ctx context.Context, accountID, model string, request map[string]interface{}) (string, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return "", err
	}
	messages, ok := request["messages"].([]interface{})
	if !ok {
		return "", errors.New("invalid Copilot summary request: messages must be an array")
	}
	system, _ := request["system"].(string)
	client, err := a.llmInferenceClientFor(session.ProxyIDSystem)
	if err != nil {
		return "", err
	}
	response, err := manager.Complete(ctx, accountID, model, system, messages, nil, nil, client)
	if err != nil {
		return "", err
	}
	return copilot.ExtractTextResponse(response)
}

// ClassifyCommandRisk grades a shell command as "read" / "write" /
// "dangerous" for the AI-confirmation UIs. It is the frontend entry point to
// the single classifier in backend/ai/mcp/risk.go, which is also what the MCP
// exec gate uses — the built-in AI assistant and MCP agents therefore always
// see the same risk levels. Stateless and side-effect free.
func (a *App) ClassifyCommandRisk(command string) string {
	// RiskClass is an int type: a bare string() conversion would yield a
	// one-rune string, not the "read"/"write"/"dangerous" label. String()
	// routes through riskLabel for the stable frontend contract.
	return mcp.ClassifyCommand(command).String()
}

// One state per model request, never per agent turn or tool execution.
type aiRequestState struct {
	ctx            context.Context
	cancelRequest  context.CancelFunc
	requestID      string
	timeout        time.Duration
	maxRetries     int
	interval       time.Duration
	outputObserved bool // Monotonic, including output not rendered by this client.
}

type aiHTTPError struct {
	status int
	err    error
}

func (e *aiHTTPError) Error() string   { return e.err.Error() }
func (e *aiHTTPError) Unwrap() error   { return e.err }
func (e *aiHTTPError) HTTPStatus() int { return e.status }

type aiTimeoutError struct{}

func (aiTimeoutError) Error() string { return "AI_REQUEST_TIMEOUT" }
func (aiTimeoutError) Unwrap() error { return context.DeadlineExceeded }

func aiRetryInteger(body map[string]interface{}, key string, fallback, max int) int {
	value, ok := body[key].(float64)
	delete(body, key)
	if !ok || value < 0 || value > float64(max) || value != float64(int(value)) {
		return fallback
	}
	return int(value)
}

func (a *App) newAIRequest(body map[string]interface{}) (*aiRequestState, func(), error) {
	id, _ := body["client_request_id"].(string)
	delete(body, "client_request_id")
	state := &aiRequestState{
		requestID:  id,
		timeout:    aiRequestTimeout(body),
		maxRetries: aiRetryInteger(body, "retry_count", 2, 10),
		interval:   time.Duration(aiRetryInteger(body, "retry_interval_seconds", 2, 3600)) * time.Second,
	}
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	state.ctx = ctx
	state.cancelRequest = cancel
	if id != "" {
		if _, loaded := a.aiRequests.LoadOrStore(id, state); loaded {
			cancel()
			return nil, nil, fmt.Errorf("AI request ID is already active")
		}
	}
	// Keep the legacy cancellation API targeting the latest whole request,
	// including its retry wait, rather than only its latest HTTP attempt.
	a.chatCancel.Store(&cancel)
	return state, func() {
		cancel()
		a.chatCancel.CompareAndSwap(&cancel, nil)
		if id != "" {
			a.aiRequests.CompareAndDelete(id, state)
		}
	}, nil
}

// CancelAIRequest cancels only this request, including authentication and backoff.
func (a *App) CancelAIRequest(requestID string) {
	if state, ok := a.aiRequests.Load(requestID); ok {
		state.(*aiRequestState).cancelRequest()
	}
}

func (a *App) aiAttempt(timeout time.Duration, states []*aiRequestState) (*aiRequestState, context.Context, func()) {
	if len(states) > 0 {
		s := states[0]
		ctx, cancel := context.WithTimeout(s.ctx, s.timeout)
		return s, ctx, cancel
	}
	// Old internal callers/tests still get their original per-call timeout/cancel.
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	s := &aiRequestState{ctx: ctx}
	a.chatCancel.Store(&cancel)
	return s, ctx, func() {
		cancel()
		a.chatCancel.CompareAndSwap(&cancel, nil)
	}
}

func aiRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var status interface{ HTTPStatus() int }
	if errors.As(err, &status) {
		code := status.HTTPStatus()
		return code == 429 || code >= 500 && code < 600
	}
	var cert *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	if errors.As(err, &cert) || errors.As(err, &unknown) || errors.As(err, &invalid) || errors.As(err, &hostname) {
		return false
	}
	if errors.As(err, &record) {
		// A proxied connection that has gone stale can answer the TLS
		// handshake with a plaintext HTTP response ("server gave HTTP
		// response to HTTPS client"). Retry on a fresh connection instead
		// of leaving the chat stuck until the app is restarted.
		return strings.Contains(record.Msg, "server gave HTTP response to HTTPS client")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var network net.Error
	if errors.As(err, &network) && (network.Timeout() || network.Temporary()) {
		return true
	}
	for _, code := range []syscall.Errno{syscall.ECONNRESET, syscall.ECONNREFUSED, syscall.ECONNABORTED, syscall.EPIPE, syscall.ETIMEDOUT, syscall.ENETUNREACH, syscall.EHOSTUNREACH} {
		if errors.Is(err, code) {
			return true
		}
	}
	return false
}

func (s *aiRequestState) run(a *App, attempt func() (string, error)) (result string, finalErr error) {
	retriesExhausted := false
	defer func() {
		if finalErr != nil {
			a.emit("ai:request-error", map[string]interface{}{
				"requestId": s.requestID, "retriesExhausted": retriesExhausted,
				"outputObserved": s.outputObserved,
			})
		}
	}()
	for retry := 0; ; retry++ {
		if err := s.ctx.Err(); err != nil {
			return "", err
		}
		result, err := attempt()
		if canceled := s.ctx.Err(); canceled != nil {
			return "", canceled
		}
		if err == nil || s.outputObserved || retry >= s.maxRetries || !aiRetryable(err) {
			retriesExhausted = err != nil && !s.outputObserved && s.maxRetries > 0 && retry >= s.maxRetries && aiRetryable(err)
			return result, err
		}
		s.retryEvent(a, retry+1, s.interval.Seconds(), err)
		timer := time.NewTimer(s.interval)
		select {
		case <-s.ctx.Done():
			timer.Stop()
			return "", s.ctx.Err()
		case <-timer.C:
		}
		if err := s.ctx.Err(); err != nil {
			return "", err
		}
		s.retryEvent(a, retry+1, 0, nil)
	}
}

func (s *aiRequestState) retryEvent(a *App, number int, delay float64, lastErr error) {
	payload := map[string]interface{}{
		"requestId": s.requestID, "retryNumber": number,
		"maxRetries": s.maxRetries, "delaySeconds": delay,
	}
	// Surface the failure that triggered this retry so the UI can show it
	// above the retry status. Capped: raw network/SDK errors can be huge.
	if lastErr != nil {
		msg := lastErr.Error()
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		payload["error"] = msg
	}
	a.emit("ai:retry", payload)
}

func (s *aiRequestState) emit(a *App, name string, payload interface{}) {
	if s.requestID != "" {
		switch event := payload.(type) {
		case map[string]interface{}:
			event["requestId"] = s.requestID
		case aiTokenEvent:
			event.RequestID = s.requestID
			payload = event
		case aiThinkingEvent:
			event.RequestID = s.requestID
			payload = event
		case aiBlockStartEvent:
			event.RequestID = s.requestID
			payload = event
		case aiContentBlockStopEvent:
			event.RequestID = s.requestID
			payload = event
		case aiInputJsonDeltaEvent:
			event.RequestID = s.requestID
			payload = event
		case aiMessageStartEvent:
			event.RequestID = s.requestID
			payload = event
		case aiDoneEvent:
			event.RequestID = s.requestID
			payload = event
		}
	}
	a.emit(name, payload)
}

// Observe wire content before parsing/rendering drops unknown fields. Only known
// lifecycle/usage metadata is safe to replay; unknown content disables retries.
func (s *aiRequestState) observe(protocol, payload string, eventName ...string) {
	if s.outputObserved || payload == "[DONE]" {
		return
	}
	var event map[string]interface{}
	if json.Unmarshal([]byte(payload), &event) != nil || event == nil {
		s.outputObserved = true
		return
	}
	if protocol == "openai" {
		for key := range event {
			switch key {
			case "id", "object", "created", "model", "choices", "usage", "system_fingerprint", "service_tier", "error":
			default:
				s.outputObserved = true
			}
		}
		choices, _ := event["choices"].([]interface{})
		for _, value := range choices {
			choice, ok := value.(map[string]interface{})
			if !ok {
				s.outputObserved = true
				continue
			}
			for key := range choice {
				switch key {
				case "delta", "index", "finish_reason":
				case "logprobs":
					if choice[key] != nil {
						s.outputObserved = true
					}
				default:
					s.outputObserved = true
				}
			}
			delta, _ := choice["delta"].(map[string]interface{})
			for key, value := range delta {
				if key != "role" && value != nil && value != "" {
					s.outputObserved = true
				}
			}
		}
		return
	}
	kind, _ := event["type"].(string)
	if kind == "" && len(eventName) > 0 {
		kind = eventName[0]
	}
	if protocol == "anthropic" {
		switch kind {
		case "message_start":
			if message, ok := event["message"].(map[string]interface{}); ok {
				if content, ok := message["content"].([]interface{}); ok && len(content) > 0 {
					s.outputObserved = true
				}
			}
		case "ping", "message_delta", "message_stop", "error":
		default:
			s.outputObserved = true
		}
		return
	}
	switch kind {
	case "response.created", "response.in_progress", "response.queued", "response.completed", "response.failed", "response.incomplete", "response.cancelled", "error":
		if response, ok := event["response"].(map[string]interface{}); ok {
			if output, ok := response["output"].([]interface{}); ok && len(output) > 0 {
				s.outputObserved = true
			}
		}
	default:
		s.outputObserved = true
	}
}
