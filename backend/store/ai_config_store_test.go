package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAIConfigStore_MigrateFromSettings(t *testing.T) {
	dir := t.TempDir()
	ss := &SettingsStore{configDir: dir}
	acs, err := NewAIConfigStore(dir)
	if err != nil {
		t.Fatalf("NewAIConfigStore: %v", err)
	}

	// Seed settings.json with a user model. The cipher is wired (as it always
	// is in production startup) so the plaintext key lands encrypted on disk.
	ss.SetPasswordStore(fakeCipherStore{})
	settings := defaultSettings()
	settings.AI.Models[0].APIKey = "sk-user-key"
	disabled := false
	settings.AI.AutoCompact = &disabled
	settings.AI.ContextTokenBudget = 512000
	settings.AI.SummaryModelID = "model-default"
	if err := ss.Save(settings); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	acs.SetPasswordStore(fakeCipherStore{})
	if err := acs.MigrateFromSettingsIfNeeded(settings); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg, err := acs.Load()
	if err != nil {
		t.Fatalf("load migrated config: %v", err)
	}
	if len(cfg.Models) != 1 || cfg.Models[0].APIKey != "sk-user-key" {
		t.Fatalf("migrated models: %+v", cfg.Models)
	}
	if cfg.MaxTurns == nil || *cfg.MaxTurns != defaultMaxTurns {
		t.Fatalf("migrated maxTurns: %v", cfg.MaxTurns)
	}
	if cfg.AutoCompact == nil || *cfg.AutoCompact || cfg.ContextTokenBudget != 512000 || cfg.SummaryModelID != "model-default" {
		t.Fatalf("context preferences lost during migration: %+v", cfg)
	}

	// The settings.json copy must stay intact for rollback compatibility.
	after, err := ss.Load()
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if len(after.AI.Models) != 1 || after.AI.Models[0].APIKey != "sk-user-key" {
		t.Fatalf("settings.json AI copy was mutated by migration: %+v", after.AI.Models)
	}

	// Idempotent: a second migration is a no-op (file already exists).
	settings2 := defaultSettings()
	settings2.AI.Models[0].Name = "changed"
	if err := acs.MigrateFromSettingsIfNeeded(settings2); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	cfg2, _ := acs.Load()
	if cfg2.Models[0].Name != "Default" {
		t.Fatalf("second migration overwrote ai.json: %+v", cfg2.Models[0])
	}
}

func TestAIConfigStore_RoundTripEncryption(t *testing.T) {
	dir := t.TempDir()
	acs, err := NewAIConfigStore(dir)
	if err != nil {
		t.Fatalf("NewAIConfigStore: %v", err)
	}
	ps := fakePasswordStore{prefix: "enc:v1:test:"}
	acs.SetPasswordStore(ps)

	cfg := AIStoreData{MaxTurns: intPtr(7), Models: []AIModelConfig{{
		ID: "m1", Name: "Prod", APIKey: "sk-live", BaseURL: "https://x", Model: "m", Protocol: "anthropic",
	}}}
	if err := acs.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	// Raw file must not contain the plaintext key.
	raw, err := os.ReadFile(filepath.Join(dir, "ai.json"))
	if err != nil {
		t.Fatalf("read raw: %v", err)
	}
	var rawCfg AIStoreData
	if err := json.Unmarshal(raw, &rawCfg); err != nil {
		t.Fatalf("parse raw ai.json: %v", err)
	}
	if rawCfg.Models[0].APIKey != "enc:v1:test:sk-live" {
		t.Fatalf("apiKey not stored encrypted: %q", rawCfg.Models[0].APIKey)
	}

	got, err := acs.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Models[0].APIKey != "sk-live" {
		t.Fatalf("roundtrip key mismatch: %q", got.Models[0].APIKey)
	}
	if got.MaxTurns == nil || *got.MaxTurns != 7 {
		t.Fatalf("roundtrip maxTurns: %v", got.MaxTurns)
	}
}

func TestAIConfigStore_ContextPreferencesSurviveRestartAndSync(t *testing.T) {
	dir := t.TempDir()
	disabled := false
	acs, err := NewAIConfigStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := acs.Save(AIStoreData{MaxTurns: intPtr(20), AutoCompact: &disabled,
		ContextTokenBudget: 1000000, SummaryModelID: "summary-model"}); err != nil {
		t.Fatal(err)
	}
	// Read from a new store instance, then exercise the cloud-sync envelope.
	restarted, err := NewAIConfigStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := restarted.ExportPlain()
	if err != nil {
		t.Fatal(err)
	}
	synced, err := NewAIConfigStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := synced.ImportPlain(raw); err != nil {
		t.Fatal(err)
	}
	got, err := synced.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.AutoCompact == nil || *got.AutoCompact || got.ContextTokenBudget != 1000000 || got.SummaryModelID != "summary-model" {
		t.Fatalf("context preferences lost: %+v", got)
	}
}

func TestAIModelRequestTimeoutSurvivesRestartAndSync(t *testing.T) {
	s := mustAIStore(t)
	if err := s.ImportPlain([]byte(`{"maxTurns":20,"models":[{"id":"m","requestTimeoutSeconds":1200}]}`)); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewAIConfigStore(s.configDir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := restarted.ExportPlain()
	if err != nil {
		t.Fatal(err)
	}
	synced := mustAIStore(t)
	if err := synced.ImportPlain(raw); err != nil {
		t.Fatal(err)
	}
	raw, err = synced.ExportPlain()
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Models []map[string]interface{} `json:"models"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Models) != 1 || cfg.Models[0]["requestTimeoutSeconds"] != float64(1200) {
		t.Fatalf("model timeout lost: %s", raw)
	}
}

func mustAIStore(t *testing.T) *AIConfigStore {
	t.Helper()
	s, err := NewAIConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewAIConfigStore: %v", err)
	}
	s.SetPasswordStore(fakeCipherStore{})
	return s
}

// TestAIConfigStoreSyncRoundTrip pins the sync exchange contract for ai.json:
// the blob must carry plaintext apiKeys and survive a round-trip through a
// store on another directory.
func TestAIConfigStoreSyncRoundTrip(t *testing.T) {
	a := mustAIStore(t)
	maxTurns := 12
	seed := AIStoreData{MaxTurns: &maxTurns, Models: []AIModelConfig{{
		ID: "m1", Name: "model", APIKey: "sk-test", BaseURL: "https://x", Model: "gpt",
	}}}
	if err := a.Save(seed); err != nil {
		t.Fatalf("Save: %v", err)
	}
	plain, err := a.ExportPlain()
	if err != nil {
		t.Fatalf("ExportPlain: %v", err)
	}
	if !contains(string(plain), "sk-test") || contains(string(plain), "enc:v1:") {
		t.Fatalf("blob must carry plaintext secrets: %s", plain)
	}
	b := mustAIStore(t)
	if err := b.ImportPlain(plain); err != nil {
		t.Fatalf("ImportPlain: %v", err)
	}
	got, err := b.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.MaxTurns == nil || *got.MaxTurns != 12 || len(got.Models) != 1 ||
		got.Models[0].ID != "m1" || got.Models[0].APIKey != "sk-test" {
		t.Fatalf("ai config lost: %+v", got)
	}
}
