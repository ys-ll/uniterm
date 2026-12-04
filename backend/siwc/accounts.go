package siwc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/ys-ll/uniterm/backend/credentials"
)

const (
	accountIndexKey      = "chatgpt/accounts-index"
	hostIDKey            = "chatgpt/ext-agent-host-id"
	accountChunkSize     = 1800
	maxAccountChunks     = 1024
	accountStorageFormat = "chatgpt-account-chunks-v1"
)

type accountManifest struct {
	StorageFormat string `json:"storage_format"`
	Generation    string `json:"generation"`
	ChunkCount    int    `json:"chunk_count"`
	PayloadSHA256 string `json:"payload_sha256"`
}

func accountChunkKey(id, generation string, index int) string {
	return accountKey(id) + "/" + generation + "/" + strconv.Itoa(index)
}

func splitAccountPayload(payload string) []string {
	var chunks []string
	for len(payload) > accountChunkSize {
		end := accountChunkSize
		for end > 0 && !utf8.RuneStart(payload[end]) {
			end--
		}
		chunks = append(chunks, payload[:end])
		payload = payload[end:]
	}
	if payload != "" {
		chunks = append(chunks, payload)
	}
	return chunks
}

func readAccountPayload(store SecretStore, id, rootValue string) (string, error) {
	var manifest accountManifest
	if err := json.Unmarshal([]byte(rootValue), &manifest); err != nil || manifest.StorageFormat != accountStorageFormat {
		// Pre-chunking versions stored the account JSON directly in one entry.
		return rootValue, nil
	}
	if manifest.Generation == "" || manifest.ChunkCount < 1 || manifest.ChunkCount > maxAccountChunks {
		return "", errors.New("stored ChatGPT credential manifest is invalid")
	}
	var payload strings.Builder
	for i := 0; i < manifest.ChunkCount; i++ {
		chunk, err := store.Get(accountChunkKey(id, manifest.Generation, i))
		if err != nil {
			return "", fmt.Errorf("load ChatGPT credential chunk %d: %w", i, err)
		}
		if len(chunk) > accountChunkSize || !utf8.ValidString(chunk) {
			return "", errors.New("stored ChatGPT credential chunk is invalid")
		}
		payload.WriteString(chunk)
	}
	data := payload.String()
	digest := sha256.Sum256([]byte(data))
	if hex.EncodeToString(digest[:]) != manifest.PayloadSHA256 {
		return "", errors.New("stored ChatGPT credentials failed integrity check")
	}
	return data, nil
}

func deleteAccountChunks(store SecretStore, id string, manifest accountManifest) {
	if manifest.StorageFormat != accountStorageFormat || manifest.Generation == "" || manifest.ChunkCount < 1 || manifest.ChunkCount > maxAccountChunks {
		return
	}
	for i := 0; i < manifest.ChunkCount; i++ {
		_ = store.Delete(accountChunkKey(id, manifest.Generation, i))
	}
}

// SecretStore is implemented by the desktop OS keychain. Values handled by
// this interface must never be returned to the renderer or written to config.
type SecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// Account holds private ChatGPT OAuth credentials. Keep this type in the Go
// backend; frontend methods must return AccountSummary instead.
type Account struct {
	ClientID       string    `json:"client_id"`
	Subject        string    `json:"subject"`
	Email          string    `json:"email,omitempty"`
	Name           string    `json:"name,omitempty"`
	ExtAgentHostID string    `json:"ext_agent_host_id"`
	IDToken        string    `json:"id_token"`
	AccessToken    string    `json:"access_token"`
	RefreshToken   string    `json:"refresh_token"`
	TokenType      string    `json:"token_type"`
	ExpiresAt      time.Time `json:"expires_at"`
	Scopes         []string  `json:"scopes"`
}

// AccountSummary contains only non-secret information safe for the UI.
type AccountSummary struct {
	ID             string `json:"id"`
	Email          string `json:"email,omitempty"`
	Name           string `json:"name,omitempty"`
	HasCredentials bool   `json:"hasCredentials"`
	CanUsePlan     bool   `json:"canUsePlan"`
}

func accountKey(id string) string { return "chatgpt/account/" + id }

// NewAccountID is an opaque, stable identifier that distinguishes both the
// validated user and the OAuth client registration/workspace.
func NewAccountID(clientID, subject string) string {
	sum := sha256.Sum256([]byte(clientID + "\x00" + subject))
	return "acct-" + hex.EncodeToString(sum[:])
}

func summarizeAccount(id string, account Account) AccountSummary {
	return AccountSummary{
		ID:             id,
		Email:          account.Email,
		Name:           account.Name,
		HasCredentials: account.AccessToken != "" || account.RefreshToken != "" || account.IDToken != "",
		CanUsePlan:     HasPlanUseScope(strings.Join(account.Scopes, " ")) && (account.AccessToken != "" || account.RefreshToken != ""),
	}
}

// GetOrCreateHostID persists the per-install host identifier in the OS
// credential store before it is sent to OpenAI.
func GetOrCreateHostID(store SecretStore) (string, error) {
	existing, err := store.Get(hostIDKey)
	if err == nil {
		if strings.TrimSpace(existing) == "" {
			return "", errors.New("stored ChatGPT host ID is empty")
		}
		return existing, nil
	}
	if !errors.Is(err, credentials.ErrKeychainNotFound) {
		return "", fmt.Errorf("read ChatGPT host ID: %w", err)
	}
	id := "urn:uuid:" + uuid.NewString()
	if err := store.Set(hostIDKey, id); err != nil {
		return "", fmt.Errorf("store ChatGPT host ID: %w", err)
	}
	return id, nil
}

// SaveAccount stores verified account credentials and updates an index containing
// only opaque IDs. Accounts without plan-use permission remain visible in
// Settings, but AccountToken refuses to use them for inference. The serialized
// credential record is split across bounded keychain entries because some
// OS credential stores impose a per-item size limit.
func SaveAccount(store SecretStore, account Account) (string, error) {
	if store == nil {
		return "", errors.New("ChatGPT credential store is unavailable")
	}
	if account.ClientID == "" || account.Subject == "" {
		return "", errors.New("ChatGPT account identity is incomplete")
	}
	id := NewAccountID(account.ClientID, account.Subject)
	data, err := json.Marshal(account)
	if err != nil {
		return "", fmt.Errorf("encode ChatGPT credentials: %w", err)
	}
	chunks := splitAccountPayload(string(data))
	if len(chunks) == 0 || len(chunks) > maxAccountChunks {
		return "", errors.New("ChatGPT credential record is too large")
	}
	ids, err := readAccountIndex(store)
	if err != nil {
		return "", err
	}
	rootKey := accountKey(id)
	oldRoot, oldErr := store.Get(rootKey)
	oldExists := oldErr == nil
	if oldErr != nil && !errors.Is(oldErr, credentials.ErrKeychainNotFound) {
		return "", fmt.Errorf("read existing ChatGPT credentials: %w", oldErr)
	}
	var oldManifest accountManifest
	if oldExists {
		_ = json.Unmarshal([]byte(oldRoot), &oldManifest)
	}

	generation := uuid.NewString()
	written := make([]string, 0, len(chunks))
	cleanupNew := func() {
		for _, key := range written {
			_ = store.Delete(key)
		}
	}
	for i, chunk := range chunks {
		chunkKey := accountChunkKey(id, generation, i)
		if err := store.Set(chunkKey, chunk); err != nil {
			cleanupNew()
			return "", fmt.Errorf("store ChatGPT credential chunk %d: %w", i, err)
		}
		written = append(written, chunkKey)
	}
	digest := sha256.Sum256(data)
	manifestData, err := json.Marshal(accountManifest{
		StorageFormat: accountStorageFormat,
		Generation:    generation,
		ChunkCount:    len(chunks),
		PayloadSHA256: hex.EncodeToString(digest[:]),
	})
	if err != nil {
		cleanupNew()
		return "", fmt.Errorf("encode ChatGPT credential manifest: %w", err)
	}
	if err := store.Set(rootKey, string(manifestData)); err != nil {
		cleanupNew()
		return "", fmt.Errorf("store ChatGPT credential manifest: %w", err)
	}

	known := false
	for _, existingID := range ids {
		if existingID == id {
			known = true
			break
		}
	}
	if !known {
		ids = append(ids, id)
		if err := writeAccountIndex(store, ids); err != nil {
			var restoreErr error
			if oldExists {
				restoreErr = store.Set(rootKey, oldRoot)
			} else {
				restoreErr = store.Delete(rootKey)
			}
			if restoreErr != nil {
				return "", fmt.Errorf("%v; restore prior ChatGPT credentials: %w", err, restoreErr)
			}
			cleanupNew()
			return "", err
		}
	}
	deleteAccountChunks(store, id, oldManifest)
	return id, nil
}

// LoadAccount returns a private credential record for backend-only use.
func LoadAccount(store SecretStore, id string) (Account, error) {
	if id == "" || strings.ContainsAny(id, "/\\") {
		return Account{}, errors.New("invalid ChatGPT account ID")
	}
	data, err := store.Get(accountKey(id))
	if err != nil {
		return Account{}, fmt.Errorf("load ChatGPT credentials: %w", err)
	}
	data, err = readAccountPayload(store, id, data)
	if err != nil {
		return Account{}, err
	}
	var account Account
	if err := json.Unmarshal([]byte(data), &account); err != nil {
		return Account{}, errors.New("stored ChatGPT credentials are invalid")
	}
	if NewAccountID(account.ClientID, account.Subject) != id {
		return Account{}, errors.New("stored ChatGPT credentials do not match account ID")
	}
	return account, nil
}

// ListAccounts returns renderer-safe metadata only.
func ListAccounts(store SecretStore) ([]AccountSummary, error) {
	ids, err := readAccountIndex(store)
	if err != nil {
		return nil, err
	}
	accounts := make([]AccountSummary, 0, len(ids))
	for _, id := range ids {
		account, err := LoadAccount(store, id)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, summarizeAccount(id, account))
	}
	return accounts, nil
}

// DeleteAccount removes credentials and then removes the opaque ID from the
// local index. The caller should revoke the refresh token before deleting.
func DeleteAccount(store SecretStore, id string) error {
	if id == "" || strings.ContainsAny(id, "/\\") {
		return errors.New("invalid ChatGPT account ID")
	}
	ids, err := readAccountIndex(store)
	if err != nil {
		return err
	}
	rootKey := accountKey(id)
	root, err := store.Get(rootKey)
	if err != nil {
		return fmt.Errorf("read ChatGPT credentials before deletion: %w", err)
	}
	var manifest accountManifest
	_ = json.Unmarshal([]byte(root), &manifest)
	deleteAccountChunks(store, id, manifest)
	if err := store.Delete(rootKey); err != nil {
		return fmt.Errorf("delete ChatGPT credentials: %w", err)
	}
	filtered := ids[:0]
	for _, known := range ids {
		if known != id {
			filtered = append(filtered, known)
		}
	}
	if err := writeAccountIndex(store, filtered); err != nil {
		return err
	}
	return nil
}

func readAccountIndex(store SecretStore) ([]string, error) {
	data, err := store.Get(accountIndexKey)
	if err != nil {
		if errors.Is(err, credentials.ErrKeychainNotFound) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("read ChatGPT account index: %w", err)
	}
	var ids []string
	if err := json.Unmarshal([]byte(data), &ids); err != nil {
		return nil, errors.New("stored ChatGPT account index is invalid")
	}
	return ids, nil
}

func writeAccountIndex(store SecretStore, ids []string) error {
	data, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("encode ChatGPT account index: %w", err)
	}
	if err := store.Set(accountIndexKey, string(data)); err != nil {
		return fmt.Errorf("store ChatGPT account index: %w", err)
	}
	return nil
}
