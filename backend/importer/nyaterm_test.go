package importer

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

// --- test-side writers mirroring NyaTerm / redb formats ---------------------

const testPageSize = 4096

func pageNum(index, region, order uint64) uint64 { return index | region<<20 | order<<59 }

func leafPage(keys, values []string) []byte {
	p := make([]byte, testPageSize)
	n := len(keys)
	p[0] = redbLeafPage
	binary.LittleEndian.PutUint16(p[2:], uint16(n))
	off := 4 + 8*n
	for i, k := range keys {
		copy(p[off:], k)
		off += len(k)
		binary.LittleEndian.PutUint32(p[4+4*i:], uint32(off))
	}
	for i, v := range values {
		copy(p[off:], v)
		off += len(v)
		binary.LittleEndian.PutUint32(p[4+4*n+4*i:], uint32(off))
	}
	return p
}

func branchPage(children []uint64, routing []string) []byte {
	p := make([]byte, testPageSize)
	p[0] = redbBranchPage
	binary.LittleEndian.PutUint16(p[2:], uint16(len(routing)))
	off := 8 + 16*len(children)
	for _, c := range children {
		binary.LittleEndian.PutUint64(p[off:], c)
		off += 8
	}
	endsAt := off
	off += 4 * len(routing)
	for i, k := range routing {
		copy(p[off:], k)
		off += len(k)
		binary.LittleEndian.PutUint32(p[endsAt+4*i:], uint32(off))
	}
	return p
}

func tableDef(root uint64) string {
	d := make([]byte, 64)
	d[0] = 1 // normal table
	d[9] = 1 // root non-null
	binary.LittleEndian.PutUint64(d[10:], root)
	return string(d)
}

// buildRedb lays out: super header page, one region header page, then data pages.
func buildRedb(t *testing.T, primarySlot int, rows map[string]string) []byte {
	t.Helper()
	var keys []string
	for k := range rows {
		keys = append(keys, k)
	}
	// split rows across two leaves under a branch to exercise both page types
	sortStrings(keys)
	half := len(keys) / 2
	val := func(ks []string) []string {
		var vs []string
		for _, k := range ks {
			vs = append(vs, rows[k])
		}
		return vs
	}
	pages := [][]byte{
		leafPage([]string{"entity_docs", "snapshot_meta"}, []string{tableDef(pageNum(1, 0, 0)), tableDef(pageNum(4, 0, 0))}),
		branchPage([]uint64{pageNum(2, 0, 0), pageNum(3, 0, 0)}, []string{keys[half-1]}),
		leafPage(keys[:half], val(keys[:half])),
		leafPage(keys[half:], val(keys[half:])),
		leafPage([]string{"meta"}, []string{`{"schema_version":3}`}),
	}
	const headerPages, maxData = 1, 64
	out := make([]byte, testPageSize*(1+headerPages))
	copy(out, redbMagic)
	out[9] = byte(primarySlot)
	binary.LittleEndian.PutUint32(out[12:], testPageSize)
	binary.LittleEndian.PutUint32(out[16:], headerPages)
	binary.LittleEndian.PutUint32(out[20:], maxData)
	slot := redbSlotOffset + primarySlot*redbSlotSize
	out[slot] = 3
	out[slot+1] = 1
	binary.LittleEndian.PutUint64(out[slot+8:], pageNum(0, 0, 0))
	for _, p := range pages {
		out = append(out, p...)
	}
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func gcmSeal(t *testing.T, key, plain []byte) []byte {
	t.Helper()
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	return append(nonce, gcm.Seal(nil, nonce, plain, nil)...)
}

func nyaEnvelope(t *testing.T, password string, payload []byte) []byte {
	t.Helper()
	salt, nonce := make([]byte, 16), make([]byte, 12)
	_, _ = rand.Read(salt)
	_, _ = rand.Read(nonce)
	h := append([]byte{}, nyaMagic...)
	h = append(h, 2, 1)
	for _, v := range []uint32{nyaArgonMemKiB, nyaArgonTime, nyaArgonLanes} {
		h = binary.LittleEndian.AppendUint32(h, v)
	}
	h = append(h, salt...)
	h = append(h, nonce...)
	key := argon2.IDKey([]byte(password), salt, nyaArgonTime, nyaArgonMemKiB, nyaArgonLanes, 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return append(h, gcm.Seal(nil, nonce, payload, h)...)
}

func zipRedb(t *testing.T, redb []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write([]byte(`{"format":"nyaterm-portable-snapshot-zip","version":1,"payload":"snapshot.redb"}`))
	w, _ = zw.Create("snapshot.redb")
	_, _ = w.Write(redb)
	_ = zw.Close()
	return buf.Bytes()
}

// --- the test ---------------------------------------------------------------

func TestParseNyaTermExport(t *testing.T) {
	const exportPass = "export pass"
	master := make([]byte, 32)
	_, _ = rand.Read(master)
	wrap := sha256.Sum256([]byte("nyaterm-key-wrap-v1:" + exportPass))
	enc := func(s string) string { return base64.StdEncoding.EncodeToString(gcmSeal(t, master, []byte(s))) }
	tokenJSON, _ := json.Marshal(base64.StdEncoding.EncodeToString(gcmSeal(t, wrap[:], master)))

	sessions := map[string]any{
		"groups": []map[string]any{
			{"id": "g1", "name": "Prod"},
			{"id": "g2", "name": "DB", "parent_id": "g1"},
		},
		"connections": []map[string]any{
			{"id": "c1", "name": "web", "type": "ssh", "host": "10.0.0.1", "port": 2222, "username": "deploy",
				"group_id": "g2", "auth": map[string]any{"mode": "password", "password": enc("s3cret")}},
			{"id": "c2", "name": "acct", "type": "ssh", "host": "10.0.0.2", "port": 22, "username": "ignored",
				"auth": map[string]any{"mode": "password", "account_id": "a1"}},
			{"id": "c3", "name": "keyed", "type": "ssh", "host": "10.0.0.3", "username": "ops",
				"auth": map[string]any{"mode": "key", "key_id": "k1"}},
			{"id": "c4", "name": "win", "type": "rdp", "host": "10.0.0.4", "port": 3389, "username": "admin", "domain": "CORP"},
			{"id": "c5", "name": "phone", "type": "adb", "device": map[string]any{}},
			{"id": "c6", "name": "console", "type": "serial", "port_name": "COM3", "baud_rate": 9600},
			{"id": "c7", "name": "broken", "type": "ssh", "host": "10.0.0.7",
				"auth": map[string]any{"mode": "password", "password": "bm90LWEtcmVhbC1jaXBoZXJ0ZXh0LWF0LWFsbC0xMjM0NTY="}},
		},
	}
	sj, _ := json.Marshal(sessions)
	rows := map[string]string{
		"sessions":         string(sj),
		"credentials":      `{"credentials":[{"id":"a1","name":"shared","username":"svc","password":"` + enc("acct-pw") + `"}]}`,
		"keys":             `{"keys":[{"id":"k1","name":"ops key","key":"` + enc("-----BEGIN OPENSSH PRIVATE KEY-----") + `","passphrase":"` + enc("kp") + `"}]}`,
		"passwords":        `{"passwords":[]}`,
		"master_key_token": string(tokenJSON),
		"settings":         `{}`,
	}

	for _, primary := range []int{0, 1} {
		file := nyaEnvelope(t, exportPass, zipRedb(t, buildRedb(t, primary, rows)))
		path := filepath.Join(t.TempDir(), "backup.nya")
		if err := os.WriteFile(path, file, 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := Parse(FormatNyaTerm, path, ParseOptions{Password: "wrong"}); err == nil || !strings.Contains(err.Error(), "wrong export password") {
			t.Fatalf("wrong password: err = %v", err)
		}
		if _, err := Parse(FormatNyaTerm, path, ParseOptions{}); err == nil {
			t.Fatal("missing password should fail")
		}

		res, err := Parse(FormatNyaTerm, path, ParseOptions{Password: " " + exportPass + " "})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		by := map[string]int{}
		for i, c := range res.Connections {
			by[c.Name] = i
		}
		if len(res.Connections) != 6 {
			t.Fatalf("got %d connections, want 6 (adb skipped): %+v", len(res.Connections), res.Connections)
		}
		web := res.Connections[by["web"]]
		if web.Type != "ssh" || web.Host != "10.0.0.1" || web.Port != 2222 || web.User != "deploy" || web.Password != "s3cret" || web.AuthType != "password" {
			t.Errorf("web = %+v", web)
		}
		if web.GroupId == nil || groupPathFor(res.Groups, *web.GroupId) != "Prod/DB" {
			t.Errorf("web group path wrong: %+v / %+v", web.GroupId, res.Groups)
		}
		acct := res.Connections[by["acct"]]
		if acct.User != "svc" || acct.Password != "acct-pw" {
			t.Errorf("account auth = %q / %q", acct.User, acct.Password)
		}
		keyed := res.Connections[by["keyed"]]
		if keyed.AuthType != "keyText" || !strings.HasPrefix(keyed.KeyContent, "-----BEGIN") || keyed.Password != "kp" || keyed.Port != 22 {
			t.Errorf("keyed = %+v", keyed)
		}
		win := res.Connections[by["win"]]
		if win.Type != "rdp" || win.RdpDomain != "CORP" {
			t.Errorf("win = %+v", win)
		}
		serial := res.Connections[by["console"]]
		if serial.Type != "serial" || serial.SerialPort != "COM3" || serial.SerialBaudRate != 9600 {
			t.Errorf("serial = %+v", serial)
		}
		if res.Connections[by["broken"]].Password != "" {
			t.Error("undecryptable password must not be imported as text")
		}
		warn := strings.Join(res.Warnings, "\n")
		if !strings.Contains(warn, "adb") || !strings.Contains(warn, "1 NyaTerm connection(s) imported without") {
			t.Errorf("warnings = %q", warn)
		}
	}
}

func TestRedbRejectsGarbage(t *testing.T) {
	if _, err := redbReadStrTables([]byte("not a database at all")); err == nil {
		t.Fatal("expected error")
	}
	db := buildRedb(t, 0, map[string]string{"a": "1", "b": "2"})
	// Corrupt the data-tree root so it points past the end of the file.
	bad := append([]byte{}, db...)
	binary.LittleEndian.PutUint64(bad[redbSlotOffset+8:], pageNum(999, 0, 0))
	if _, err := redbReadStrTables(bad, "entity_docs"); err == nil {
		t.Fatal("expected out-of-range page error")
	}
}
