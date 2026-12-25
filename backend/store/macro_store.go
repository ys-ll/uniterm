package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

const macroFileName = "macros.json"

// MacroStep is a single action in a macro. Type selects which field carries
// the payload: "text" (Text), "key" (Key), "sleep" (Ms), "expect" (Pattern,
// TimeoutMs).
type MacroStep struct {
	Type      string `json:"type"`
	Text      string `json:"text,omitempty"`
	Key       string `json:"key,omitempty"`
	Ms        int    `json:"ms,omitempty"`
	Pattern   string `json:"pattern,omitempty"`
	TimeoutMs int    `json:"timeoutMs,omitempty"`
}

type MacroShortcut struct {
	Ctrl  bool   `json:"ctrl"`
	Shift bool   `json:"shift"`
	Alt   bool   `json:"alt"`
	Key   string `json:"key"`
}

type Macro struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Remark    string         `json:"remark,omitempty"`
	Steps     []MacroStep    `json:"steps"`
	Shortcut  *MacroShortcut `json:"shortcut,omitempty"`
	SortOrder int            `json:"sortOrder"`
}

type MacroData struct {
	Version int     `json:"version"`
	Macros  []Macro `json:"macros"`
}

type MacroStore struct {
	configDir     string
	lastSavedHash string
}

func NewMacroStore(configDir string) *MacroStore {
	return &MacroStore{configDir: configDir}
}

func (s *MacroStore) filePath() string {
	return filepath.Join(s.configDir, macroFileName)
}

func (s *MacroStore) Save(data MacroData) error {
	h, err := saveEncryptedFile(macroFileName, s.filePath(), &data, nil, s.lastSavedHash)
	s.lastSavedHash = h
	return err
}

func (s *MacroStore) Load() (MacroData, error) {
	out, _, hash, existed, err := loadEncryptedFile[MacroData](macroFileName, s.filePath(), nil)
	if !existed {
		return MacroData{Version: 1, Macros: []Macro{}}, nil
	}
	if err != nil {
		return MacroData{}, err
	}
	if out.Version == 0 {
		out.Version = 1
	}
	if out.Macros == nil {
		out.Macros = []Macro{}
	}
	s.lastSavedHash = hash
	return out, nil
}

// BlobName, ExportPlain and ImportPlain implement the sync exchange contract
// (SyncableStore, declared in backend/sync/backend.go).

func (s *MacroStore) BlobName() string { return macroFileName }

func (s *MacroStore) ExportPlain() ([]byte, error) {
	return exportPlainStore(macroFileName, s.filePath(), s.Load)
}

// ImportPlain backfills Version and the empty macros slice before saving so
// the on-disk copy always carries the explicit shape, mirroring Load.
func (s *MacroStore) ImportPlain(raw []byte) error {
	var data MacroData
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("parse sync blob: %w", err)
	}
	if data.Version == 0 {
		data.Version = 1
	}
	if data.Macros == nil {
		data.Macros = []Macro{}
	}
	return s.Save(data)
}
