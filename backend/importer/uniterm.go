package importer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

const unitermFormat = "uniterm"

type utmKDF struct {
	Algo       string `json:"algo"`
	Iterations int    `json:"iterations"`
	Salt       string `json:"salt"`
}

type utmFile struct {
	Format    string  `json:"format"`
	Version   int     `json:"version"`
	Encrypted bool    `json:"encrypted"`
	KDF       *utmKDF `json:"kdf,omitempty"`
	session.ConnectionStoreData
	Proxies    *session.ProxyStoreData    `json:"proxies,omitempty"`
	Identities *session.IdentityStoreData `json:"identities,omitempty"`
	Tunnels    *session.TunnelStoreData   `json:"tunnels,omitempty"`
	// QuickCommands rides along as plaintext JSON by design: they are shell
	// snippets the user typed, not credentials, and a backup should be
	// auditable. nil means the source .utm predates this field, so importing
	// such a file leaves the local quick commands untouched.
	QuickCommands *store.QuickCommandData `json:"quickCommands,omitempty"`
}

// ExportUniterm serializes the connection store to .utm JSON. data must
// already be plaintext — the store decrypts in-place ciphertext on Load, and
// a value still carrying the enc:v1: prefix would make the export depend on
// the source machine's credential store, so it aborts the export instead of
// riding along. Every manifest-declared secret field (the same list saving
// uses — password and key content) is encrypted with the export password via
// a fresh PBKDF2-derived key; the export password is required.
func ExportUniterm(data session.ConnectionStoreData, password string) ([]byte, error) {
	return ExportUnitermWithQuickCommands(data, password, nil)
}

// ExportUnitermWithQuickCommands includes the user's saved quick commands
// alongside the connections. quickCommands may be nil (legacy exports that
// predate the field); commands are written as plaintext JSON — unlike the
// connection secrets, they carry no machine-bound credential material.
func ExportUnitermWithQuickCommands(data session.ConnectionStoreData, password string, quickCommands *store.QuickCommandData) ([]byte, error) {
	return ExportArchive(data, password, quickCommands, nil, nil, nil)
}

// ExportArchive preserves identity references when the vault is included.
func ExportArchive(data session.ConnectionStoreData, password string, quickCommands *store.QuickCommandData, identities *session.IdentityStoreData, tunnels *session.TunnelStoreData, proxies *session.ProxyStoreData) ([]byte, error) {
	if password == "" {
		return nil, errors.New("export password required")
	}
	raw, err := json.Marshal([]any{data, identities, tunnels, proxies})
	if err != nil {
		return nil, err
	}
	if bytes.Contains(raw, []byte(credentials.Prefix)) {
		return nil, errors.New("connection data still carries in-place encrypted fields")
	}

	salt, err := newSalt()
	if err != nil {
		return nil, err
	}
	f := utmFile{
		Format:              unitermFormat,
		Version:             1,
		Encrypted:           true,
		KDF:                 &utmKDF{Algo: kdfAlgo, Iterations: kdfIterations, Salt: encodeSalt(salt)},
		ConnectionStoreData: data,
		QuickCommands:       quickCommands,
		Identities:          identities,
		Tunnels:             tunnels,
		Proxies:             proxies,
	}
	ps := exportCipher{pass: password, salt: salt}
	if err := store.EncryptSecretFields(connectionsManifestFile, &f.ConnectionStoreData, ps); err != nil {
		return nil, err
	}
	if f.Proxies != nil {
		if err := store.EncryptSecretFields("proxies.json", f.Proxies, ps); err != nil {
			return nil, err
		}
	}
	if f.Identities != nil {
		if err := store.EncryptSecretFields("identities.json", f.Identities, ps); err != nil {
			return nil, err
		}
	}
	if f.Tunnels != nil {
		if err := store.EncryptSecretFields("tunnels.json", f.Tunnels, ps); err != nil {
			return nil, err
		}
	}
	return json.MarshalIndent(f, "", "  ")
}

// connectionsManifestFile keys the store's secret-field manifest for the
// connection store; the export protects exactly the fields saving protects.
const connectionsManifestFile = "connections.json"

// exportCipher adapts the .utm export crypto (PBKDF2-derived key, salt fixed
// per file) to the store's PasswordStore, so the manifest walk encrypts the
// export's secret fields with the export password.
type exportCipher struct {
	pass string
	salt []byte
}

func (c exportCipher) Encrypt(plaintext string) (string, error) {
	return encryptField(plaintext, c.pass, c.salt)
}

func (c exportCipher) Decrypt(encoded string) (string, error) {
	return decryptField(encoded, c.pass, c.salt)
}

func (c exportCipher) Unlocked() bool { return true }

// MaterializeForExport resolves every identity-referencing connection into a
// plain credential connection, so an export is self-contained: no authType
// "identity" survives and nothing references the source machine's identity
// store. A dangling reference — the identity was deleted after the connection
// referenced it — degrades to a connection without credentials, keeping the
// username already on the connection (it never came from the identity).
func MaterializeForExport(data session.ConnectionStoreData, resolve session.IdentityResolver) (session.ConnectionStoreData, error) {
	return materializeForExport(data, resolve, nil)
}

func materializeForExport(data session.ConnectionStoreData, resolve session.IdentityResolver, retained map[string]bool) (session.ConnectionStoreData, error) {
	lists := [][]session.ConnectionConfig{data.Connections}
	for _, chain := range data.JumpChains {
		lists = append(lists, chain.Hops)
	}
	for _, list := range lists {
		for i := range list {
			c := &list[i]
			if c.AuthType != "identity" || retained[c.IdentityId] {
				continue
			}
			id, ok := resolve(c.IdentityId)
			if !ok {
				c.AuthType = "password"
				c.IdentityId = ""
				continue
			}
			mc, err := session.MaterializeIdentity(*c, func(string) (session.Identity, bool) { return id, true })
			if err != nil {
				return session.ConnectionStoreData{}, fmt.Errorf("connection %s: %w", c.ID, err)
			}
			// Runtime materialization keeps the reference; the export must not —
			// the credential now travels inside the connection itself.
			mc.IdentityId = ""
			*c = mc
		}
	}
	return data, nil
}

// parseUniterm decodes a .utm file into an ImportResult with freshly generated ids.
func parseUniterm(data []byte, opts ParseOptions) (*ImportResult, error) {
	var f utmFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse uniterm json: %w", err)
	}
	if f.Format != unitermFormat {
		return nil, fmt.Errorf("not a uniterm file (format=%q)", f.Format)
	}
	if f.Encrypted {
		if opts.Password == "" {
			return nil, fmt.Errorf("file is password-protected; provide the import password")
		}
		if f.KDF == nil {
			return nil, fmt.Errorf("missing kdf block")
		}
		salt, err := decodeSalt(f.KDF.Salt)
		if err != nil {
			return nil, fmt.Errorf("decode salt: %w", err)
		}
		// The manifest walk decrypts every secret field the export
		// encrypted (password and key content); a failure means the import
		// password is wrong.
		ps := exportCipher{pass: opts.Password, salt: salt}
		if _, err := store.DecryptSecretFields(connectionsManifestFile, &f.ConnectionStoreData, ps); err != nil {
			return nil, fmt.Errorf("wrong import password")
		}
		if f.Identities != nil {
			if _, err := store.DecryptSecretFields("identities.json", f.Identities, ps); err != nil {
				return nil, fmt.Errorf("wrong import password")
			}
		}
		if f.Proxies != nil {
			if _, err := store.DecryptSecretFields("proxies.json", f.Proxies, ps); err != nil {
				return nil, fmt.Errorf("wrong import password")
			}
		}
		if f.Tunnels != nil {
			if _, err := store.DecryptSecretFields("tunnels.json", f.Tunnels, ps); err != nil {
				return nil, fmt.Errorf("wrong import password")
			}
		}
	}

	// Remap group ids, then connection ids + groupId references.
	groupIDMap := map[string]string{}
	groups := make([]session.ConnectionGroup, len(f.Groups))
	for i, g := range f.Groups {
		newID := newGroupID()
		groupIDMap[g.ID] = newID
		g.ID = newID
		groups[i] = g
	}
	for i := range groups {
		if groups[i].ParentId != nil {
			if nid, ok := groupIDMap[*groups[i].ParentId]; ok {
				groups[i].ParentId = &nid
			}
		}
	}
	identityIDs := map[string]string{}
	if f.Identities != nil {
		for i := range f.Identities.Identities {
			id := &f.Identities.Identities[i]
			id.ID = remapID(identityIDs, id.ID, "identity")
		}
	}
	// Allocate all IDs first: a jump host may follow its dependent.
	proxyIDs := map[string]string{}
	if f.Proxies != nil {
		for i := range f.Proxies.Proxies {
			p := &f.Proxies.Proxies[i]
			p.ID = remapID(proxyIDs, p.ID, "px")
		}
	}
	connIDs := map[string]string{}
	for i := range f.JumpChains {
		chain := &f.JumpChains[i]
		chain.ID = remapID(connIDs, chain.ID, "jumpchain")
		for j := range chain.Hops {
			h := &chain.Hops[j]
			h.IdentityId = identityIDs[h.IdentityId]
			if h.AuthType == "identity" && h.IdentityId == "" {
				return nil, fmt.Errorf("missing identity for SSH jump chain %s", chain.Name)
			}
		}
	}
	for i := range f.Connections {
		c := &f.Connections[i]
		c.ID = remapID(connIDs, c.ID, "conn")
	}
	connections := make([]session.ConnectionConfig, len(f.Connections))
	for i, c := range f.Connections {
		if id, ok := proxyIDs[c.ProxyId]; ok && c.ProxyId != "system" {
			c.ProxyId = id
		}
		if strings.HasPrefix(c.TunnelSSHConnID, session.JumpChainPrefix) && connIDs[c.TunnelSSHConnID] == "" {
			return nil, fmt.Errorf("missing SSH jump chain for %s", c.Name)
		}
		c.TunnelSSHConnID = connIDs[c.TunnelSSHConnID]
		c.ContainerSSHConnID = connIDs[c.ContainerSSHConnID]
		for j := range c.WorkspaceMembers {
			member := &c.WorkspaceMembers[j]
			member.ConnectionID = connIDs[member.ConnectionID]
		}
		c.IdentityId = identityIDs[c.IdentityId]
		if c.AuthType == "identity" && c.IdentityId == "" {
			c.AuthType = "password"
		}
		if c.GroupId != nil {
			if nid, ok := groupIDMap[*c.GroupId]; ok {
				c.GroupId = &nid
			}
		}
		connections[i] = c
	}

	if f.Tunnels != nil {
		groupIDs := map[string]string{}
		for i := range f.Tunnels.Groups {
			g := &f.Tunnels.Groups[i]
			g.ID = remapID(groupIDs, g.ID, "tg")
		}
		for i := range f.Tunnels.Tunnels {
			t := &f.Tunnels.Tunnels[i]
			t.ID = newID("tunnel")
			t.GroupID = groupIDs[t.GroupID]
			t.SSHConnID = connIDs[t.SSHConnID]
		}
	}

	// Quick commands use their own id space, separate from connection groups.
	// Regenerate their ids and rewrite groupId the same way, so an import can
	// never collide with commands already on this machine.
	var quickCommands *store.QuickCommandData
	if f.QuickCommands != nil {
		qc := *f.QuickCommands
		if qc.Version == 0 {
			qc.Version = 1
		}
		qcGroupMap := map[string]string{}
		qcGroups := make([]store.QuickCommandGroup, len(qc.Groups))
		for i, g := range qc.Groups {
			newID := newID("qcg")
			qcGroupMap[g.ID] = newID
			g.ID = newID
			qcGroups[i] = g
		}
		qcCommands := make([]store.QuickCommand, len(qc.Commands))
		for i, c := range qc.Commands {
			c.ID = newID("qcc")
			if nid, ok := qcGroupMap[c.GroupID]; ok {
				c.GroupID = nid
			}
			qcCommands[i] = c
		}
		qc.Groups = qcGroups
		qc.Commands = qcCommands
		quickCommands = &qc
	}

	return &ImportResult{JumpChains: f.JumpChains, Proxies: f.Proxies, Identities: f.Identities, Tunnels: f.Tunnels, Groups: groups, Connections: connections, QuickCommands: quickCommands}, nil
}

func remapID(ids map[string]string, old, prefix string) string {
	id := newID(prefix)
	if old != "" {
		ids[old] = id
	}
	return id
}
