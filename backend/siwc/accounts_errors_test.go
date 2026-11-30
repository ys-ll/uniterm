package siwc

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAccountStoreDoesNotTreatKeychainFailureAsEmptyIndex(t *testing.T) {
	store := newMemorySecrets()
	store.getErr = errors.New("OS keychain is unavailable")
	_, err := SaveAccount(store, Account{ClientID: "client", Subject: "sub", Scopes: []string{"chatgpt.tokens.use.direct"}})
	if err == nil {
		t.Fatal("SaveAccount swallowed a keychain read failure")
	}
}

func TestAccountTokenFailsClosedWithoutPlanUseScope(t *testing.T) {
	store := newMemorySecrets()
	id, err := SaveAccount(store, Account{
		ClientID: "client", Subject: "sub", AccessToken: "must-not-be-used",
		ExpiresAt: time.Now().Add(time.Hour), Scopes: []string{"openid", "profile"},
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(store, nil, nil)
	if token, err := manager.AccountToken(context.Background(), id); !errors.Is(err, ErrPlanUseScopeMissing) || token != "" {
		t.Fatalf("AccountToken() = %q, %v; want empty token and plan-use denial", token, err)
	}
}
