package siwc

import (
	"encoding/json"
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
