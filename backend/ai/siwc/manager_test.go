package siwc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSignInRegistersClientExchangesCodeAndStoresValidatedAccount(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	nonceCh := make(chan string, 1)
	var exchanged url.Values
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			exchanged = r.Form
			nonce := <-nonceCh
			idToken := signTestIDToken(t, privateKey, map[string]any{
				"iss": openAIIssuer, "sub": "subject-1", "aud": "issued-client",
				"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
				"nonce": nonce, "email": "user@example.com", "name": "Test User",
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-secret", "refresh_token": "refresh-secret",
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
	browser := func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		q := parsed.Query()
		nonceCh <- q.Get("nonce")
		callback, err := url.Parse(q.Get("redirect_uri"))
		if err != nil {
			return err
		}
		cbQuery := url.Values{
			"code": {"auth-code"}, "state": {q.Get("state")},
			"client_id": {"issued-client"},
		}
		callback.RawQuery = cbQuery.Encode()
		response, err := http.Get(callback.String())
		if err != nil {
			return err
		}
		response.Body.Close()
		return nil
	}
	manager := NewManagerWithEndpoints(store, server.Client(), browser, Endpoints{
		Authorization: server.URL + "/authorize",
		Token:         server.URL + "/token",
		JWKS:          server.URL + "/jwks",
	})

	account, err := manager.SignIn(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if account.Email != "user@example.com" || account.Name != "Test User" || !account.CanUsePlan || !account.HasCredentials {
		t.Fatalf("account summary = %#v", account)
	}
	if exchanged.Get("client_id") != "issued-client" || exchanged.Get("code") != "auth-code" || exchanged.Get("grant_type") != "authorization_code" {
		t.Fatalf("token exchange form = %#v", exchanged)
	}
	if exchanged.Get("code_verifier") == "" || exchanged.Get("redirect_uri") == "" || exchanged.Get("resource") != OpenAIResource {
		t.Fatalf("token exchange omitted PKCE or resource fields: %#v", exchanged)
	}
	stored, err := LoadAccount(store, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.AccessToken != "access-secret" || stored.RefreshToken != "refresh-secret" || stored.IDToken == "" {
		t.Fatal("OAuth credentials were not retained in the backend store")
	}
}

func TestSignInRetriesInvalidGrantWithIssuedClientID(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var currentNonce string
	var tokenCalls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			tokenCalls++
			if r.Form.Get("code") == "first-code" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
			if r.Form.Get("code") != "retry-code" || r.Form.Get("client_id") != "issued-client" {
				t.Errorf("retry token form = %v", r.Form)
			}
			idToken := signTestIDToken(t, privateKey, map[string]any{
				"iss": openAIIssuer, "sub": "new-account-subject", "aud": "issued-client",
				"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": currentNonce,
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-secret", "refresh_token": "refresh-secret",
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
	var authRequests []url.Values
	browser := func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		query := parsed.Query()
		authRequests = append(authRequests, query)
		currentNonce = query.Get("nonce")
		callback, err := url.Parse(query.Get("redirect_uri"))
		if err != nil {
			return err
		}
		code := "first-code"
		clientID := "issued-client"
		if len(authRequests) == 2 {
			code = "retry-code"
			clientID = query.Get("client_id")
		}
		callback.RawQuery = url.Values{
			"code": {code}, "state": {query.Get("state")}, "client_id": {clientID},
		}.Encode()
		response, err := http.Get(callback.String())
		if err != nil {
			return err
		}
		response.Body.Close()
		return nil
	}
	manager := NewManagerWithEndpoints(store, server.Client(), browser, Endpoints{
		Authorization: server.URL + "/authorize", Token: server.URL + "/token", JWKS: server.URL + "/jwks",
	})

	account, err := manager.SignIn(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(authRequests) != 2 || tokenCalls != 2 {
		t.Fatalf("authorization requests/token exchanges = %d/%d, want 2/2", len(authRequests), tokenCalls)
	}
	if authRequests[0].Get("client_id") != DynamicClientID || authRequests[0].Get("agent_name_hint") == "" {
		t.Fatalf("first authorization was not dynamic registration: %v", authRequests[0])
	}
	if authRequests[1].Get("client_id") != "issued-client" || authRequests[1].Get("agent_name_hint") != "" {
		t.Fatalf("retry did not reuse the issued client ID: %v", authRequests[1])
	}
	if account.ID == "" || !account.CanUsePlan || !account.HasCredentials {
		t.Fatalf("retried sign-in summary = %#v", account)
	}
}

func TestSignInStoresIdentityWhenPlanUseScopeMissing(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	nonceCh := make(chan string, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			nonce := <-nonceCh
			idToken := signTestIDToken(t, privateKey, map[string]any{
				"iss": openAIIssuer, "sub": "identity-only-subject", "aud": "issued-client",
				"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": nonce,
				"email": "user@example.com", "name": "Identity Only",
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id_token": idToken, "scope": "openid profile email",
			})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{rsaJWK(privateKey, "test-key")}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := newMemorySecrets()
	browser := func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		q := parsed.Query()
		nonceCh <- q.Get("nonce")
		callback, err := url.Parse(q.Get("redirect_uri"))
		if err != nil {
			return err
		}
		callback.RawQuery = url.Values{
			"code": {"auth-code"}, "state": {q.Get("state")}, "client_id": {"issued-client"},
		}.Encode()
		response, err := http.Get(callback.String())
		if err != nil {
			return err
		}
		response.Body.Close()
		return nil
	}
	manager := NewManagerWithEndpoints(store, server.Client(), browser, Endpoints{
		Authorization: server.URL + "/authorize", Token: server.URL + "/token", JWKS: server.URL + "/jwks",
	})

	account, err := manager.SignIn(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if account.CanUsePlan || account.Email != "user@example.com" {
		t.Fatalf("identity-only account summary = %#v", account)
	}
	stored, err := LoadAccount(store, account.ID)
	if err != nil || stored.Subject != "identity-only-subject" || stored.AccessToken != "" {
		t.Fatalf("stored identity = %#v, err=%v", stored, err)
	}
}

func TestDisconnectRetainsRegistrationAndClearsOAuthCredentials(t *testing.T) {
	var revokedToken string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer": openAIIssuer, "revocation_endpoint": "https://" + r.Host + "/revoke",
			})
		case "/revoke":
			if r.Method != http.MethodPost {
				t.Errorf("revocation method = %s", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			revokedToken = r.Form.Get("token")
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := newMemorySecrets()
	accountID, err := SaveAccount(store, Account{
		ClientID: "issued-client", Subject: "subject-1", Email: "user@example.com",
		ExtAgentHostID: "urn:uuid:stable-host", IDToken: "id-token-secret",
		AccessToken: "access-token-secret", RefreshToken: "refresh-token-secret",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour), Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{OpenIDConfiguration: server.URL + "/.well-known/openid-configuration"})
	if err := manager.Disconnect(context.Background(), accountID); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if revokedToken != "refresh-token-secret" {
		t.Fatalf("revoked token = %q, want saved refresh token", revokedToken)
	}
	stored, err := LoadAccount(store, accountID)
	if err != nil {
		t.Fatalf("account registration was removed: %v", err)
	}
	if stored.ClientID != "issued-client" || stored.Subject != "subject-1" || stored.ExtAgentHostID != "urn:uuid:stable-host" {
		t.Fatalf("registration metadata changed: %#v", stored)
	}
	if stored.IDToken != "" || stored.AccessToken != "" || stored.RefreshToken != "" || stored.TokenType != "" || !stored.ExpiresAt.IsZero() {
		t.Fatalf("OAuth credentials remain after sign-out: %#v", stored)
	}
	if !HasPlanUseScope(strings.Join(stored.Scopes, " ")) {
		t.Fatal("sign-out discarded granted-scope metadata needed for a consent-free return")
	}
	summaries, err := manager.Accounts()
	if err != nil || len(summaries) != 1 || summaries[0].ID != accountID || summaries[0].HasCredentials || summaries[0].CanUsePlan {
		t.Fatalf("signed-out account summary = %#v, err=%v", summaries, err)
	}
}

func TestSignInAfterDisconnectDoesNotForceConsent(t *testing.T) {
	store := newMemorySecrets()
	hostID, err := GetOrCreateHostID(store)
	if err != nil {
		t.Fatal(err)
	}
	accountID, err := SaveAccount(store, Account{
		ClientID: "issued-client", Subject: "subject", Email: "user@example.com",
		ExtAgentHostID: hostID, Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	var target string
	browser := func(authURL string) error {
		target = authURL
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		query := parsed.Query()
		callback, err := url.Parse(query.Get("redirect_uri"))
		if err != nil {
			return err
		}
		callback.RawQuery = url.Values{"error": {"access_denied"}, "state": {query.Get("state")}}.Encode()
		response, err := http.Get(callback.String())
		if err != nil {
			return err
		}
		response.Body.Close()
		return nil
	}
	manager := NewManagerWithEndpoints(store, nil, browser, DefaultEndpoints())
	if _, err := manager.SignIn(context.Background(), accountID); err == nil || !strings.Contains(err.Error(), "authorization was denied") {
		t.Fatalf("SignIn() error = %v, want simulated access denial", err)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("client_id") != "issued-client" || query.Get("id_token_hint") != "" || query.Get("prompt") != "" || query.Get("agent_name_hint") != "" {
		t.Fatalf("returning sign-in parameters = %v", query)
	}
	if query.Get("ext_agent_host_id") != hostID || !HasPlanUseScope(query.Get("scope")) {
		t.Fatalf("returning sign-in lost host/scope metadata: %v", query)
	}
}

func TestDisconnectClearsLocalCredentialsWhenRevocationFails(t *testing.T) {
	var revokeCalls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		revokeCalls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	store := newMemorySecrets()
	accountID, err := SaveAccount(store, Account{
		ClientID: "issued-client", Subject: "subject-2", ExtAgentHostID: "urn:uuid:stable-host",
		IDToken: "id-token-secret", AccessToken: "access-token-secret", RefreshToken: "refresh-token-secret",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour), Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{Revocation: server.URL + "/revoke"})
	if err := manager.Disconnect(context.Background(), accountID); err == nil || !strings.Contains(err.Error(), "signed out locally") {
		t.Fatalf("Disconnect() error = %v, want local sign-out warning", err)
	}
	if revokeCalls != 3 {
		t.Fatalf("revocation attempts = %d, want 3 bounded attempts", revokeCalls)
	}
	stored, err := LoadAccount(store, accountID)
	if err != nil || stored.AccessToken != "" || stored.RefreshToken != "" || stored.IDToken != "" {
		t.Fatalf("local OAuth credentials remain after failed revocation: %#v, err=%v", stored, err)
	}
}

func TestDisconnectRejectsCrossOriginRevocationEndpoint(t *testing.T) {
	var revokeCalls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer": openAIIssuer, "revocation_endpoint": "https://attacker.example/revoke",
			})
			return
		}
		revokeCalls++
	}))
	defer server.Close()

	store := newMemorySecrets()
	accountID, err := SaveAccount(store, Account{
		ClientID: "issued-client", Subject: "subject-3", ExtAgentHostID: "urn:uuid:stable-host",
		RefreshToken: "refresh-token-secret", Scopes: RequiredScopes,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithEndpoints(store, server.Client(), nil, Endpoints{
		OpenIDConfiguration: server.URL + "/.well-known/openid-configuration",
	})
	if err := manager.Disconnect(context.Background(), accountID); err == nil {
		t.Fatal("Disconnect() accepted a cross-origin revocation endpoint")
	}
	if revokeCalls != 0 {
		t.Fatalf("revocation endpoint calls = %d, want 0", revokeCalls)
	}
	stored, err := LoadAccount(store, accountID)
	if err != nil || stored.RefreshToken != "" {
		t.Fatalf("local refresh token was not cleared: %#v, err=%v", stored, err)
	}
}
