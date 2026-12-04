package siwc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRefreshRejectsIDTokenForAnotherSubject(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			idToken := signTestIDToken(t, privateKey, map[string]any{
				"iss": openAIIssuer, "sub": "different-subject", "aud": "client",
				"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "new-access", "refresh_token": "new-refresh",
				"id_token": idToken, "token_type": "Bearer", "expires_in": 3600,
				"scope": strings.Join(RequiredScopes, " "),
			})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{rsaJWK(privateKey, "test-key")}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{
		ClientID: "client", Subject: "expected-subject", Email: "user@example.com",
		AccessToken: "old-access", RefreshToken: "old-refresh", IDToken: "old-id-token",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(-time.Minute), Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{
		Token: server.URL + "/token", JWKS: server.URL + "/jwks",
	})

	if _, err := manager.AccountToken(context.Background(), id); err == nil {
		t.Fatal("AccountToken accepted a refresh ID token for a different subject")
	}
	stored, err := LoadAccount(store, id)
	if err != nil {
		t.Fatal(err)
	}
	if stored.AccessToken != "old-access" || stored.RefreshToken != "old-refresh" {
		t.Fatal("credentials changed despite refresh identity mismatch")
	}
}

func TestAccountTokenClearsCredentialsForUnusableRefreshToken(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse refresh form: %v", err)
		}
		if r.Form.Get("client_id") != "client" || r.Form.Get("refresh_token") != "old-refresh" || r.Form.Get("resource") != OpenAIResource {
			t.Errorf("refresh form = %v", r.Form)
		}
		if r.Form.Get("scope") != "" {
			t.Errorf("refresh request must omit scope, got %q", r.Form.Get("scope"))
		}
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
	}))
	defer server.Close()

	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{
		ClientID: "client", Subject: "subject", IDToken: "old-id",
		AccessToken: "old-access", RefreshToken: "old-refresh", TokenType: "Bearer",
		ExpiresAt: time.Now().Add(-time.Minute), Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{Token: server.URL + "/token"})
	if _, err := manager.AccountToken(context.Background(), id); err == nil || !strings.Contains(err.Error(), "must be reconnected") {
		t.Fatalf("AccountToken() error = %v, want a reconnect-required error", err)
	}
	stored, err := LoadAccount(store, id)
	if err != nil {
		t.Fatal(err)
	}
	if stored.IDToken != "" || stored.AccessToken != "" || stored.RefreshToken != "" || stored.TokenType != "" || !stored.ExpiresAt.IsZero() {
		t.Fatalf("unusable refresh credentials were retained: %#v", stored)
	}
	if !HasPlanUseScope(strings.Join(stored.Scopes, " ")) {
		t.Fatal("clearing unusable credentials discarded granted-scope metadata")
	}
}

func TestAccountTokenPreservesCredentialsForTransientRefreshFailure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "temporarily_unavailable"})
	}))
	defer server.Close()

	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{
		ClientID: "client", Subject: "subject", IDToken: "old-id",
		AccessToken: "old-access", RefreshToken: "old-refresh", TokenType: "Bearer",
		ExpiresAt: time.Now().Add(-time.Minute), Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{Token: server.URL + "/token"})
	if _, err := manager.AccountToken(context.Background(), id); err == nil {
		t.Fatal("AccountToken() succeeded despite a transient refresh failure")
	}
	stored, err := LoadAccount(store, id)
	if err != nil {
		t.Fatal(err)
	}
	if stored.IDToken != "old-id" || stored.AccessToken != "old-access" || stored.RefreshToken != "old-refresh" {
		t.Fatalf("transient failure destroyed recoverable credentials: %#v", stored)
	}
}
