package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/ys-ll/uniterm/backend/database"
)

const jdbcPluginStoreFileName = "jdbc_plugins.json"

// JDBCPluginStore persists the configured JDBC database plugins
// (jdbc_plugins.json in the data dir). No secrets inside — driver jars are
// referenced by path and never encrypted.
type JDBCPluginStore struct {
	configDir string
	mu        sync.Mutex
}

func NewJDBCPluginStore(configDir string) (*JDBCPluginStore, error) {
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, err
	}
	return &JDBCPluginStore{configDir: configDir}, nil
}

func (s *JDBCPluginStore) filePath() string {
	return filepath.Join(s.configDir, jdbcPluginStoreFileName)
}

type jdbcPluginStoreData struct {
	Plugins []database.JDBCPluginConfig `json:"plugins"`
}

// Load returns the configured plugins; a missing file means none yet.
func (s *JDBCPluginStore) Load() ([]database.JDBCPluginConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.filePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var parsed jdbcPluginStoreData
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	return parsed.Plugins, nil
}

// Save writes the plugin list atomically (temp file + rename, matching the
// other stores).
func (s *JDBCPluginStore) Save(plugins []database.JDBCPluginConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(jdbcPluginStoreData{Plugins: plugins}, "", "  ")
	if err != nil {
		return err
	}
	target := s.filePath()
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
