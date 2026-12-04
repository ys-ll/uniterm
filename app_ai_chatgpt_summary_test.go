package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/siwc"
)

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
