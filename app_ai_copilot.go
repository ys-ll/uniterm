package main

import (
	"context"
	"errors"
	"runtime"
	"time"

	backendCopilot "github.com/ys-ll/uniterm/backend/copilot"
)

// copilotAuthManager is desktop-only. The Copilot runtime owns its credentials
// in the user's Copilot profile; uniTerm exposes only safe account metadata.
func (a *App) copilotAuthManager() (*backendCopilot.Manager, error) {
	if serverMode {
		return nil, errors.New("GitHub Copilot sign-in is only available in the desktop app")
	}
	if !copilotPlatformSupported(runtime.GOOS) {
		return nil, errors.New("GitHub Copilot sign-in is supported on Windows, macOS, and Linux desktop apps only")
	}
	if a.copilotManager != nil {
		return a.copilotManager, nil
	}
	a.copilotOnce.Do(func() {
		if a.app == nil || a.app.Browser == nil {
			a.copilotManagerErr = errors.New("GitHub Copilot sign-in is unavailable before the desktop app starts")
			return
		}
		a.copilotManager = backendCopilot.NewManager(func(target string) error {
			return a.app.Browser.OpenURL(target)
		})
	})
	if a.copilotManagerErr != nil {
		return nil, a.copilotManagerErr
	}
	if a.copilotManager == nil {
		return nil, errors.New("GitHub Copilot sign-in is unavailable")
	}
	return a.copilotManager, nil
}

func copilotPlatformSupported(platform string) bool {
	switch platform {
	case "windows", "darwin", "linux":
		return true
	default:
		return false
	}
}

func copilotCallContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, timeout)
}

// GetCopilotAccounts returns GitHub account metadata without credential values.
func (a *App) GetCopilotAccounts() ([]backendCopilot.AccountSummary, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return nil, err
	}
	ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
	defer cancel()
	return manager.Accounts(ctx)
}

// BeginCopilotSignIn opens GitHub's device authorization page and returns a
// short-lived one-time code for the UI to display.
func (a *App) BeginCopilotSignIn() (backendCopilot.LoginChallenge, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return backendCopilot.LoginChallenge{}, err
	}
	ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
	defer cancel()
	return manager.BeginSignIn(ctx)
}

// CompleteCopilotSignIn lets the runtime poll GitHub after the user authorizes
// the one-time device code. The SDK retains the resulting credentials.
func (a *App) CompleteCopilotSignIn(flowID string) ([]backendCopilot.AccountSummary, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return nil, err
	}
	ctx, cancel := copilotCallContext(a.ctx, 15*time.Minute)
	defer cancel()
	return manager.CompleteSignIn(ctx, flowID)
}

// DisconnectCopilotAccount removes the selected account from the Copilot
// runtime's credential store without returning or persisting token material.
func (a *App) DisconnectCopilotAccount(accountID string) error {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return err
	}
	ctx, cancel := copilotCallContext(a.ctx, 30*time.Second)
	defer cancel()
	return manager.DisconnectAccount(ctx, accountID)
}

// chatCompletionCopilot translates uniTerm's Anthropic-shaped model request to
// a Copilot SDK session and returns an Anthropic-shaped response for the
// existing frontend/tool runner.
func (a *App) chatCompletionCopilot(accountID, model string, request map[string]interface{}, timeout time.Duration) (string, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return "", err
	}
	messages, ok := request["messages"].([]interface{})
	if !ok {
		return "", errors.New("invalid Copilot request: messages must be an array")
	}
	tools, _ := request["tools"].([]interface{})
	system, _ := request["system"].(string)
	ctx, cancel := copilotCallContext(a.ctx, timeout)
	defer cancel()
	myCancel := cancel
	a.chatCancel.Store(&myCancel)
	defer func() { a.chatCancel.CompareAndSwap(&myCancel, nil) }()
	response, err := manager.Complete(ctx, accountID, model, system, messages, tools, func(text string) {
		a.emit("ai:token", map[string]interface{}{"text": text, "index": 0})
	})
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("AI_REQUEST_TIMEOUT")
	}
	return response, err
}

// summarizeCopilot reuses the conversation adapter without exposing tools to the
// summary turn, so compaction cannot execute a local tool.
func (a *App) summarizeCopilot(ctx context.Context, accountID, model string, request map[string]interface{}) (string, error) {
	manager, err := a.copilotAuthManager()
	if err != nil {
		return "", err
	}
	messages, ok := request["messages"].([]interface{})
	if !ok {
		return "", errors.New("invalid Copilot summary request: messages must be an array")
	}
	system, _ := request["system"].(string)
	response, err := manager.Complete(ctx, accountID, model, system, messages, nil, nil)
	if err != nil {
		return "", err
	}
	return backendCopilot.ExtractTextResponse(response)
}
