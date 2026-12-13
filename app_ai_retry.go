package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"time"
)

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
