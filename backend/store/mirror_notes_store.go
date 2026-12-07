package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"time"
)

const mirrorNotesFileName = "mirrorNotes.json"

// MirrorNote is a user-authored label for one registry mirror URL. Notes are
// device-local by design: daemon.json has no comment field and injecting a
// custom key would pollute the daemon config and break Docker upgrades.
type MirrorNote struct {
	Note      string    `json:"note"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// MirrorNotesData maps a normalized host key ("runtime://user@host:port") to
// its per-URL notes. The host key carries no credentials.
type MirrorNotesData struct {
	Version int                           `json:"version"`
	Hosts   map[string]map[string]MirrorNote `json:"hosts"`
}

// MirrorNotesStore persists the mirror note map via the shared encrypted-file
// envelope (filestore.go): hash-skip, encrypt, atomic write.
type MirrorNotesStore struct {
	filePath string

	mu            sync.Mutex
	data          MirrorNotesData
	lastSavedHash string
}

func NewMirrorNotesStore(configDir string) *MirrorNotesStore {
	return &MirrorNotesStore{filePath: filepath.Join(configDir, mirrorNotesFileName)}
}

func (s *MirrorNotesStore) Load() (MirrorNotesData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, _, hash, existed, err := loadEncryptedFile[MirrorNotesData](mirrorNotesFileName, s.filePath, nil)
	if !existed || err != nil {
		s.data = MirrorNotesData{Version: 1, Hosts: map[string]map[string]MirrorNote{}}
		return s.data, nil
	}
	if out.Version == 0 {
		out.Version = 1
	}
	if out.Hosts == nil {
		out.Hosts = map[string]map[string]MirrorNote{}
	}
	s.data = out
	s.lastSavedHash = hash
	return s.data, nil
}

func (s *MirrorNotesStore) Save(data MirrorNotesData) error {
	if data.Version == 0 {
		data.Version = 1
	}
	if data.Hosts == nil {
		data.Hosts = map[string]map[string]MirrorNote{}
	}
	s.mu.Lock()
	s.data = data
	s.mu.Unlock()
	h, err := saveEncryptedFile(mirrorNotesFileName, s.filePath, &data, nil, s.lastSavedHash)
	s.lastSavedHash = h
	return err
}

func (s *MirrorNotesStore) GetAll() MirrorNotesData {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

// BlobName / ExportPlain / ImportPlain implement SyncableStore.
func (s *MirrorNotesStore) BlobName() string { return mirrorNotesFileName }

func (s *MirrorNotesStore) ExportPlain() ([]byte, error) {
	return exportPlainStore(mirrorNotesFileName, s.filePath, s.Load)
}

func (s *MirrorNotesStore) ImportPlain(raw []byte) error {
	var data MirrorNotesData
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("parse sync blob: %w", err)
	}
	return s.Save(data)
}
