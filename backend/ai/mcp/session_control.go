package mcp

import (
	"fmt"
	"time"
)

// Session access levels for interactive foreground terminal control.
const (
	SessionAccessNone  = "none"
	SessionAccessRead  = "read"
	SessionAccessWrite = "write"
)

// SessionControlState describes an external MCP agent's current attachment and
// permission level on a live interactive terminal session.
//
// Epoch is incremented monotonically on every takeover, revoke, detach, or
// re-grant. Every foreground operation captures the session's Epoch before
// awaiting user approval and re-verifies it before writing to the PTY, so an
// approval dialog left open across a user takeover can never replay stale
// input even if control is later handed back to the same agent.
type SessionControlState struct {
	SessionID string `json:"sessionId"`
	Mode      string `json:"mode"` // "none" | "read" | "write"
	Client    string `json:"client,omitempty"`
	Epoch     uint64 `json:"epoch"`
	Explicit  bool   `json:"explicit"`
	UpdatedAt int64  `json:"updatedAt"`
}

func normalizeSessionAccess(mode string) (string, error) {
	switch mode {
	case SessionAccessNone, SessionAccessRead, SessionAccessWrite:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid session access mode %q (want none|read|write)", mode)
	}
}

// SessionControl returns the current control state for sessionID.
func (s *Server) SessionControl(sessionID string) SessionControlState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.sessionControls[sessionID]; ok {
		return st
	}
	return SessionControlState{SessionID: sessionID, Mode: SessionAccessNone}
}

// ListSessionControls returns all tracked session control states.
func (s *Server) ListSessionControls() []SessionControlState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SessionControlState, 0, len(s.sessionControls))
	for _, st := range s.sessionControls {
		out = append(out, st)
	}
	return out
}

// SetSessionAccess updates the explicit access level for sessionID. Any change
// bumps Epoch so in-flight approvals from a prior grant/epoch are invalidated.
func (s *Server) SetSessionAccess(sessionID, mode, client string) (SessionControlState, error) {
	norm, err := normalizeSessionAccess(mode)
	if err != nil {
		return SessionControlState{}, err
	}
	s.mu.Lock()
	if s.sessionControls == nil {
		s.sessionControls = make(map[string]SessionControlState)
	}
	prev := s.sessionControls[sessionID]
	cancelPending := prev.Mode != norm && (norm == SessionAccessNone || (prev.Mode == SessionAccessWrite && norm == SessionAccessRead))
	nextClient := client
	if norm == SessionAccessNone {
		nextClient = ""
	} else if nextClient == "" {
		nextClient = prev.Client
	}
	next := SessionControlState{
		SessionID: sessionID,
		Mode:      norm,
		Client:    nextClient,
		Epoch:     prev.Epoch + 1,
		Explicit:  true,
		UpdatedAt: time.Now().UnixMilli(),
	}
	s.sessionControls[sessionID] = next
	s.mu.Unlock()

	if cancelPending && s.env.CancelSessionApprovals != nil {
		reason := "session access revoked"
		if norm == SessionAccessRead {
			reason = "session downgraded to read-only"
		}
		s.env.CancelSessionApprovals(sessionID, reason)
	}
	if s.env.OnSessionControl != nil {
		s.env.OnSessionControl(next)
	}
	return next, nil
}

// TakeoverSession immediately revokes external agent access on sessionID,
// bumps the session's control Epoch, cancels any pending approval dialogs for
// that session, and notifies the UI.
func (s *Server) TakeoverSession(sessionID string) SessionControlState {
	s.mu.Lock()
	if s.sessionControls == nil {
		s.sessionControls = make(map[string]SessionControlState)
	}
	prev := s.sessionControls[sessionID]
	next := SessionControlState{
		SessionID: sessionID,
		Mode:      SessionAccessNone,
		Client:    "",
		Epoch:     prev.Epoch + 1,
		Explicit:  true,
		UpdatedAt: time.Now().UnixMilli(),
	}
	s.sessionControls[sessionID] = next
	s.mu.Unlock()

	if s.env.CancelSessionApprovals != nil {
		s.env.CancelSessionApprovals(sessionID, "taken over by user")
	}
	if s.env.OnSessionControl != nil {
		s.env.OnSessionControl(next)
	}
	return next
}

// RemoveSessionControl drops tracking state when a session closes.
func (s *Server) RemoveSessionControl(sessionID string) {
	s.mu.Lock()
	if s.sessionControls != nil {
		delete(s.sessionControls, sessionID)
	}
	s.mu.Unlock()
	if s.env.CancelSessionApprovals != nil {
		s.env.CancelSessionApprovals(sessionID, "session closed")
	}
}

// checkSessionAccess enforces read/write permission for sessionID and returns
// the session's current control Epoch to be re-verified after approval.
func (s *Server) checkSessionAccess(sessionID, required, client string) (uint64, error) {
	s.mu.Lock()
	if s.sessionControls == nil {
		s.sessionControls = make(map[string]SessionControlState)
	}
	st, exists := s.sessionControls[sessionID]
	if exists && st.Explicit {
		s.mu.Unlock()
		if st.Mode == SessionAccessNone {
			return 0, fmt.Errorf("session %s is controlled by the user (re-attach with uniterm_attach_session)", sessionID)
		}
		if required == SessionAccessWrite && st.Mode != SessionAccessWrite {
			return 0, fmt.Errorf("session %s is in read-only mode (write access not granted)", sessionID)
		}
		return st.Epoch, nil
	}

	if s.env.RequireAttach != nil && s.env.RequireAttach() {
		s.mu.Unlock()
		return 0, fmt.Errorf("session %s is not attached (call uniterm_attach_session with access=%q first)", sessionID, required)
	}

	// Implicit foreground activity: record the active agent so the terminal UI
	// displays the "External Agent Operating" banner and Takeover button.
	newMode := required
	if exists && st.Mode == SessionAccessWrite {
		newMode = SessionAccessWrite
	}
	changed := !exists || st.Mode != newMode || (client != "" && st.Client != client)
	if changed {
		st = SessionControlState{
			SessionID: sessionID,
			Mode:      newMode,
			Client:    client,
			Epoch:     st.Epoch,
			Explicit:  false,
			UpdatedAt: time.Now().UnixMilli(),
		}
		s.sessionControls[sessionID] = st
	}
	epoch := st.Epoch
	s.mu.Unlock()

	if changed && s.env.OnSessionControl != nil {
		s.env.OnSessionControl(st)
	}
	return epoch, nil
}

// verifySessionEpoch checks that no user takeover or permission downgrade
// occurred between capturing expectedEpoch (before approval) and executing
// the operation.
func (s *Server) verifySessionEpoch(sessionID string, expectedEpoch uint64, required string) error {
	s.mu.Lock()
	st, exists := s.sessionControls[sessionID]
	s.mu.Unlock()
	if !exists {
		if expectedEpoch != 0 {
			return fmt.Errorf("operation invalidated: session %s control changed", sessionID)
		}
		return nil
	}
	if st.Epoch != expectedEpoch {
		return fmt.Errorf("operation invalidated: session %s was taken over or control changed", sessionID)
	}
	if st.Explicit {
		if st.Mode == SessionAccessNone {
			return fmt.Errorf("operation invalidated: session %s was taken over by the user", sessionID)
		}
		if required == SessionAccessWrite && st.Mode != SessionAccessWrite {
			return fmt.Errorf("operation invalidated: session %s is now read-only", sessionID)
		}
	}
	return nil
}
