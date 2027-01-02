package importer

import (
	"fmt"

	"github.com/ys-ll/uniterm/backend/session"
)

// SelectConnections uses an explicit allowlist. Group selections arrive expanded
// so a newly added sibling cannot silently enter a previously reviewed export.
func SelectConnections(data session.ConnectionStoreData, ids, groups []string, tunnels *session.TunnelStoreData) (session.ConnectionStoreData, error) {
	var out session.ConnectionStoreData
	selected := idSet(ids)
	chains := map[string]bool{}
	for _, chain := range data.JumpChains {
		chains[chain.ID] = true
	}
	out.JumpChains = data.JumpChains
	parents := make(map[string]*string, len(data.Groups))
	for _, g := range data.Groups {
		parents[g.ID] = g.ParentId
	}
	keep := map[string]bool{}
	addPath := func(id string) {
		for id != "" && !keep[id] {
			keep[id] = true
			parent := parents[id]
			if parent == nil {
				break
			}
			id = *parent
		}
	}
	for _, id := range groups {
		if _, ok := parents[id]; !ok {
			return out, fmt.Errorf("selected group no longer exists: %s", id)
		}
		addPath(id)
	}
	for _, c := range data.Connections {
		if !selected[c.ID] {
			continue
		}
		for _, ref := range []string{c.TunnelSSHConnID, c.ContainerSSHConnID} {
			if ref != "" && !selected[ref] && !chains[ref] {
				return out, fmt.Errorf("missing SSH connection for %s", c.Name)
			}
		}
		for _, member := range c.WorkspaceMembers {
			if member.ConnectionID != "" && !selected[member.ConnectionID] {
				return out, fmt.Errorf("missing workspace connection for %s", c.Name)
			}
		}
		if c.GroupId != nil {
			addPath(*c.GroupId)
		}
		out.Connections = append(out.Connections, c)
	}
	if len(out.Connections) != len(selected) {
		return out, fmt.Errorf("selected connections changed, reopen export")
	}
	if tunnels != nil {
		for _, t := range tunnels.Tunnels {
			if t.SSHConnID != "" && !selected[t.SSHConnID] {
				return out, fmt.Errorf("missing SSH connection for tunnel %s", t.Name)
			}
		}
	}
	for _, g := range data.Groups {
		if keep[g.ID] {
			out.Groups = append(out.Groups, g)
		}
	}
	return out, nil
}

func idSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func SelectTunnels(source session.TunnelStoreData, ids, groups []string) (*session.TunnelStoreData, error) {
	selected, keep := idSet(ids), idSet(groups)
	out := &session.TunnelStoreData{Version: source.Version}
	for _, t := range source.Tunnels {
		if !selected[t.ID] {
			continue
		}
		out.Tunnels = append(out.Tunnels, t)
		if t.GroupID != "" {
			keep[t.GroupID] = true
		}
	}
	for _, g := range source.Groups {
		if keep[g.ID] {
			out.Groups = append(out.Groups, g)
		}
	}
	if len(out.Tunnels) != len(selected) || len(out.Groups) != len(keep) {
		return nil, fmt.Errorf("selected tunnels or groups changed, reopen export")
	}
	return out, nil
}

// SelectIdentities keeps references to selected identities and embeds the
// credentials of other referenced identities in their connections.
func SelectIdentities(data session.ConnectionStoreData, source session.IdentityStoreData, ids []string) (session.ConnectionStoreData, *session.IdentityStoreData, error) {
	selected := idSet(ids)
	index := make(map[string]session.Identity, len(source.Identities))
	var out session.IdentityStoreData
	for _, id := range source.Identities {
		index[id.ID] = id
		if selected[id.ID] {
			out.Identities = append(out.Identities, id)
		}
	}
	if len(out.Identities) != len(selected) {
		return data, nil, fmt.Errorf("selected identities changed, reopen export")
	}
	resolve := func(key string) (session.Identity, bool) {
		id, ok := index[key]
		return id, ok
	}
	data, err := materializeForExport(data, resolve, selected)
	if len(selected) == 0 {
		return data, nil, err
	}
	return data, &out, err
}

// SelectNetwork limits exported credentials to explicitly checked resources.
func SelectNetwork(data session.ConnectionStoreData, source session.ProxyStoreData, chainIDs, proxyIDs []string) (session.ConnectionStoreData, *session.ProxyStoreData, error) {
	chains, proxies := idSet(chainIDs), idSet(proxyIDs)
	var selected []session.JumpChain
	for _, chain := range data.JumpChains {
		if chains[chain.ID] {
			selected = append(selected, chain)
		}
	}
	data.JumpChains = selected
	out := &session.ProxyStoreData{}
	for _, p := range source.Proxies {
		if proxies[p.ID] {
			out.Proxies = append(out.Proxies, p)
		}
	}
	if len(selected) != len(chains) || len(out.Proxies) != len(proxies) {
		return data, nil, fmt.Errorf("network selection changed, reopen export")
	}
	if len(proxies) == 0 {
		out = nil
	}
	return data, out, nil
}
