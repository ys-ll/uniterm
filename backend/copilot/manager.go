package copilot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	sdk "github.com/microsoft/copilot-sdk/go/v2"
	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

type pendingLogin struct {
	session *sdk.Session
	busy    bool
}

// Manager owns the Copilot SDK runtime. Runtime-owned credentials stay inside
// the user's Copilot profile; only account summaries and one-time codes cross
// the uniTerm binding boundary.
type Manager struct {
	openURL func(string) error

	startOnce sync.Once
	startErr  error
	client    *sdk.Client

	mu           sync.Mutex
	authSession  *sdk.Session
	pendingLogin map[string]*pendingLogin
}

func NewManager(openURL func(string) error) *Manager {
	return &Manager{openURL: openURL, pendingLogin: make(map[string]*pendingLogin)}
}

func copilotClientOptions(home string) *sdk.ClientOptions {
	return &sdk.ClientOptions{
		// ModeEmpty intentionally disables the runtime's OS keychain adapter.
		// Keep the keychain-capable mode and constrain each uniTerm session with
		// an explicit AvailableTools allowlist instead.
		Mode:       sdk.ModeCodingAgent,
		Runtime:    sdk.ForDefault(&sdk.OwnedRuntimeOptions{BaseDirectory: home}),
		ClientInfo: &sdk.ClientInfo{ApplicationName: "uniTerm"},
	}
}

func (m *Manager) start(ctx context.Context) error {
	m.startOnce.Do(func() {
		home, err := copilotHome()
		if err != nil {
			m.startErr = err
			return
		}
		client := sdk.NewClient(copilotClientOptions(home))
		if err := client.Start(ctx); err != nil {
			_ = client.Stop()
			m.startErr = fmt.Errorf("start Copilot runtime: %w", err)
			return
		}
		m.client = client
	})
	return m.startErr
}

func copilotHome() (string, error) {
	if configured := os.Getenv("COPILOT_HOME"); configured != "" {
		return filepath.Abs(configured)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve Copilot profile directory: %w", err)
	}
	return filepath.Join(home, ".copilot"), nil
}

func (m *Manager) session(ctx context.Context) (*sdk.Session, error) {
	if err := m.start(ctx); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.authSession != nil {
		return m.authSession, nil
	}
	session, err := m.client.CreateSession(ctx, &sdk.CreateSessionOptions{
		ClientName: "uniTerm",
		Tools: sdk.SessionToolOptions{
			// Keep this auth session limited to account RPCs; no model or host
			// tool execution surface is available in this session.
			AvailableTools: []string{},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create Copilot account session: %w", err)
	}
	m.authSession = session
	return session, nil
}

// Accounts returns credential-free GitHub account summaries from the runtime.
func (m *Manager) Accounts(ctx context.Context) ([]AccountSummary, error) {
	session, err := m.session(ctx)
	if err != nil {
		return nil, err
	}
	refresh := true
	accounts, err := session.RPC.Accounts.List(ctx, &rpc.AccountsListRequest{Refresh: &refresh})
	if err != nil {
		return nil, fmt.Errorf("list Copilot accounts: %w", err)
	}
	return SummarizeAccounts(*accounts), nil
}

// BeginSignIn starts GitHub's device authorization flow and opens the
// verification page in the system browser when a browser opener is available.
func (m *Manager) BeginSignIn(ctx context.Context) (LoginChallenge, error) {
	session, err := m.session(ctx)
	if err != nil {
		return LoginChallenge{}, err
	}
	method := rpc.AuthLoginMethodDeviceCode
	begun, err := session.RPC.Accounts.Login().Begin(ctx, &rpc.AuthLoginBeginRequest{
		Kind:   rpc.LoginProviderKindGitHub,
		Method: &method,
	})
	if err != nil {
		return LoginChallenge{}, fmt.Errorf("begin GitHub Copilot sign-in: %w", err)
	}
	challenge, err := ChallengeFromStep(begun.Step)
	if err != nil {
		_, _ = session.RPC.Accounts.Login().Cancel(ctx, &rpc.AuthLoginCancelRequest{FlowID: begun.FlowID})
		return LoginChallenge{}, err
	}
	challenge.FlowID = begun.FlowID
	m.mu.Lock()
	m.pendingLogin[begun.FlowID] = &pendingLogin{session: session}
	m.mu.Unlock()
	if m.openURL != nil {
		if err := m.openURL(challenge.VerificationURI); err != nil {
			m.mu.Lock()
			delete(m.pendingLogin, begun.FlowID)
			m.mu.Unlock()
			_, _ = session.RPC.Accounts.Login().Cancel(ctx, &rpc.AuthLoginCancelRequest{FlowID: begun.FlowID})
			return LoginChallenge{}, fmt.Errorf("open GitHub device authorization page: %w", err)
		}
	}
	return challenge, nil
}

// CompleteSignIn advances the runtime's device-code polling flow after the user
// confirms authorization. The SDK performs the polling and retains credentials.
func (m *Manager) CompleteSignIn(ctx context.Context, flowID string) ([]AccountSummary, error) {
	m.mu.Lock()
	pending := m.pendingLogin[flowID]
	if pending == nil {
		m.mu.Unlock()
		return nil, errors.New("Copilot sign-in flow was not found or has expired")
	}
	if pending.busy {
		m.mu.Unlock()
		return nil, errors.New("Copilot sign-in is already being completed")
	}
	pending.busy = true
	m.mu.Unlock()

	step, err := pending.session.RPC.Accounts.Login().Advance(ctx, &rpc.AuthLoginAdvanceRequest{FlowID: flowID})
	m.mu.Lock()
	delete(m.pendingLogin, flowID)
	m.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("complete GitHub Copilot sign-in: %w", err)
	}
	result, err := CompletedResultFromStep(step)
	if err != nil {
		return nil, err
	}
	if result.Status != rpc.AuthLoginResultStatusCompleted {
		return nil, fmt.Errorf("GitHub Copilot sign-in needs unsupported confirmation %q", result.Status)
	}
	return m.Accounts(ctx)
}

// DisconnectAccount asks the Copilot runtime to remove its credentials for the
// selected account; uniTerm never reads, persists, or returns token material.
func (m *Manager) DisconnectAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return errors.New("Copilot account ID is required")
	}
	session, err := m.session(ctx)
	if err != nil {
		return err
	}
	_, err = session.RPC.Accounts.Logout(ctx, &rpc.AccountsLogoutRequest{AccountID: &accountID})
	if err != nil {
		return fmt.Errorf("disconnect Copilot account: %w", err)
	}
	return nil
}

// Close stops the runtime and closes its sessions. The SDK retains its own
// profile credentials; this method does not erase the user's Copilot data.
func (m *Manager) Close() error {
	if m.client == nil {
		return nil
	}
	return m.client.Stop()
}
