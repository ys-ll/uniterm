package session

import (
	"fmt"

	"github.com/ys-ll/uniterm/backend/credentials"
)

// buildPasswordPromptWatcher builds the sudo/su password offer watcher for an
// attached shell. The password is read lazily from the connection config and
// only ever written to the remote stdin, never handed to the frontend.
func (s *SSHSession) buildPasswordPromptWatcher(config ConnectionConfig) *passwordPromptWatcher {
	password := config.Password
	source := PasswordSourceSaved
	if s.passwordTypedAtLogin {
		source = PasswordSourceLogin
	}
	if credentials.IsEncrypted(password) {
		password = "" // never type ciphertext; the store failed to unlock it
	}
	current := func() string { return password }
	var fresh func() (string, error)
	var onRefused func(string)
	if appendsOTP(config) {
		// Password+code: reuse the login's one while the server still takes
		// it, then a new code (sudo goes through the same check as login).
		current, fresh = otpForPrompt(config, s.quit)
		key := otpKey(config)
		onRefused = func(pw string) { appendedOTP.forget(key, pw) }
	}
	sid := s.id
	w := newPasswordPromptWatcher(
		config.User,
		func() (string, PasswordPromptSource) { return current(), source },
		func(data []byte) error {
			s.mu.RLock()
			stdin := s.stdin
			s.mu.RUnlock()
			if stdin == nil {
				return fmt.Errorf("not connected")
			}
			// Straight to stdin, bypassing Write: lastSent (disconnect
			// diagnostics, logged as hex) must never hold the password.
			_, err := stdin.Write(s.encodeInput(data))
			return err
		},
		func(ev PasswordPromptEvent) {
			if PasswordPromptSink != nil {
				PasswordPromptSink(sid, ev)
			}
		},
	)
	w.fresh, w.onRefused = fresh, onRefused
	return w
}

func (s *SSHSession) feedPasswordPrompt(decoded []byte) {
	s.mu.RLock()
	w := s.pwPrompt
	s.mu.RUnlock()
	if w != nil && len(decoded) > 0 {
		w.Feed(string(decoded))
	}
}

// FillPasswordPrompt types the connection password at the prompt identified
// by offerID — only while that prompt is still waiting for input.
func (s *SSHSession) FillPasswordPrompt(offerID string) error {
	s.mu.RLock()
	w := s.pwPrompt
	s.mu.RUnlock()
	if w == nil {
		return errPasswordOfferStale{}
	}
	return w.Fill(offerID)
}

// FillPasswordPromptWith types secret — a saved credential the user picked —
// at the prompt identified by offerID, only while it is still waiting.
func (s *SSHSession) FillPasswordPromptWith(offerID, secret string) error {
	s.mu.RLock()
	w := s.pwPrompt
	s.mu.RUnlock()
	if w == nil {
		return errPasswordOfferStale{}
	}
	if credentials.IsEncrypted(secret) {
		return fmt.Errorf("saved credential is still encrypted (unlock uniTerm first)")
	}
	return w.FillWith(offerID, secret)
}

// DismissPasswordPrompt withdraws an offer the user declined.
func (s *SSHSession) DismissPasswordPrompt(offerID string) {
	s.mu.RLock()
	w := s.pwPrompt
	s.mu.RUnlock()
	w.Dismiss(offerID)
}

// PasswordPromptFiller is implemented by sessions that can answer password
// prompts on the user's confirmation.
type PasswordPromptFiller interface {
	FillPasswordPrompt(offerID string) error
	FillPasswordPromptWith(offerID, secret string) error
	DismissPasswordPrompt(offerID string)
}

var _ PasswordPromptFiller = (*SSHSession)(nil)
