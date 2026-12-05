package siwc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type rejectingRoundTripper struct{}

func (rejectingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("unexpected default HTTP client")
}

func newModelCatalogServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer account-access" {
			t.Errorf("Authorization header = %q", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{
			map[string]string{"slug": "gpt-listed", "display_name": "GPT Listed", "visibility": "list"},
		}})
	}))
}

func TestListModelsUsesCallerHTTPClientForSelectedProxy(t *testing.T) {
	server := newModelCatalogServer(t)
	defer server.Close()
	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{
		ClientID: "client", Subject: "subject", AccessToken: "account-access",
		RefreshToken: "refresh", TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour),
		Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, &http.Client{Transport: rejectingRoundTripper{}}, nil, Endpoints{Models: server.URL + "/models"})

	models, err := manager.ListModelsWithClient(context.Background(), id, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "gpt-listed" {
		t.Fatalf("ListModelsWithClient() = %#v", models)
	}
}
