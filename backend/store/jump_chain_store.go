package store

import (
	"sync"

	"github.com/ys-ll/uniterm/backend/session"
)

const jumpChainFile = "jumpChains.json"

// JumpChainStore is encrypted with the connection store's key, but syncs
// independently so a connections-only scope never includes hop credentials.
type JumpChainStore struct {
	mu     sync.Mutex
	path   string
	cipher PasswordStore
	hash   string
}

type JumpChainData struct {
	JumpChains []session.JumpChain `json:"jumpChains"`
}

func (s *JumpChainStore) Load() (JumpChainData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, _, hash, _, err := loadEncryptedFile[JumpChainData](jumpChainFile, s.path, s.cipher)
	if err != nil {
		return JumpChainData{}, err
	}
	if data.JumpChains == nil {
		data.JumpChains = []session.JumpChain{}
	}
	if err := (session.ConnectionStoreData{JumpChains: data.JumpChains}).ValidateJumpChains(); err != nil {
		return JumpChainData{}, err
	}
	s.hash = hash
	return data, nil
}

func (s *JumpChainStore) Save(data JumpChainData) error      { return s.save(data, false) }
func (s *JumpChainStore) ForceSave(data JumpChainData) error { return s.save(data, true) }
func (s *JumpChainStore) save(data JumpChainData, force bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := (session.ConnectionStoreData{JumpChains: data.JumpChains}).ValidateJumpChains(); err != nil {
		return err
	}
	skip := s.hash
	if force {
		skip = forceWrite
	}
	hash, err := saveEncryptedFile(jumpChainFile, s.path, &data, s.cipher, skip)
	s.hash = hash
	return err
}

func (s *JumpChainStore) BlobName() string { return jumpChainFile }
func (s *JumpChainStore) ExportPlain() ([]byte, error) {
	return exportPlainStore(jumpChainFile, s.path, s.Load)
}
func (s *JumpChainStore) ImportPlain(raw []byte) error { return importPlainStore(raw, s.Save) }
