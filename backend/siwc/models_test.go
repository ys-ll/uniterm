package siwc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListModelsUsesSelectedAccountAndFiltersVisibility(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/models" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer account-access" {
			t.Errorf("Authorization header = %q", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{
			map[string]string{"slug": "hidden", "display_name": "Hidden", "visibility": "private"},
			map[string]string{"slug": "gpt-listed", "display_name": "GPT Listed", "visibility": "list"},
		}})
	}))
	defer server.Close()

	store := newMemorySecrets()
	accountID, err := SaveAccount(store, Account{
		ClientID: "client", Subject: "subject", AccessToken: "account-access",
		RefreshToken: "refresh", TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour),
		Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{Models: server.URL + "/models"})

	models, err := manager.ListModels(context.Background(), accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "gpt-listed" || models[0].DisplayName != "GPT Listed" {
		t.Fatalf("ListModels() = %#v", models)
	}
}
