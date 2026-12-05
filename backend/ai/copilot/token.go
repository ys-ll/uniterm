package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	tokenEndpoint  = "https://api.github.com/copilot_internal/v2/token"
	defaultAPIBase = "https://api.githubcopilot.com"

	// editorVersionHeader identifies the client to Copilot's gateway. GitHub's
	// gateway accepts requests carrying recognized editor client headers.
	editorVersion     = "vscode/1.96.0"
	editorPluginVer   = "copilot-chat/0.26.0"
	integrationID     = "vscode-chat"
	githubAPIVersion  = "2025-04-01"
	tokenExpiryMargin = 5 * time.Minute
)

// copilotToken is the short-lived bearer token for api.<plan>.githubcopilot.com.
type copilotToken struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
	API       string `json:"api"`
}

func (t *copilotToken) expired() bool {
	if t.ExpiresAt == 0 {
		return false
	}
	return time.Now().Add(tokenExpiryMargin).Unix() >= t.ExpiresAt
}

func (t *copilotToken) apiBase() string {
	if api := strings.TrimSpace(t.API); api != "" {
		return strings.TrimSuffix(api, "/")
	}
	return defaultAPIBase
}

// exchangeCopilotToken trades the long-lived GitHub OAuth token for a
// short-lived Copilot API token. A failure here also signals a missing or
// expired Copilot entitlement, so callers treat it as "re-login required".
func exchangeCopilotToken(ctx context.Context, client *http.Client, githubToken string) (*copilotToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build Copilot token request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+githubToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Editor-Version", editorVersion)
	req.Header.Set("Editor-Plugin-Version", editorPluginVer)
	req.Header.Set("User-Agent", "GitHubCopilotChat/"+strings.TrimPrefix(editorPluginVer, "copilot-chat/"))
	resp, err := doRequest(ctx, client, req, "Copilot token exchange")
	if err != nil {
		return nil, err
	}
	var payload copilotToken
	if err := json.Unmarshal(resp, &payload); err != nil {
		return nil, fmt.Errorf("decode Copilot token: %w", err)
	}
	if payload.Token == "" {
		return nil, errors.New("Copilot token exchange returned no token")
	}
	return &payload, nil
}

// tokenCache remembers per-account Copilot tokens until shortly before their
// documented expiry.
type tokenCache struct {
	mu     sync.Mutex
	tokens map[string]*copilotToken
}

func newTokenCache() *tokenCache {
	return &tokenCache{tokens: make(map[string]*copilotToken)}
}

func (c *tokenCache) get(accountID string) (*copilotToken, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	token, ok := c.tokens[accountID]
	if !ok || token.expired() {
		return nil, false
	}
	return token, true
}

func (c *tokenCache) put(accountID string, token *copilotToken) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[accountID] = token
}

func (c *tokenCache) drop(accountID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, accountID)
}

// copilotTokenFor returns a valid Copilot token for the stored account,
// exchanging (and caching) on demand. Callers receive a wrapped error when the
// account must sign in again.
func (m *Manager) copilotTokenFor(ctx context.Context, accountID string) (*copilotToken, error) {
	if cached, ok := m.tokens.get(accountID); ok {
		return cached, nil
	}
	account, err := loadAccount(m.store, accountID)
	if err != nil {
		return nil, err
	}
	token, err := exchangeCopilotToken(ctx, m.client, account.GitHubToken)
	if err != nil {
		return nil, fmt.Errorf("refresh Copilot access for %s: %w", account.Login, err)
	}
	m.tokens.put(accountID, token)
	return token, nil
}
