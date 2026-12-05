package copilot

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ys-ll/uniterm/backend/credentials"
)

// SecretStore is implemented by the desktop OS keychain. Values handled by
// implementations must never be logged or forwarded to the frontend.
type SecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// accountManifestKey tracks which Copilot accounts exist in the store.
const accountManifestKey = "copilot/accounts"

// accountKeyPrefix namespaces per-account credential records.
const accountKeyPrefix = "copilot/account/"

// Account holds private GitHub OAuth credentials for Copilot inference.
// Keep this type in the Go backend; frontend methods must return
// AccountSummary instead.
type Account struct {
	ID          string `json:"id"` // stable GitHub user ID
	Login       string `json:"login"`
	Host        string `json:"host"` // always github.com for cloud accounts
	GitHubToken string `json:"githubToken"`
}

// AccountSummary is the non-secret account projection exposed to uniTerm's UI.
type AccountSummary struct {
	ID                 string `json:"id"`
	Kind               string `json:"kind"`
	Host               string `json:"host"`
	Login              string `json:"login"`
	Label              string `json:"label,omitempty"`
	Active             bool   `json:"active"`
	SupportsInference  bool   `json:"supportsInference"`
	UsableForInference bool   `json:"usableForInference"`
	Health             string `json:"health,omitempty"`
	StatusMessage      string `json:"statusMessage,omitempty"`
}

// SummarizeAccount strips the credential record down to GitHub account
// metadata for the settings UI.
func SummarizeAccount(account Account) AccountSummary {
	summary := AccountSummary{
		ID:                 account.ID,
		Kind:               "github",
		Host:               account.Host,
		Login:              account.Login,
		Label:              account.Login,
		Active:             true,
		SupportsInference:  true,
		UsableForInference: true,
		Health:             "available",
	}
	return summary
}

// secretOrEmpty reads a keychain entry, treating a missing entry as empty.
// The OS keychain returns an error for absent keys, which is the normal state
// on first sign-in.
func secretOrEmpty(store SecretStore, key string) (string, error) {
	raw, err := store.Get(key)
	if errors.Is(err, credentials.ErrKeychainNotFound) {
		return "", nil
	}
	return raw, err
}

// loadAccounts reads the stored account manifest.
func loadAccounts(store SecretStore) ([]Account, error) {
	raw, err := secretOrEmpty(store, accountManifestKey)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var payload struct {
		IDs []string `json:"ids"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, fmt.Errorf("decode Copilot account manifest: %w", err)
	}
	accounts := make([]Account, 0, len(payload.IDs))
	for _, id := range payload.IDs {
		account, err := loadAccount(store, id)
		if err != nil {
			continue
		}
		accounts = append(accounts, *account)
	}
	return accounts, nil
}

func loadAccount(store SecretStore, id string) (*Account, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("Copilot account ID is empty")
	}
	raw, err := secretOrEmpty(store, accountKeyPrefix+id)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, errors.New("Copilot account was not found")
	}
	var account Account
	if err := json.Unmarshal([]byte(raw), &account); err != nil {
		return nil, fmt.Errorf("decode Copilot account: %w", err)
	}
	if account.GitHubToken == "" {
		return nil, errors.New("Copilot account record is incomplete")
	}
	return &account, nil
}

func saveAccount(store SecretStore, account Account) error {
	if strings.TrimSpace(account.ID) == "" {
		return errors.New("Copilot account ID is required")
	}
	raw, err := json.Marshal(account)
	if err != nil {
		return fmt.Errorf("encode Copilot account: %w", err)
	}
	if err := store.Set(accountKeyPrefix+account.ID, string(raw)); err != nil {
		return fmt.Errorf("store Copilot account: %w", err)
	}
	return updateManifest(store, account.ID, true)
}

func deleteAccount(store SecretStore, id string) error {
	if err := store.Delete(accountKeyPrefix + id); err != nil {
		return fmt.Errorf("delete Copilot account: %w", err)
	}
	return updateManifest(store, id, false)
}

func updateManifest(store SecretStore, id string, add bool) error {
	raw, err := secretOrEmpty(store, accountManifestKey)
	if err != nil {
		return err
	}
	ids := []string{}
	if raw != "" {
		var payload struct {
			IDs []string `json:"ids"`
		}
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return fmt.Errorf("decode Copilot account manifest: %w", err)
		}
		ids = payload.IDs
	}
	updated := make([]string, 0, len(ids)+1)
	for _, existing := range ids {
		if existing == id {
			if add {
				updated = append(updated, existing)
			}
			continue
		}
		updated = append(updated, existing)
	}
	if add {
		updated = append(updated, id)
	}
	encoded, err := json.Marshal(map[string][]string{"ids": updated})
	if err != nil {
		return fmt.Errorf("encode Copilot account manifest: %w", err)
	}
	return store.Set(accountManifestKey, string(encoded))
}
