package store

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	AppLockMinMinutes     = 1
	AppLockMaxMinutes     = 1440
	AppLockDefaultMinutes = 5
	AppLockOff            = "off"
	AppLockMaster         = "master"
	AppLockIndependent    = "independent"
)

// AppLockSettings is local to this OS account and data directory, never synced.
type AppLockSettings struct {
	Mode        string `json:"mode"`
	Startup     bool   `json:"startup"`
	System      bool   `json:"system"`
	IdleEnabled bool   `json:"idleEnabled"`
	IdleMinutes int    `json:"idleMinutes"`
}

func AppLockPath(hash string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "uniTerm", "locks", hash+".json"), nil
}

// AppLockConfig stays on disk. Only AppLockSettings crosses the UI bridge.
type AppLockConfig struct {
	AppLockSettings
	Salt     []byte `json:"salt,omitempty"`
	Verifier []byte `json:"verifier,omitempty"`
}

func (p AppLockConfig) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return atomicWriteFile(path, data, 0600)
}
