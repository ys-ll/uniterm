package copilot

import (
	"context"
	"errors"
	"fmt"
	"sync"

	sdk "github.com/microsoft/copilot-sdk/go/v2"
	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

func (m *Manager) inferenceSession(ctx context.Context, accountID, modelID, system string, definitions []any, onCall func(ToolCall)) (*sdk.Session, error) {
	if accountID == "" {
		return nil, errors.New("Copilot account ID is required")
	}
	if err := m.start(ctx); err != nil {
		return nil, err
	}
	tools := BuildTerminalTools(definitions, onCall)
	available := make([]string, 0, len(tools))
	for _, tool := range tools {
		available = append(available, tool.Name)
	}
	options := &sdk.CreateSessionOptions{
		ClientName: "uniTerm",
		Model:      "auto",
		Tools: sdk.SessionToolOptions{
			AvailableTools: available,
			Definitions:    tools,
		},
	}
	if system != "" {
		options.SystemMessage = &sdk.SystemMessageConfig{Mode: "replace", Content: system}
	}
	session, err := m.client.CreateSession(ctx, options)
	if err != nil {
		return nil, fmt.Errorf("create Copilot inference session: %w", err)
	}
	failed := true
	defer func() {
		if failed {
			_ = m.client.DeleteSession(context.Background(), session.SessionID)
		}
	}()
	if _, err := session.RPC.Accounts.SwitchActive(ctx, &rpc.AccountsSwitchActiveRequest{AccountID: accountID}); err != nil {
		return nil, fmt.Errorf("select Copilot account: %w", err)
	}
	refresh := true
	accounts, err := session.RPC.Accounts.List(ctx, &rpc.AccountsListRequest{Refresh: &refresh})
	if err != nil {
		return nil, fmt.Errorf("verify selected Copilot account: %w", err)
	}
	usable := false
	for _, account := range SummarizeAccounts(*accounts) {
		if account.ID == accountID && account.UsableForInference {
			usable = true
			break
		}
	}
	if !usable {
		return nil, errors.New("selected GitHub account is not available for Copilot inference")
	}
	if modelID != "" && modelID != "auto" {
		modelList, err := session.RPC.Model.List(ctx, &rpc.SessionModelListRequest{})
		if err != nil {
			return nil, fmt.Errorf("list Copilot models: %w", err)
		}
		found := false
		for _, model := range SummarizeModels(modelList.List) {
			if model.ID == modelID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("model %q is not available to the selected GitHub account", modelID)
		}
		if err := session.SetModel(ctx, modelID, nil); err != nil {
			return nil, fmt.Errorf("select Copilot model %q: %w", modelID, err)
		}
	}
	failed = false
	return session, nil
}

// ListModels returns models entitled to a specific authenticated GitHub
// account. Each temporary SDK session is deleted after the query.
func (m *Manager) ListModels(ctx context.Context, accountID string) ([]ModelSummary, error) {
	session, err := m.inferenceSession(ctx, accountID, "auto", "", nil, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = m.client.DeleteSession(context.Background(), session.SessionID) }()
	models, err := session.RPC.Model.List(ctx, &rpc.SessionModelListRequest{SkipCache: sdk.Bool(true)})
	if err != nil {
		return nil, fmt.Errorf("list account Copilot models: %w", err)
	}
	return SummarizeModels(models.List), nil
}

// Complete adapts an Anthropic-style request to a single Copilot SDK turn.
// Custom tools are inert terminal tools: their calls are captured and returned
// for uniTerm's existing tool runner, which retains execution and permission
// control. No Copilot built-in tools are enabled.
func (m *Manager) Complete(ctx context.Context, accountID, modelID, system string, messages, definitions []any, onToken func(string)) (string, error) {
	prompt, err := BuildPrompt(messages)
	if err != nil {
		return "", err
	}
	if prompt == "" {
		return "", errors.New("Copilot request has no conversation messages")
	}
	var calls []ToolCall
	var callsMu sync.Mutex
	session, err := m.inferenceSession(ctx, accountID, modelID, system, definitions, func(call ToolCall) {
		callsMu.Lock()
		calls = append(calls, call)
		callsMu.Unlock()
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = m.client.DeleteSession(context.Background(), session.SessionID) }()
	unsubscribe := session.On(func(event sdk.SessionEvent) {
		if delta, ok := event.Data.(*sdk.AssistantMessageDeltaData); ok && delta.DeltaContent != "" && onToken != nil {
			onToken(delta.DeltaContent)
		}
	})
	defer unsubscribe()
	final, err := session.SendAndWait(ctx, sdk.MessageOptions{Prompt: prompt})
	if err != nil {
		return "", fmt.Errorf("Copilot completion failed: %w", err)
	}
	if final == nil {
		return "", errors.New("Copilot returned no assistant message")
	}
	assistant, ok := final.Data.(*sdk.AssistantMessageData)
	if !ok {
		return "", fmt.Errorf("Copilot returned unexpected final event %T", final.Data)
	}
	callsMu.Lock()
	captured := append([]ToolCall(nil), calls...)
	callsMu.Unlock()
	return BuildAnthropicResponse(assistant.MessageID, assistant.Content, captured)
}
