package sync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func assertConnectionIDs(t *testing.T, dir string, want ...string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct{ Connections []struct{ ID string } }
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, row := range config.Connections {
		ids = append(ids, row.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, want) {
		t.Fatalf("got %v, want %v", ids, want)
	}
}

func TestSyncDirectionalMerge(t *testing.T) {
	for _, target := range []string{"push", "pull"} {
		t.Run(target, func(t *testing.T) {
			s, key := newFlowService(t)
			writeConnections(t, s.dataDir, "remote")
			if _, err := s.Sync(); err != nil {
				t.Fatal(err)
			}
			writeConnections(t, s.dataDir, "local")
			if _, err := s.SyncTo(target); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := DecryptConfigFilesScoped([]string{"connections.json"}, s.repoPath, dir, key); err != nil {
				t.Fatal(err)
			}
			if target == "push" {
				assertConnectionIDs(t, s.dataDir, "local")
				assertConnectionIDs(t, dir, "local", "remote")
			} else {
				assertConnectionIDs(t, s.dataDir, "local", "remote")
				assertConnectionIDs(t, dir, "remote")
			}
			if _, err := s.Sync(); err != nil {
				t.Fatal(err)
			}
			assertConnectionIDs(t, s.dataDir, "local", "remote")
			if err := DecryptConfigFilesScoped([]string{"connections.json"}, s.repoPath, dir, key); err != nil {
				t.Fatal(err)
			}
			assertConnectionIDs(t, dir, "local", "remote")
		})
	}
}

func TestAutoOverwriteProtection(t *testing.T) {
	s, key := newFlowService(t)
	writeConnections(t, s.dataDir, "first")
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.GetConfig()
	cfg.Strategy = "overwrite"
	cfg.AutoSync = true
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, s.dataDir, "connections.json", `{"groups":[],"connections":[{"id":"first","name":"n"},{"id":"new"}]}`)
	result, err := s.AutoSync()
	if err != nil || result.Direction != SyncPush {
		t.Fatalf("addition: %v %v", result, err)
	}
	pushRemoteContent(t, s, key, "replacement")
	result, err = s.AutoSync()
	if err != nil || result.Code != "paused" {
		t.Fatalf("protection: %v %v", result, err)
	}
	assertConnectionIDs(t, s.dataDir, "first", "new")
	cfg.AllowAutoOverwrite = true
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	result, err = s.AutoSync()
	if err != nil || result.Direction != SyncPull {
		t.Fatalf("allowed: %v %v", result, err)
	}
	assertConnectionIDs(t, s.dataDir, "replacement")
	cfg.Strategy = "keep"
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	cfg, _ = s.GetConfig()
	if cfg.AllowAutoOverwrite {
		t.Fatal("overwrite permission not cleared")
	}
}

func TestSnapshotSmartAndKeep(t *testing.T) {
	s, dir, _ := newSnapshotTestService(t, []string{"connections.json"})
	peer, other, _ := newSnapshotTestService(t, []string{"connections.json"})
	b := newFakeSnapshotBackend()
	run := func(svc *SyncService) {
		t.Helper()
		res, err := svc.syncSnapshot(b)
		if err != nil || res.Direction == SyncConflict {
			t.Fatalf("%v %v", res, err)
		}
	}
	writeConnections(t, dir, "base")
	run(s)
	run(peer)
	writeConfig(t, dir, "connections.json", `{"groups":[],"connections":[{"id":"base","name":"n"},{"id":"a"}]}`)
	writeConfig(t, other, "connections.json", `{"groups":[],"connections":[{"id":"base","name":"n"},{"id":"b"}]}`)
	run(peer)
	run(s)
	assertConnectionIDs(t, dir, "a", "b", "base")
	run(peer)
	assertConnectionIDs(t, other, "a", "b", "base")
	cfg, _ := s.GetConfig()
	cfg.Strategy = "keep"
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	writeConnections(t, dir, "base")
	run(s)
	assertConnectionIDs(t, dir, "a", "b", "base")
	cfg.Strategy = "smart"
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	writeConnections(t, dir, "base")
	run(s)
	run(peer)
	assertConnectionIDs(t, other, "base")
}

func TestSnapshotDirectionalOverwrite(t *testing.T) {
	s, dir, _ := newSnapshotTestService(t, []string{"connections.json"})
	cfg, _ := s.GetConfig()
	cfg.Strategy = "overwrite"
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	b := newFakeSnapshotBackend()
	writeConnections(t, dir, "remote")
	if _, err := s.syncSnapshotTo(b, "pull", false); err != nil || b.manifest != nil {
		t.Fatal("pull on empty remote must not upload")
	}
	if _, err := s.syncSnapshotTo(b, "push", false); err != nil {
		t.Fatal(err)
	}
	writeConnections(t, dir, "local")
	if _, err := s.syncSnapshotTo(b, "pull", false); err != nil {
		t.Fatal(err)
	}
	assertConnectionIDs(t, dir, "remote")
}

func TestSnapshotProtectedOverwrite(t *testing.T) {
	s, dir, _ := newSnapshotTestService(t, []string{"connections.json"})
	cfg, _ := s.GetConfig()
	cfg.Strategy = "overwrite"
	if err := s.SaveConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
	b := newFakeSnapshotBackend()
	writeConnections(t, dir, "remote")
	if _, err := s.syncSnapshot(b); err != nil {
		t.Fatal(err)
	}
	before := b.manifest.Version
	writeConnections(t, dir, "local")
	result, err := s.syncSnapshotTo(b, "auto", true)
	if err != nil || result.Code != "paused" || b.manifest.Version != before {
		t.Fatalf("protected: %v %v", result, err)
	}
	assertConnectionIDs(t, dir, "local")
	if _, err := s.syncSnapshotTo(b, "push", false); err != nil {
		t.Fatal(err)
	}
	writeConnections(t, dir, "stale")
	if _, err := s.syncSnapshotTo(b, "pull", false); err != nil {
		t.Fatal(err)
	}
	assertConnectionIDs(t, dir, "local")
}

func TestMergeConflictingEdits(t *testing.T) {
	base := []any{map[string]any{"id": "a", "name": "base"}}
	local := []any{map[string]any{"id": "a", "name": "local"}}
	remote := []any{map[string]any{"id": "a", "name": "remote"}}
	for _, keep := range []bool{false, true} {
		p := mergePolicy{direction: "auto", keep: keep}
		if _, ok := p.combine(base, local, remote); ok {
			t.Fatal("conflicting edits must require a decision")
		}
	}
	for target, want := range map[string]string{"push": "local", "pull": "remote"} {
		p := mergePolicy{direction: target, keep: true}
		got, ok := p.combine(base, local, remote)
		if !ok || got.([]any)[0].(map[string]any)["name"] != want {
			t.Fatalf("%s: %v", target, got)
		}
	}
}
