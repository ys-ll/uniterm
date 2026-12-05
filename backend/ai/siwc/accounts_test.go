package siwc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/credentials"
)

type memorySecrets struct {
	values map[string]string
	getErr error
}

func newMemorySecrets() *memorySecrets { return &memorySecrets{values: make(map[string]string)} }
func (m *memorySecrets) Get(key string) (string, error) {
	if m.getErr != nil {
		return "", m.getErr
	}
	value, ok := m.values[key]
	if !ok {
		return "", credentials.ErrKeychainNotFound
	}
	return value, nil
}
func (m *memorySecrets) Set(key, value string) error { m.values[key] = value; return nil }
func (m *memorySecrets) Delete(key string) error     { delete(m.values, key); return nil }

type sizeLimitedSecrets struct {
	*memorySecrets
	maxBytes int
}

func (s sizeLimitedSecrets) Set(key, value string) error {
	if len(value) > s.maxBytes {
		return errors.New("data passed to Set was too big")
	}
	return s.memorySecrets.Set(key, value)
}

func TestAccountIDIsStableAndRegistrationSpecific(t *testing.T) {
	first := NewAccountID("client-a", "subject-1")
	if first != NewAccountID("client-a", "subject-1") {
		t.Fatal("same registration produced different account IDs")
	}
	if first == NewAccountID("client-b", "subject-1") || first == NewAccountID("client-a", "subject-2") {
		t.Fatal("different registrations or identities collided")
	}
	if strings.Contains(first, "subject") || strings.Contains(first, "client-a") {
		t.Fatal("account ID exposes source identifiers")
	}
}

func TestAccountStoreRetainsIdentityWithoutPlanUseScope(t *testing.T) {
	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{ClientID: "client", Subject: "sub", Scopes: []string{"openid", "profile"}})
	if err != nil {
		t.Fatalf("SaveAccount() error = %v", err)
	}
	accounts, err := ListAccounts(store)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].ID != id || accounts[0].CanUsePlan {
		t.Fatalf("ListAccounts() = %#v, want signed-in account without plan use", accounts)
	}
}

func TestAccountStoreKeepsTokensBackendOnly(t *testing.T) {
	store := newMemorySecrets()
	account := Account{
		ClientID: "client", Subject: "subject", Email: "user@example.com",
		IDToken: "id-secret", AccessToken: "access-secret", RefreshToken: "refresh-secret",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour),
		Scopes: []string{"openid", "chatgpt.tokens.use.direct"},
	}
	id, err := SaveAccount(store, account)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := ListAccounts(store)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary) != 1 || summary[0].ID != id || summary[0].Email != account.Email || !summary[0].CanUsePlan {
		t.Fatalf("ListAccounts() = %#v", summary)
	}
	index := store.values[accountIndexKey]
	for _, token := range []string{"id-secret", "access-secret", "refresh-secret", account.Email} {
		if strings.Contains(index, token) {
			t.Fatalf("account index contains sensitive account data")
		}
	}
	summaryJSON, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"id-secret", "access-secret", "refresh-secret"} {
		if strings.Contains(string(summaryJSON), token) {
			t.Fatalf("renderer-safe account summary exposes a token")
		}
	}
	loaded, err := LoadAccount(store, id)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AccessToken != account.AccessToken || loaded.RefreshToken != account.RefreshToken {
		t.Fatal("backend credential record did not round-trip")
	}
}

func TestAccountStoreChunksCredentialsWithinKeychainLimit(t *testing.T) {
	store := sizeLimitedSecrets{memorySecrets: newMemorySecrets(), maxBytes: 2560}
	account := Account{
		ClientID: "client", Subject: "subject", Email: "user@example.com", Name: "Test 🧪",
		IDToken: strings.Repeat("i", 5000), AccessToken: strings.Repeat("a", 5000),
		RefreshToken: strings.Repeat("r", 5000), TokenType: "Bearer",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: []string{"openid", "chatgpt.tokens.use.direct"},
	}
	id, err := SaveAccount(store, account)
	if err != nil {
		t.Fatalf("SaveAccount() with Windows-sized credential entries: %v", err)
	}
	loaded, err := LoadAccount(store, id)
	if err != nil {
		t.Fatalf("LoadAccount() after chunked save: %v", err)
	}
	if loaded.IDToken != account.IDToken || loaded.AccessToken != account.AccessToken || loaded.RefreshToken != account.RefreshToken || loaded.Name != account.Name {
		t.Fatal("chunked credential payload did not round-trip")
	}
	for key, value := range store.values {
		if len(value) > store.maxBytes {
			t.Errorf("keychain entry %q is %d bytes, exceeds limit %d", key, len(value), store.maxBytes)
		}
	}
	if err := DeleteAccount(store, id); err != nil {
		t.Fatalf("DeleteAccount() after chunked save: %v", err)
	}
	for key := range store.values {
		if strings.HasPrefix(key, accountKey(id)) {
			t.Errorf("DeleteAccount() left credential entry %q", key)
		}
	}
}

func TestLoadAccountSupportsLegacySingleEntryFormat(t *testing.T) {
	store := newMemorySecrets()
	account := Account{ClientID: "legacy-client", Subject: "legacy-subject", AccessToken: "legacy-token"}
	id := NewAccountID(account.ClientID, account.Subject)
	data, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	store.values[accountKey(id)] = string(data)
	store.values[accountIndexKey] = `["` + id + `"]`

	loaded, err := LoadAccount(store, id)
	if err != nil {
		t.Fatalf("LoadAccount() legacy entry: %v", err)
	}
	if loaded.AccessToken != account.AccessToken {
		t.Fatalf("legacy access token = %q, want %q", loaded.AccessToken, account.AccessToken)
	}
}

func TestDeleteAccountRemovesIndexAndSecret(t *testing.T) {
	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{ClientID: "client", Subject: "sub", Scopes: []string{"chatgpt.tokens.use.direct"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteAccount(store, id); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAccount(store, id); err == nil {
		t.Fatal("deleted account can still be loaded")
	}
	accounts, err := ListAccounts(store)
	if err != nil || len(accounts) != 0 {
		t.Fatalf("ListAccounts after deletion = %#v, err=%v", accounts, err)
	}
}
