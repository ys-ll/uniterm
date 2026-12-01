package siwc

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"testing"
)

func TestAuthorizationURLIncludesOpenAIFieldsAndPKCE(t *testing.T) {
	const verifier = "test-verifier-with-enough-entropy"
	got, err := AuthorizationURL("https://auth.openai.com/api/accounts/authorize", AuthorizationRequest{
		ClientID:    DynamicClientID,
		AgentName:   "uniTerm",
		HostID:      "urn:uuid:host-1",
		RedirectURI: "http://127.0.0.1:54321/auth/callback",
		State:       "state-1",
		Nonce:       "nonce-1",
		Verifier:    verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	sum := sha256.Sum256([]byte(verifier))
	wantChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
	for key, want := range map[string]string{
		"client_id":             DynamicClientID,
		"agent_name_hint":       "uniTerm",
		"ext_agent_host_id":     "urn:uuid:host-1",
		"response_type":         "code",
		"redirect_uri":          "http://127.0.0.1:54321/auth/callback",
		"resource":              OpenAIResource,
		"state":                 "state-1",
		"nonce":                 "nonce-1",
		"code_challenge_method": "S256",
		"code_challenge":        wantChallenge,
	} {
		if got := q.Get(key); got != want {
			t.Errorf("query %q = %q, want %q", key, got, want)
		}
	}
	for _, scope := range RequiredScopes {
		if !containsWord(q.Get("scope"), scope) {
			t.Errorf("scope %q missing from %q", scope, q.Get("scope"))
		}
	}
}

func TestAuthorizationURLReauthorizationOmitsRegistrationOnlyFields(t *testing.T) {
	got, err := AuthorizationURL("https://auth.openai.com/api/accounts/authorize", AuthorizationRequest{
		ClientID: "issued-client", AgentName: "uniTerm", HostID: "urn:uuid:host",
		RedirectURI: "http://127.0.0.1:1234/auth/callback", State: "state", Nonce: "nonce",
		Verifier: "verifier", IDTokenHint: "signed-id-token", LoginHint: "user@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("agent_name_hint") != "" || query.Get("prompt") != "" {
		t.Fatalf("reauthorization includes registration-only hints: %v", query)
	}
	if query.Get("id_token_hint") != "signed-id-token" || query.Get("login_hint") != "user@example.com" {
		t.Fatalf("reauthorization omitted saved account hints: %v", query)
	}
	if !containsWord(query.Get("scope"), "chatgpt.tokens.use.direct") {
		t.Fatalf("reauthorization omitted plan-use scope: %q", query.Get("scope"))
	}
}

func TestAuthorizationURLCanRequestConsentForScopeRetry(t *testing.T) {
	got, err := AuthorizationURL("https://auth.openai.com/api/accounts/authorize", AuthorizationRequest{
		ClientID: "issued-client", HostID: "urn:uuid:host", RedirectURI: "http://127.0.0.1:1234/auth/callback",
		State: "state", Nonce: "nonce", Verifier: "verifier", PromptConsent: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Query().Get("prompt") != "consent" {
		t.Fatalf("prompt = %q, want consent", parsed.Query().Get("prompt"))
	}
}

func TestValidateCallbackRejectsStateMismatch(t *testing.T) {
	_, err := ValidateCallback(url.Values{"state": {"wrong"}, "code": {"code"}}, "expected", DynamicClientID, true)
	if err == nil {
		t.Fatal("ValidateCallback accepted a mismatched state")
	}
}

func TestValidateCallbackRequiresIssuedClientIDForRegistration(t *testing.T) {
	_, err := ValidateCallback(url.Values{"state": {"state"}, "code": {"code"}}, "state", DynamicClientID, true)
	if err == nil {
		t.Fatal("ValidateCallback accepted registration without issued client ID")
	}
}

func TestValidateCallbackRejectsChangedClientIDOnReauthorization(t *testing.T) {
	_, err := ValidateCallback(url.Values{"state": {"state"}, "code": {"code"}, "client_id": {"other-client"}}, "state", "saved-client", false)
	if err == nil {
		t.Fatal("ValidateCallback accepted a different client ID")
	}
}

func TestPlanUseScopeMustBeGranted(t *testing.T) {
	if HasPlanUseScope("openid profile email offline_access resource.invoke") {
		t.Fatal("identity scopes alone must not authorize plan-funded inference")
	}
	if !HasPlanUseScope("openid profile email offline_access resource.invoke chatgpt.tokens.use.direct") {
		t.Fatal("explicit ChatGPT plan-use grant was not recognized")
	}
}
