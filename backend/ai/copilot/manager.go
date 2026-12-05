package copilot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/ys-ll/uniterm/backend/log"
)

const (
	// githubUserEndpoint returns the authenticated GitHub identity.
	githubUserEndpoint = "https://api.github.com/user"
)

// pendingFlow holds the in-memory state of a running device sign-in. The
// device code is a short-lived secret and is never persisted.
type pendingFlow struct {
	deviceCode string
	interval   int64
	busy       bool
}

// Manager owns Copilot account credentials and the Copilot API access flow.
// GitHub OAuth tokens stay inside the OS keychain; only account summaries and
// one-time device codes cross the uniTerm binding boundary.
type Manager struct {
	store   SecretStore
	client  *http.Client
	openURL func(string) error

	mu           sync.Mutex
	pendingLogin map[string]*pendingFlow
	tokens       *tokenCache
}

// NewManager creates a Copilot manager. A nil client uses the default HTTP
// transport; a nil openURL skips opening the verification page automatically.
func NewManager(store SecretStore, client *http.Client, openURL func(string) error) *Manager {
	if client == nil {
		client = http.DefaultClient
	}
	return &Manager{
		store:        store,
		client:       client,
		openURL:      openURL,
		pendingLogin: make(map[string]*pendingFlow),
		tokens:       newTokenCache(),
	}
}

// Accounts returns credential-free GitHub account summaries from the store.
func (m *Manager) Accounts(ctx context.Context) ([]AccountSummary, error) {
	accounts, err := loadAccounts(m.store)
	if err != nil {
		return nil, fmt.Errorf("list Copilot accounts: %w", err)
	}
	summaries := make([]AccountSummary, 0, len(accounts))
	for _, account := range accounts {
		summaries = append(summaries, SummarizeAccount(account))
	}
	return summaries, nil
}

// BeginSignIn starts GitHub's device authorization flow and opens the
// verification page in the system browser when a browser opener is available.
func (m *Manager) BeginSignIn(ctx context.Context) (LoginChallenge, error) {
	flow, err := beginDeviceFlow(ctx, m.client)
	if err != nil {
		return LoginChallenge{}, err
	}
	flowID, err := randomFlowID()
	if err != nil {
		return LoginChallenge{}, err
	}
	m.mu.Lock()
	m.pendingLogin[flowID] = &pendingFlow{deviceCode: flow.DeviceCode, interval: flow.Interval}
	m.mu.Unlock()
	if m.openURL != nil {
		if err := m.openURL(flow.VerificationURI); err != nil {
			m.mu.Lock()
			delete(m.pendingLogin, flowID)
			m.mu.Unlock()
			return LoginChallenge{}, fmt.Errorf("open GitHub device authorization page: %w", err)
		}
	}
	return LoginChallenge{
		FlowID:          flowID,
		UserCode:        flow.UserCode,
		VerificationURI: flow.VerificationURI,
		ExpiresIn:       flow.ExpiresIn,
		Interval:        flow.Interval,
	}, nil
}

// CompleteSignIn polls GitHub's device flow until the user authorizes the
// one-time code, then validates the Copilot entitlement by exchanging the
// resulting token once. The GitHub token is stored in the OS keychain only.
func (m *Manager) CompleteSignIn(ctx context.Context, flowID string) ([]AccountSummary, error) {
	m.mu.Lock()
	flow := m.pendingLogin[flowID]
	if flow == nil {
		m.mu.Unlock()
		return nil, errors.New("Copilot sign-in flow was not found or has expired")
	}
	if flow.busy {
		m.mu.Unlock()
		return nil, errors.New("Copilot sign-in is already being completed")
	}
	flow.busy = true
	m.mu.Unlock()

	deleteFlow := func() {
		m.mu.Lock()
		delete(m.pendingLogin, flowID)
		m.mu.Unlock()
	}

	githubToken, err := pollDeviceFlow(ctx, m.client, flow.deviceCode, flow.interval)
	if err != nil {
		deleteFlow()
		return nil, err
	}
	// The exchange doubles as the entitlement check: accounts without a
	// usable Copilot subscription are rejected before anything is stored.
	token, err := exchangeCopilotToken(ctx, m.client, githubToken)
	if err != nil {
		deleteFlow()
		return nil, fmt.Errorf("validate Copilot access: %w", err)
	}
	user, err := fetchGitHubUser(ctx, m.client, githubToken)
	if err != nil {
		deleteFlow()
		return nil, err
	}
	account := Account{
		ID:          fmt.Sprintf("%d", user.ID),
		Login:       user.Login,
		Host:        "github.com",
		GitHubToken: githubToken,
	}
	if err := saveAccount(m.store, account); err != nil {
		deleteFlow()
		return nil, err
	}
	m.tokens.put(account.ID, token)
	deleteFlow()
	return m.Accounts(ctx)
}

// DisconnectAccount removes the selected account from the local OS keychain
// without returning or persisting token material. The GitHub OAuth grant is
// not revoked remotely (GitHub's revocation endpoint requires the OAuth app
// secret); users can revoke uniTerm's grant from their GitHub settings page.
func (m *Manager) DisconnectAccount(ctx context.Context, accountID string) error {
	if strings.TrimSpace(accountID) == "" {
		return errors.New("Copilot account ID is required")
	}
	m.tokens.drop(accountID)
	if err := deleteAccount(m.store, accountID); err != nil {
		return fmt.Errorf("disconnect Copilot account: %w", err)
	}
	return nil
}

// Close releases in-memory sign-in state and cached tokens. Stored
// credentials are intentionally kept: they belong to the user's keychain.
func (m *Manager) Close() error {
	m.mu.Lock()
	m.pendingLogin = make(map[string]*pendingFlow)
	m.mu.Unlock()
	m.tokens = newTokenCache()
	return nil
}

func randomFlowID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate Copilot sign-in flow ID: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// fetchGitHubUser resolves the authenticated GitHub identity for account
// records. Only the stable numeric ID and login are retained.
func fetchGitHubUser(ctx context.Context, client *http.Client, githubToken string) (*githubUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubUserEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build GitHub user request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+githubToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := doRequest(ctx, client, req, "GitHub user lookup")
	if err != nil {
		return nil, err
	}
	var user githubUser
	if err := json.Unmarshal(resp, &user); err != nil {
		return nil, fmt.Errorf("decode GitHub user: %w", err)
	}
	if user.ID == 0 || user.Login == "" {
		return nil, errors.New("GitHub user lookup returned an incomplete identity")
	}
	return &user, nil
}

type githubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

// doRequest executes an HTTP request and returns the response body, mapping
// non-2xx responses (including Copilot's JSON error envelopes) to errors.
func doRequest(ctx context.Context, client *http.Client, req *http.Request, what string) ([]byte, error) {
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s request failed: %w", what, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("%s response read failed: %w", what, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("%s failed with status %d", what, resp.StatusCode)
		var envelope struct {
			Message string `json:"message"`
			Error   *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &envelope) == nil {
			switch {
			case envelope.Error != nil && envelope.Error.Message != "":
				err = fmt.Errorf("%s failed with status %d: %s", what, resp.StatusCode, envelope.Error.Message)
			case envelope.Message != "":
				err = fmt.Errorf("%s failed with status %d: %s", what, resp.StatusCode, envelope.Message)
			}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			log.Writef("Copilot %s rejected with status %d", what, resp.StatusCode)
		}
		return nil, err
	}
	return body, nil
}
