package siwc

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	DynamicClientID = "dynamic_agent_client"
	OpenAIResource  = "https://api.openai.com/v1"
)

var RequiredScopes = []string{
	"openid",
	"profile",
	"email",
	"offline_access",
	"resource.invoke",
	"chatgpt.tokens.use.direct",
}

var ErrAuthorizationDenied = errors.New("ChatGPT authorization was denied")
var ErrAccountReconnectRequired = errors.New("ChatGPT account must be reconnected")
var ErrAuthorizationCodeInvalid = errors.New("ChatGPT authorization code expired or was already used")

// AuthorizationRequest holds the per-attempt values that must be bound to the
// browser redirect and token exchange. Verifier is never sent to the browser.
type AuthorizationRequest struct {
	ClientID      string
	AgentName     string
	HostID        string
	RedirectURI   string
	State         string
	Nonce         string
	Verifier      string
	IDTokenHint   string
	LoginHint     string
	PromptConsent bool
}

// Callback contains only validated values from the loopback redirect.
type Callback struct {
	Code     string
	ClientID string
	Scope    string
}

// AuthorizationURL builds the documented public-client authorization URL.
func AuthorizationURL(endpoint string, request AuthorizationRequest) (string, error) {
	if request.ClientID == "" || request.HostID == "" || request.RedirectURI == "" || request.State == "" || request.Nonce == "" || request.Verifier == "" {
		return "", errors.New("incomplete ChatGPT authorization request")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "", errors.New("invalid ChatGPT authorization endpoint")
	}
	challengeDigest := sha256.Sum256([]byte(request.Verifier))
	query := parsed.Query()
	query.Set("client_id", request.ClientID)
	query.Set("response_type", "code")
	query.Set("redirect_uri", request.RedirectURI)
	query.Set("scope", strings.Join(RequiredScopes, " "))
	query.Set("resource", OpenAIResource)
	query.Set("ext_agent_host_id", request.HostID)
	query.Set("state", request.State)
	query.Set("nonce", request.Nonce)
	query.Set("code_challenge_method", "S256")
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challengeDigest[:]))
	if request.PromptConsent {
		query.Set("prompt", "consent")
	}
	if request.ClientID == DynamicClientID {
		if strings.TrimSpace(request.AgentName) == "" {
			return "", errors.New("agent name is required for first-time registration")
		}
		query.Set("agent_name_hint", request.AgentName)
	} else {
		query.Del("agent_name_hint")
		if request.IDTokenHint != "" {
			query.Set("id_token_hint", request.IDTokenHint)
		}
		if request.LoginHint != "" {
			query.Set("login_hint", request.LoginHint)
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// ValidateCallback verifies the OAuth state and binds the issued client ID to
// the registration or previously selected account. Error descriptions from the
// provider are deliberately not returned because they may contain sensitive
// data; callers can display a generic message.
func ValidateCallback(query url.Values, expectedState, requestedClientID string, registration bool) (Callback, error) {
	if expectedState == "" || query.Get("state") != expectedState {
		return Callback{}, errors.New("ChatGPT authorization state mismatch")
	}
	if providerError := query.Get("error"); providerError != "" {
		if providerError == "access_denied" {
			return Callback{}, ErrAuthorizationDenied
		}
		return Callback{}, errors.New("ChatGPT authorization failed")
	}
	code := query.Get("code")
	if code == "" {
		return Callback{}, errors.New("ChatGPT authorization response has no code")
	}
	clientID := query.Get("client_id")
	if registration {
		if clientID == "" || clientID == DynamicClientID {
			return Callback{}, errors.New("ChatGPT registration did not return an issued client ID")
		}
	} else {
		if requestedClientID == "" {
			return Callback{}, errors.New("ChatGPT account registration is missing")
		}
		if clientID != "" && clientID != requestedClientID {
			return Callback{}, errors.New("ChatGPT authorization returned a different client ID")
		}
		clientID = requestedClientID
	}
	return Callback{Code: code, ClientID: clientID, Scope: query.Get("scope")}, nil
}

// HasPlanUseScope is fail-closed: identity scopes alone never authorize a
// subscription-backed inference request.
func HasPlanUseScope(granted string) bool {
	return containsWord(granted, "chatgpt.tokens.use.direct")
}

func containsWord(value, word string) bool {
	for _, candidate := range strings.Fields(value) {
		if candidate == word {
			return true
		}
	}
	return false
}

// ValidateCallbackForAccount checks the callback against a previously
// registered account and reports a generic mismatch on any inconsistent ID.
func ValidateCallbackForAccount(query url.Values, state, accountClientID string) (Callback, error) {
	callback, err := ValidateCallback(query, state, accountClientID, false)
	if err != nil {
		return Callback{}, fmt.Errorf("validate ChatGPT callback: %w", err)
	}
	return callback, nil
}
