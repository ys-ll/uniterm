package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/siwc"
)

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
