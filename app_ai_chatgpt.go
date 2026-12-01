package main

import (
	"errors"

	"github.com/ys-ll/uniterm/backend/siwc"
	"github.com/ys-ll/uniterm/backend/sync"
)

// chatGPTAuthManager is desktop-only: ChatGPT subscription credentials belong
// to the local OS keychain and must never be exposed through the remote server.
func (a *App) chatGPTAuthManager() (*siwc.Manager, error) {
	if serverMode {
		return nil, errors.New("Sign in with ChatGPT is only available in the desktop app")
	}
	if a.chatGPTManager != nil {
		return a.chatGPTManager, nil
	}
	a.chatGPTOnce.Do(func() {
		if a.app == nil || a.app.Browser == nil {
			a.chatGPTManagerErr = errors.New("ChatGPT sign-in is unavailable before the desktop app starts")
			return
		}
		a.chatGPTManager = siwc.NewManager(sync.NewKeychain(), a.llmHTTPClient(), func(target string) error {
			return a.app.Browser.OpenURL(target)
		})
	})
	if a.chatGPTManagerErr != nil {
		return nil, a.chatGPTManagerErr
	}
	if a.chatGPTManager == nil {
		return nil, errors.New("ChatGPT sign-in is unavailable")
	}
	return a.chatGPTManager, nil
}

// GetChatGPTAccounts returns non-secret account summaries for Settings.
func (a *App) GetChatGPTAccounts() ([]siwc.AccountSummary, error) {
	manager, err := a.chatGPTAuthManager()
	if err != nil {
		return nil, err
	}
	return manager.Accounts()
}

// SignInWithChatGPT opens the system browser for the official local OAuth flow.
// Pass an existing account ID to reconnect that registration; leave it empty to
// add another ChatGPT account.
func (a *App) SignInWithChatGPT(existingAccountID string) (siwc.AccountSummary, error) {
	manager, err := a.chatGPTAuthManager()
	if err != nil {
		return siwc.AccountSummary{}, err
	}
	return manager.SignIn(a.ctx, existingAccountID)
}

// DisconnectChatGPTAccount revokes the refresh token and removes local secrets.
func (a *App) DisconnectChatGPTAccount(accountID string) error {
	manager, err := a.chatGPTAuthManager()
	if err != nil {
		return err
	}
	return manager.Disconnect(a.ctx, accountID)
}
