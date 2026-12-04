package siwc

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultAuthorizationEndpoint       = "https://auth.openai.com/api/accounts/authorize"
	DefaultTokenEndpoint               = "https://auth.openai.com/api/accounts/oauth/token"
	DefaultJWKSURI                     = "https://auth.openai.com/.well-known/jwks.json"
	DefaultOpenIDConfigurationEndpoint = "https://auth.openai.com/.well-known/openid-configuration"
	DefaultModelsEndpoint              = "https://api.openai.com/v1/models"
	DefaultResponsesEndpoint           = "https://api.openai.com/v1/responses"
)

var ErrPlanUseScopeMissing = errors.New("ChatGPT plan usage permission was not granted")

// Endpoints contains the documented OpenAI endpoints. It is injectable so the
// complete OAuth flow can be tested against an isolated local TLS server.
type Endpoints struct {
	Authorization       string
	Token               string
	JWKS                string
	OpenIDConfiguration string
	Revocation          string // explicit override for tests
	Models              string
	Responses           string
}

func DefaultEndpoints() Endpoints {
	return Endpoints{
		Authorization:       DefaultAuthorizationEndpoint,
		Token:               DefaultTokenEndpoint,
		JWKS:                DefaultJWKSURI,
		OpenIDConfiguration: DefaultOpenIDConfigurationEndpoint,
		Models:              DefaultModelsEndpoint,
		Responses:           DefaultResponsesEndpoint,
	}
}

// Manager implements the local Sign in with ChatGPT public-client flow.
type Manager struct {
	store       SecretStore
	client      *http.Client
	openBrowser func(string) error
	endpoints   Endpoints
	hostMu      sync.Mutex
	refreshMu   sync.Map // account ID -> *sync.Mutex
}

func NewManager(store SecretStore, client *http.Client, openBrowser func(string) error) *Manager {
	return NewManagerWithEndpoints(store, client, openBrowser, DefaultEndpoints())
}

func NewManagerWithEndpoints(store SecretStore, client *http.Client, openBrowser func(string) error, endpoints Endpoints) *Manager {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &Manager{store: store, client: client, openBrowser: openBrowser, endpoints: endpoints}
}

// SignIn starts a new registration when existingAccountID is empty. For an
// existing account it reuses that account's issued client ID and identity hint.
func (m *Manager) SignIn(ctx context.Context, existingAccountID string) (AccountSummary, error) {
	return m.signIn(ctx, existingAccountID, "", true)
}

func (m *Manager) signIn(ctx context.Context, existingAccountID, retryClientID string, retryInvalidGrant bool) (AccountSummary, error) {
	if m.store == nil || m.openBrowser == nil {
		return AccountSummary{}, errors.New("ChatGPT sign-in is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	var existing Account
	registration := existingAccountID == "" && retryClientID == ""
	requestedClientID := retryClientID
	if registration {
		requestedClientID = DynamicClientID
	} else if existingAccountID != "" {
		var err error
		existing, err = LoadAccount(m.store, existingAccountID)
		if err != nil {
			return AccountSummary{}, errors.New("selected ChatGPT account is unavailable")
		}
		requestedClientID = existing.ClientID
	}

	m.hostMu.Lock()
	hostID, err := GetOrCreateHostID(m.store)
	m.hostMu.Unlock()
	if err != nil {
		return AccountSummary{}, err
	}
	state, err := randomURLToken(32)
	if err != nil {
		return AccountSummary{}, errors.New("could not prepare ChatGPT authorization")
	}
	nonce, err := randomURLToken(32)
	if err != nil {
		return AccountSummary{}, errors.New("could not prepare ChatGPT authorization")
	}
	verifier, err := randomURLToken(32)
	if err != nil {
		return AccountSummary{}, errors.New("could not prepare ChatGPT authorization")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return AccountSummary{}, errors.New("could not start the local ChatGPT sign-in callback")
	}
	redirectURI := "http://" + listener.Addr().String() + "/auth/callback"
	callbackCh := make(chan url.Values, 1)
	var callbackOnce sync.Once
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/auth/callback" || r.Method != http.MethodGet {
				http.NotFound(w, r)
				return
			}
			callbackOnce.Do(func() { callbackCh <- r.URL.Query() })
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "ChatGPT sign-in finished. You may return to uniTerm.")
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second)
		defer shutdownCancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	authRequest := AuthorizationRequest{
		ClientID: requestedClientID, HostID: hostID,
		RedirectURI: redirectURI, State: state, Nonce: nonce, Verifier: verifier,
		PromptConsent: !registration && retryClientID == "" && !HasPlanUseScope(strings.Join(existing.Scopes, " ")),
	}
	if registration {
		authRequest.AgentName = "uniTerm"
	} else {
		authRequest.IDTokenHint = existing.IDToken
		authRequest.LoginHint = existing.Email
	}
	authURL, err := AuthorizationURL(m.endpoints.Authorization, authRequest)
	if err != nil {
		return AccountSummary{}, err
	}
	if err := m.openBrowser(authURL); err != nil {
		return AccountSummary{}, errors.New("could not open the system browser for ChatGPT sign-in")
	}

	var callbackQuery url.Values
	select {
	case callbackQuery = <-callbackCh:
	case <-ctx.Done():
		return AccountSummary{}, errors.New("ChatGPT sign-in timed out or was cancelled")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return AccountSummary{}, errors.New("local ChatGPT sign-in callback failed")
		}
		return AccountSummary{}, errors.New("local ChatGPT sign-in callback closed unexpectedly")
	}
	callback, err := ValidateCallback(callbackQuery, state, requestedClientID, registration)
	if err != nil {
		return AccountSummary{}, err
	}

	tokens, err := m.exchangeCode(ctx, callback.Code, callback.ClientID, verifier, redirectURI)
	if err != nil {
		if errors.Is(err, ErrAuthorizationCodeInvalid) && retryInvalidGrant {
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second)
			_ = server.Shutdown(shutdownCtx)
			shutdownCancel()
			nextClientID := ""
			if registration {
				nextClientID = callback.ClientID
			}
			return m.signIn(ctx, existingAccountID, nextClientID, false)
		}
		return AccountSummary{}, err
	}
	identity, err := VerifyIDToken(ctx, m.endpoints.JWKS, m.client, tokens.IDToken, callback.ClientID, nonce, time.Now())
	if err != nil {
		return AccountSummary{}, err
	}
	if existingAccountID != "" && identity.Subject != existing.Subject {
		return AccountSummary{}, errors.New("ChatGPT sign-in returned a different account")
	}

	account := Account{
		ClientID: callback.ClientID, Subject: identity.Subject, Email: identity.Email,
		Name: identity.Name, ExtAgentHostID: hostID, IDToken: tokens.IDToken,
		AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken,
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second),
		Scopes: strings.Fields(tokens.Scope),
	}
	accountID, err := SaveAccount(m.store, account)
	if err != nil {
		return AccountSummary{}, err
	}
	return summarizeAccount(accountID, account), nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (m *Manager) exchangeCode(ctx context.Context, code, clientID, verifier, redirectURI string) (tokenResponse, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"code_verifier": {verifier}, "redirect_uri": {redirectURI}, "resource": {OpenAIResource},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, errors.New("could not prepare ChatGPT token exchange")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return tokenResponse{}, errors.New("ChatGPT token exchange failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		var oauthError struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &oauthError) == nil && oauthError.Error == "invalid_grant" {
			return tokenResponse{}, ErrAuthorizationCodeInvalid
		}
		return tokenResponse{}, fmt.Errorf("ChatGPT token exchange failed (HTTP %d)", resp.StatusCode)
	}
	var tokens tokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&tokens); err != nil {
		return tokenResponse{}, errors.New("ChatGPT token response was invalid")
	}
	if tokens.IDToken == "" {
		return tokenResponse{}, errors.New("ChatGPT token response was incomplete")
	}
	if HasPlanUseScope(tokens.Scope) {
		if tokens.AccessToken == "" || tokens.ExpiresIn <= 0 || !strings.EqualFold(tokens.TokenType, "Bearer") {
			return tokenResponse{}, errors.New("ChatGPT token response was incomplete")
		}
	} else if tokens.AccessToken != "" && !strings.EqualFold(tokens.TokenType, "Bearer") {
		return tokenResponse{}, errors.New("ChatGPT token response was invalid")
	}
	return tokens, nil
}

func randomURLToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

// ResponsesEndpoint returns the public Responses endpoint used by plan inference.
func (m *Manager) ResponsesEndpoint() string { return m.endpoints.Responses }

// Accounts lists renderer-safe account summaries.
func (m *Manager) Accounts() ([]AccountSummary, error) { return ListAccounts(m.store) }

// ListModels fetches the selected account's current account-specific catalog and
// returns only entries OpenAI marks as visible in a model picker.
func (m *Manager) ListModels(ctx context.Context, accountID string) ([]Model, error) {
	return m.ListModelsWithClient(ctx, accountID, m.client)
}

// ListModelsWithClient uses the caller's selected outbound proxy for both
// token refresh and the account-specific model catalog request.
func (m *Manager) ListModelsWithClient(ctx context.Context, accountID string, client *http.Client) ([]Model, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = m.client
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	token, err := m.AccountTokenWithClient(ctx, accountID, client)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.endpoints.Models, nil)
	if err != nil {
		return nil, errors.New("could not prepare ChatGPT model request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("ChatGPT model list request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ChatGPT model list request failed (HTTP %d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
	if err != nil || len(body) > 2*1024*1024 {
		return nil, errors.New("ChatGPT model list response was invalid")
	}
	var result struct {
		Models []CatalogModel `json:"models"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, errors.New("ChatGPT model list response was invalid")
	}
	return VisibleModels(result.Models), nil
}

// AccountToken returns a short-lived token only to backend callers. It refreshes
// expired credentials and persists any rotated refresh token before returning.
func (m *Manager) AccountToken(ctx context.Context, accountID string) (string, error) {
	return m.AccountTokenWithClient(ctx, accountID, m.client)
}

// AccountTokenWithClient refreshes through the caller's selected proxy.
func (m *Manager) AccountTokenWithClient(ctx context.Context, accountID string, client *http.Client) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = m.client
	}
	lockValue, _ := m.refreshMu.LoadOrStore(accountID, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	account, err := LoadAccount(m.store, accountID)
	if err != nil {
		return "", errors.New("selected ChatGPT account is unavailable")
	}
	if !HasPlanUseScope(strings.Join(account.Scopes, " ")) {
		return "", ErrPlanUseScopeMissing
	}
	if account.AccessToken != "" && time.Until(account.ExpiresAt) > 30*time.Second {
		return account.AccessToken, nil
	}
	if account.RefreshToken == "" {
		return "", errors.New("ChatGPT account must be reconnected")
	}
	updated, err := m.refreshToken(ctx, account, client)
	if err != nil {
		if errors.Is(err, ErrAccountReconnectRequired) {
			account.IDToken = ""
			account.AccessToken = ""
			account.RefreshToken = ""
			account.TokenType = ""
			account.ExpiresAt = time.Time{}
			if _, saveErr := SaveAccount(m.store, account); saveErr != nil {
				return "", errors.New("could not securely clear unusable ChatGPT credentials")
			}
			return "", ErrAccountReconnectRequired
		}
		return "", err
	}
	if _, err := SaveAccount(m.store, updated); err != nil {
		return "", errors.New("could not securely update ChatGPT credentials")
	}
	if !HasPlanUseScope(strings.Join(updated.Scopes, " ")) {
		return "", ErrPlanUseScopeMissing
	}
	if updated.AccessToken == "" {
		return "", errors.New("ChatGPT account must be reconnected")
	}
	return updated.AccessToken, nil
}

func (m *Manager) refreshToken(ctx context.Context, account Account, client *http.Client) (Account, error) {
	form := url.Values{
		"grant_type": {"refresh_token"}, "client_id": {account.ClientID},
		"refresh_token": {account.RefreshToken}, "resource": {OpenAIResource},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return Account{}, errors.New("could not prepare ChatGPT token refresh")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Account{}, errors.New("ChatGPT token refresh failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		var oauthError struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &oauthError) == nil && isUnusableRefreshTokenError(oauthError.Error) {
			return Account{}, ErrAccountReconnectRequired
		}
		return Account{}, fmt.Errorf("ChatGPT token refresh failed (HTTP %d)", resp.StatusCode)
	}
	var tokens tokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&tokens); err != nil {
		return Account{}, errors.New("ChatGPT token response was invalid")
	}
	if tokens.AccessToken == "" || tokens.ExpiresIn <= 0 || !strings.EqualFold(tokens.TokenType, "Bearer") {
		return Account{}, errors.New("ChatGPT token response was incomplete")
	}
	if tokens.RefreshToken != "" {
		account.RefreshToken = tokens.RefreshToken
	}
	if tokens.IDToken != "" {
		identity, err := VerifyIDToken(ctx, m.endpoints.JWKS, client, tokens.IDToken, account.ClientID, "", time.Now())
		if err != nil || identity.Subject != account.Subject {
			return Account{}, errors.New("ChatGPT token refresh identity validation failed")
		}
		account.IDToken = tokens.IDToken
		if identity.Email != "" {
			account.Email = identity.Email
		}
		if identity.Name != "" {
			account.Name = identity.Name
		}
	}
	if tokens.Scope != "" {
		account.Scopes = strings.Fields(tokens.Scope)
	}
	account.AccessToken = tokens.AccessToken
	account.TokenType = "Bearer"
	account.ExpiresAt = time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second)
	return account, nil
}

func isUnusableRefreshTokenError(code string) bool {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
		return true
	default:
		return false
	}
}

// Disconnect revokes tokens and clears local OAuth credentials while retaining
// the client registration and account identity for a future sign-in.
func (m *Manager) Disconnect(ctx context.Context, accountID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	account, err := LoadAccount(m.store, accountID)
	if err != nil {
		return errors.New("selected ChatGPT account is unavailable")
	}
	var revokeErr error
	if account.RefreshToken != "" {
		revokeErr = m.revokeRefreshToken(ctx, account)
	}
	account.IDToken = ""
	account.AccessToken = ""
	account.RefreshToken = ""
	account.TokenType = ""
	account.ExpiresAt = time.Time{}
	if _, err := SaveAccount(m.store, account); err != nil {
		return err
	}
	if revokeErr != nil {
		return errors.New("signed out locally; remote token revocation could not be confirmed")
	}
	return nil
}

func (m *Manager) revokeRefreshToken(ctx context.Context, account Account) error {
	for attempt := 0; attempt < 3; attempt++ {
		endpoint, retryable, err := m.revocationEndpoint(ctx)
		if err == nil {
			err, retryable = m.revokeRefreshTokenOnce(ctx, endpoint, account)
		}
		if err == nil {
			return nil
		}
		if !retryable || attempt == 2 {
			return err
		}
		timer := time.NewTimer(200 * time.Millisecond * time.Duration(1<<attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.New("ChatGPT token revocation retry was cancelled")
		case <-timer.C:
		}
	}
	return errors.New("ChatGPT token revocation failed")
}

func (m *Manager) revokeRefreshTokenOnce(ctx context.Context, endpoint string, account Account) (error, bool) {
	form := url.Values{
		"client_id": {account.ClientID}, "token": {account.RefreshToken},
		"token_type_hint": {"refresh_token"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return errors.New("could not prepare ChatGPT sign-out"), false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := m.client.Do(req)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return errors.New("remote token revocation request failed"), true
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("remote token revocation failed"), resp.StatusCode >= 500 && resp.StatusCode < 600
	}
	return nil, false
}

func (m *Manager) revocationEndpoint(ctx context.Context) (string, bool, error) {
	if m.endpoints.Revocation != "" {
		return m.endpoints.Revocation, false, nil
	}
	metadataURL, err := url.Parse(m.endpoints.OpenIDConfiguration)
	if err != nil || metadataURL.Scheme != "https" || metadataURL.Host == "" || metadataURL.User != nil {
		return "", false, errors.New("ChatGPT revocation metadata URL is invalid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metadataURL.String(), nil)
	if err != nil {
		return "", false, errors.New("could not prepare ChatGPT revocation metadata request")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return "", true, errors.New("ChatGPT revocation metadata request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode >= 500 && resp.StatusCode < 600, errors.New("ChatGPT revocation metadata request failed")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1*1024*1024+1))
	if err != nil || len(body) > 1*1024*1024 {
		return "", false, errors.New("ChatGPT revocation metadata response was invalid")
	}
	var metadata struct {
		Issuer             string `json:"issuer"`
		RevocationEndpoint string `json:"revocation_endpoint"`
	}
	if err := json.Unmarshal(body, &metadata); err != nil || metadata.Issuer != openAIIssuer {
		return "", false, errors.New("ChatGPT revocation metadata response was invalid")
	}
	revocationURL, err := url.Parse(metadata.RevocationEndpoint)
	if err != nil || revocationURL.Scheme != "https" || !strings.EqualFold(revocationURL.Host, metadataURL.Host) || revocationURL.User != nil || revocationURL.Fragment != "" {
		return "", false, errors.New("ChatGPT revocation endpoint was invalid")
	}
	return revocationURL.String(), false, nil
}
