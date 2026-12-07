package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/ai/copilot"
)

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
