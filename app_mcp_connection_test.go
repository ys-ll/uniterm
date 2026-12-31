package main

import (
	"testing"

	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

type noopPasswordStore struct{}

func (noopPasswordStore) Encrypt(s string) (string, error) { return s, nil }
func (noopPasswordStore) Decrypt(s string) (string, error) { return s, nil }

func TestAppMCPListIdentitiesAndCreateConnection(t *testing.T) {
	dir := t.TempDir()
	connStore, err := store.NewConnectionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	connStore.SetPasswordStore(noopPasswordStore{})
	idStore, err := store.NewIdentityStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	idStore.SetPasswordStore(noopPasswordStore{})

	if err := idStore.Save(session.IdentityStoreData{
		Identities: []session.Identity{
			{ID: "id-prod", Name: "Prod Key", Username: "ops", AuthType: "keyText", KeyContent: "PRIVATE KEY SECRET", Password: "secret"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := connStore.Save(session.ConnectionStoreData{
		Groups: []session.ConnectionGroup{{ID: "grp-1", Name: "Production"}},
	}); err != nil {
		t.Fatal(err)
	}

	app := &App{
		connectionStore: connStore,
		identityStore:   idStore,
	}

	// Verify list_identities returns safe metadata only
	ids := app.mcpListIdentities()
	if len(ids) != 1 || ids[0].ID != "id-prod" || ids[0].Name != "Prod Key" || ids[0].Username != "ops" || ids[0].AuthType != "keyText" {
		t.Fatalf("unexpected identities: %+v", ids)
	}

	// Create connection referencing identity by name and group by name
	created, err := app.mcpCreateConnection(mcp.CreateConnectionParams{
		Name:       "App Server 1",
		Type:       "ssh",
		Host:       "10.10.0.5",
		IdentityID: "Prod Key",
		GroupID:    "Production",
	})
	if err != nil {
		t.Fatalf("mcpCreateConnection failed: %v", err)
	}
	if created.ID == "" || created.Port != 22 || created.User != "ops" || created.IdentityID != "id-prod" {
		t.Fatalf("unexpected created summary: %+v", created)
	}

	// Verify persisted cleanly with AuthType="identity"
	saved, err := connStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Connections) != 1 {
		t.Fatalf("expected 1 saved connection, got %d", len(saved.Connections))
	}
	sc := saved.Connections[0]
	if sc.AuthType != "identity" || sc.IdentityId != "id-prod" || sc.GroupId == nil || *sc.GroupId != "grp-1" || sc.Password != "" {
		t.Fatalf("unexpected persisted connection: %+v", sc)
	}

	// Unknown identity must be rejected
	if _, err := app.mcpCreateConnection(mcp.CreateConnectionParams{
		Type:       "ssh",
		Host:       "10.10.0.6",
		IdentityID: "non-existent",
	}); err == nil {
		t.Fatal("expected error for unknown identity")
	}
}
