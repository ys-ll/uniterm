package importer

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/ys-ll/uniterm/backend/session"
)

// FormatNyaTerm imports a NyaTerm backup (.nya, "Export" in NyaTerm).
//
// Layout, from NyaTerm's portable_snapshot / portable_codec sources:
//
//	envelope: "NYASNAP\0" v2 alg=1 (Argon2id m=19MiB t=2 p=1) salt[16] nonce[12] | AES-256-GCM(aad=header)
//	payload:  zip{manifest.json, snapshot.redb}  (or the bare redb)
//	redb:     table entity_docs (v3) or json_docs/text_docs (v2), &str → JSON
//	secrets:  base64(nonce|AES-GCM) under a 32-byte master key; the export's
//	          master_key_token wraps that key with SHA-256("nyaterm-key-wrap-v1:"+export password)
const FormatNyaTerm = "nyaterm"

var (
	nyaMagic          = []byte("NYASNAP\x00")
	nyaLegacyPrefixes = []string{"nyaterm-cloud-snapshot-v1:", "dragonfly-cloud-snapshot-v1:"}
	nyaWrapPrefixes   = []string{"nyaterm-key-wrap-v1:", "dragonfly-key-wrap-v1:"}
)

const (
	nyaHeaderBytes  = 50
	nyaArgonMemKiB  = 19 * 1024
	nyaArgonTime    = 2
	nyaArgonLanes   = 1
	nyaMaxPayload   = 50 << 20
	nyaWrongPassMsg = "cannot open the NyaTerm export: wrong export password, or the file is damaged"
)

type nyaGroup struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parent_id"`
}

type nyaAuth struct {
	Mode           string  `json:"mode"`
	PasswordID     *string `json:"password_id"`
	AccountID      *string `json:"account_id"`
	PasswordSource *string `json:"password_source"`
	UsernameSource *string `json:"username_source"`
	Password       *string `json:"password"`
	KeyID          *string `json:"key_id"`
	HasPassword    bool    `json:"has_password"`
}

type nyaConn struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Host      string   `json:"host"`
	Port      int      `json:"port"`
	Username  string   `json:"username"`
	Domain    string   `json:"domain"`
	ShellPath string   `json:"shell_path"`
	ShellArgs string   `json:"shell_args"`
	PortName  string   `json:"port_name"`
	BaudRate  int      `json:"baud_rate"`
	GroupID   *string  `json:"group_id"`
	Auth      *nyaAuth `json:"auth"`
}

type nyaSecretEntry struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Username    string  `json:"username"`
	Password    *string `json:"password"`
	Key         *string `json:"key"`
	Passphrase  *string `json:"passphrase"`
	KeyFilePath *string `json:"key_file_path"`
	HasPassword bool    `json:"has_password"`
	HasKeyData  bool    `json:"has_key_data"`
}

func parseNyaTerm(data []byte, opts ParseOptions) (*ImportResult, error) {
	payload, err := nyaOpenEnvelope(data, opts.Password)
	if err != nil {
		return nil, err
	}
	entities, err := nyaEntities(payload)
	if err != nil {
		return nil, err
	}

	res := &ImportResult{}
	var sessions struct {
		Groups      []nyaGroup `json:"groups"`
		Connections []nyaConn  `json:"connections"`
		Sessions    []nyaConn  `json:"sessions"`
	}
	if raw := entities["sessions"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &sessions); err != nil {
			return nil, fmt.Errorf("NyaTerm sessions: %w", err)
		}
	}
	conns := append(sessions.Connections, sessions.Sessions...)

	masterKey := nyaMasterKey(entities["master_key_token"], opts.Password)
	secret := func(v *string) (string, bool) {
		if v == nil || *v == "" {
			return "", true
		}
		if masterKey == nil {
			return "", false
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(*v))
		if err != nil {
			return "", false
		}
		plain, err := nyaGCMOpen(masterKey, raw)
		if err != nil {
			return "", false
		}
		return string(plain), true
	}
	passwords := nyaSecretTable(entities["passwords"], "passwords")
	accounts := nyaSecretTable(entities["credentials"], "credentials")
	keys := nyaSecretTable(entities["keys"], "keys")

	// Group paths: walk parent_id chains (cycle-safe) into name paths.
	byID := map[string]nyaGroup{}
	for _, g := range sessions.Groups {
		byID[g.ID] = g
	}
	groupPath := func(id *string) []string {
		var path []string
		seen := map[string]bool{}
		for id != nil && *id != "" && !seen[*id] {
			seen[*id] = true
			g, ok := byID[*id]
			if !ok {
				break
			}
			path = append([]string{g.Name}, path...)
			id = g.ParentID
		}
		return path
	}
	pathMap := map[string]string{}

	lost := 0
	for _, nc := range conns {
		conn := session.ConnectionConfig{ID: newConnectionID(), Name: nc.Name, Host: nc.Host, Port: nc.Port, User: nc.Username}
		switch nc.Type {
		case "ssh":
			conn.Type = "ssh"
		case "telnet":
			conn.Type = "telnet"
		case "rdp":
			conn.Type = "rdp"
			conn.RdpDomain = nc.Domain
		case "vnc":
			conn.Type = "vnc"
		case "ftp":
			conn.Type = "ftp"
		case "serial":
			conn.Type, conn.Host, conn.Port, conn.User = "serial", "", 0, ""
			conn.SerialPort = nc.PortName
			conn.SerialBaudRate = nc.BaudRate
			if conn.SerialBaudRate <= 0 {
				conn.SerialBaudRate = 115200
			}
		case "local_terminal":
			conn.Type, conn.Host, conn.Port, conn.User = "local", "", 0, ""
			conn.ShellPath, conn.ShellArgs = nc.ShellPath, nc.ShellArgs
		default:
			res.Warnings = append(res.Warnings, fmt.Sprintf("skipped NyaTerm %s connection %q (not supported by uniTerm)", nc.Type, nc.Name))
			continue
		}
		if conn.Name == "" {
			conn.Name = conn.Host
		}
		if conn.Port <= 0 || conn.Port > 65535 {
			conn.Port = defaultPort(conn.Type)
		}

		if a := nc.Auth; a != nil && conn.Type != "serial" && conn.Type != "local" {
			ok := true
			conn.AuthType = "password"
			usedAccount := false
			if a.AccountID != nil && (a.PasswordSource == nil || *a.PasswordSource != "connection") {
				if acc, found := accounts[*a.AccountID]; found {
					usedAccount = true
					var pw string
					pw, ok = secret(acc.Password)
					conn.Password = pw
					if acc.Username != "" && (a.UsernameSource == nil || *a.UsernameSource == "account") {
						conn.User = acc.Username
					}
				}
			}
			if !usedAccount {
				if a.Password != nil && *a.Password != "" {
					conn.Password, ok = secret(a.Password)
				} else if a.PasswordID != nil {
					if p, found := passwords[*a.PasswordID]; found {
						conn.Password, ok = secret(p.Password)
						if conn.User == "" {
							conn.User = p.Username
						}
					}
				}
			}
			switch a.Mode {
			case "agent":
				conn.AuthType, conn.Password = "agent", ""
			case "key", "public_key", "publickey":
				conn.AuthType = "key"
				if a.KeyID != nil {
					if k, found := keys[*a.KeyID]; found {
						if k.Key != nil && *k.Key != "" {
							text, kok := secret(k.Key)
							ok = ok && kok
							if kok {
								conn.AuthType, conn.KeyContent = "keyText", text
							}
						} else if k.KeyFilePath != nil {
							conn.KeyPath = *k.KeyFilePath
						}
						// uniTerm reads the key passphrase from Password.
						pass, pok := secret(k.Passphrase)
						ok = ok && pok
						conn.Password = pass
					}
				}
			}
			if !ok {
				lost++
			}
		}
		if conn.Type == "ssh" && conn.User == "" {
			conn.User = "root"
		}
		if gid := ensureGroupPath(groupPath(nc.GroupID), pathMap, &res.Groups, newGroupID); gid != nil {
			conn.GroupId = gid
		}
		res.Connections = append(res.Connections, conn)
	}
	if lost > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d NyaTerm connection(s) imported without their saved password or key (could not decrypt)", lost))
	}
	return res, nil
}

// nyaOpenEnvelope decrypts a .nya export. Unencrypted payloads (a bare zip or
// redb) are returned as-is.
func nyaOpenEnvelope(data []byte, password string) ([]byte, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, redbMagic) {
		return data, nil
	}
	pw := strings.TrimSpace(password) // NyaTerm trims the export password
	if pw == "" {
		return nil, errors.New("this NyaTerm export is encrypted: enter the password you exported it with")
	}
	if bytes.HasPrefix(data, nyaMagic) {
		if len(data) < nyaHeaderBytes+16 {
			return nil, errors.New(nyaWrongPassMsg)
		}
		le := binary.LittleEndian
		if data[8] != 2 || data[9] != 1 ||
			le.Uint32(data[10:14]) != nyaArgonMemKiB || le.Uint32(data[14:18]) != nyaArgonTime || le.Uint32(data[18:22]) != nyaArgonLanes {
			return nil, errors.New("this NyaTerm export uses a newer encryption format that uniTerm cannot read yet")
		}
		key := argon2.IDKey([]byte(pw), data[22:38], nyaArgonTime, nyaArgonMemKiB, nyaArgonLanes, 32)
		block, _ := aes.NewCipher(key)
		gcm, _ := cipher.NewGCM(block)
		plain, err := gcm.Open(nil, data[38:50], data[nyaHeaderBytes:], data[:nyaHeaderBytes])
		if err != nil {
			return nil, errors.New(nyaWrongPassMsg)
		}
		return plain, nil
	}
	for _, prefix := range nyaLegacyPrefixes {
		key := sha256.Sum256([]byte(prefix + pw))
		if plain, err := nyaGCMOpen(key[:], data); err == nil {
			return plain, nil
		}
	}
	return nil, errors.New(nyaWrongPassMsg)
}

// nyaEntities unpacks the payload and returns entity name → JSON text.
func nyaEntities(payload []byte) (map[string]string, error) {
	if bytes.HasPrefix(payload, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
		if err != nil {
			return nil, fmt.Errorf("NyaTerm export: %w", err)
		}
		f, err := zr.Open("snapshot.redb")
		if err != nil {
			return nil, fmt.Errorf("NyaTerm export: %w", err)
		}
		inner, err := io.ReadAll(io.LimitReader(f, nyaMaxPayload+1))
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("NyaTerm export: %w", err)
		}
		if len(inner) > nyaMaxPayload {
			return nil, errors.New("NyaTerm export is too large")
		}
		payload = inner
	}
	tables, err := redbReadStrTables(payload, "entity_docs", "json_docs", "text_docs")
	if err != nil {
		return nil, fmt.Errorf("NyaTerm export: %w", err)
	}
	if docs, ok := tables["entity_docs"]; ok && len(docs) > 0 {
		return docs, nil
	}
	// Schema v2: per-document JSON; a few lists were bare arrays.
	json2, text2 := tables["json_docs"], tables["text_docs"]
	out := map[string]string{"sessions": json2["sessions"]}
	for _, d := range [][2]string{{"keys", "keys"}, {"passwords", "passwords"}, {"credentials", "credentials"}} {
		raw := strings.TrimSpace(json2[d[0]])
		if strings.HasPrefix(raw, "[") {
			raw = `{"` + d[1] + `":` + raw + `}`
		}
		out[d[0]] = raw
	}
	if tok, ok := text2["master.key"]; ok {
		b, _ := json.Marshal(tok)
		out["master_key_token"] = string(b)
	}
	if out["sessions"] == "" {
		return nil, errors.New("NyaTerm export contains no sessions")
	}
	return out, nil
}

// nyaMasterKey unwraps the export's master key with the export password, or
// returns nil when there is none / it does not unwrap.
func nyaMasterKey(tokenJSON, password string) []byte {
	var token *string
	if json.Unmarshal([]byte(tokenJSON), &token) != nil || token == nil || *token == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(*token))
	if err != nil {
		return nil
	}
	for _, pw := range []string{password, strings.TrimSpace(password)} {
		for _, prefix := range nyaWrapPrefixes {
			wrap := sha256.Sum256([]byte(prefix + pw))
			if key, err := nyaGCMOpen(wrap[:], raw); err == nil && len(key) == 32 {
				return key
			}
		}
	}
	return nil
}

// nyaGCMOpen decrypts nonce(12) | ciphertext+tag with AES-256-GCM.
func nyaGCMOpen(key, raw []byte) ([]byte, error) {
	if len(raw) < 12+16 {
		return nil, errors.New("ciphertext too short")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, raw[:12], raw[12:], nil)
}

// nyaSecretTable parses {"<field>": [...]} (or a bare array) into id → entry.
func nyaSecretTable(raw, field string) map[string]nyaSecretEntry {
	out := map[string]nyaSecretEntry{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	var list []nyaSecretEntry
	if strings.HasPrefix(raw, "[") {
		_ = json.Unmarshal([]byte(raw), &list)
	} else {
		var wrapped map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &wrapped) == nil {
			_ = json.Unmarshal(wrapped[field], &list)
		}
	}
	for _, e := range list {
		out[e.ID] = e
	}
	return out
}
