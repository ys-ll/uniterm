package session

import (
	"fmt"
	"strings"
)

const JumpChainPrefix = "jumpchain-"

// SSHIndex exposes a chain's exit under its stable ID. Intermediate hops
// exist only in this snapshot, never as user-visible saved connections.
func (data ConnectionStoreData) SSHIndex() map[string]ConnectionConfig {
	index := make(map[string]ConnectionConfig, len(data.Connections))
	for _, c := range data.Connections {
		index[c.ID] = c
	}
	for _, chain := range data.JumpChains {
		previous := ""
		for i, hop := range chain.Hops {
			id := chain.ID
			if i+1 < len(chain.Hops) {
				id = fmt.Sprintf("%s/%d", chain.ID, i)
			}
			hop.ID, hop.Type, hop.TunnelSSHConnID = id, "ssh", previous
			index[id] = hop
			previous = id
		}
	}
	return index
}

func (data ConnectionStoreData) ValidateJumpChains() error {
	seen := map[string]bool{}
	for _, chain := range data.JumpChains {
		if !strings.HasPrefix(chain.ID, JumpChainPrefix) || strings.Contains(chain.ID, "/") || seen[chain.ID] || strings.TrimSpace(chain.Name) == "" || len(chain.Hops) == 0 {
			return fmt.Errorf("invalid SSH jump chain %q", chain.Name)
		}
		seen[chain.ID] = true
		for i, h := range chain.Hops {
			if strings.TrimSpace(h.Host) == "" || h.Port < 1 || h.Port > 65535 || h.Type != "ssh" || h.TunnelSSHConnID != "" || h.TunnelSSHPassword != "" {
				return fmt.Errorf("invalid SSH jump chain %q hop %d", chain.Name, i+1)
			}
			if err := ValidateTOTPConfig(h); err != nil {
				return err
			}
		}
	}
	for _, c := range data.Connections {
		if strings.HasPrefix(c.ID, JumpChainPrefix) {
			return fmt.Errorf("reserved SSH jump chain ID %q", c.ID)
		}
		if strings.HasPrefix(c.TunnelSSHConnID, JumpChainPrefix) && !seen[c.TunnelSSHConnID] {
			return fmt.Errorf("missing SSH jump chain for %q", c.Name)
		}
	}
	return nil
}
