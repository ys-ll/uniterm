package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
)

type fakePasswordStore struct{ prefix string }

func (f fakePasswordStore) Encrypt(p string) (string, error) { return f.prefix + p, nil }
func (f fakePasswordStore) Decrypt(e string) (string, error) { return e[len(f.prefix):], nil }

// readFileString returns the raw contents of path as a string.
func readFileString(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}

func TestIdentityStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := NewIdentityStore(dir)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	ps := fakePasswordStore{prefix: "enc:v1:"}
	s.SetPasswordStore(ps)

	in := session.IdentityStoreData{Identities: []session.Identity{
		{ID: "i1", Name: "prod", Username: "root", AuthType: "password", Password: "pw"},
		{ID: "i2", Name: "git", Username: "git", AuthType: "key", KeyPath: "/k", Password: "pp"},
	}}
	if err := s.Save(in); err != nil {
		t.Fatalf("save: %v", err)
	}
	// 落盘后 password 字段应为密文，KeyPath 保持明文
	raw, err := readFileString(filepath.Join(dir, "identities.json"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if contains(raw, `"password": "pw"`) {
		t.Fatal("password was not encrypted on disk")
	}

	out, err := s.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(out.Identities) != 2 || out.Identities[0].Password != "pw" || out.Identities[1].KeyPath != "/k" {
		t.Fatalf("bad round-trip: %+v", out)
	}
}

// TestIdentityStoreKeyTextRoundTrip locks in that an inline private-key text
// (authType "keyText", KeyContent) is encrypted at rest like the password and
// decrypted back on load — the same treatment any secret gets (#720).
func TestIdentityStoreKeyTextRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := NewIdentityStore(dir)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	s.SetPasswordStore(fakePasswordStore{prefix: "enc:v1:"})

	const keyText = "-----BEGIN OPENSSH PRIVATE KEY-----\n...fake-key...\n-----END OPENSSH PRIVATE KEY-----"
	in := session.IdentityStoreData{Identities: []session.Identity{
		{ID: "i1", Name: "inline", Username: "git", AuthType: "keyText", KeyContent: keyText, Password: "pp"},
	}}
	if err := s.Save(in); err != nil {
		t.Fatalf("save: %v", err)
	}

	raw, err := readFileString(filepath.Join(dir, "identities.json"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if contains(raw, keyText) {
		t.Fatal("KeyContent was not encrypted on disk")
	}
	if !contains(raw, "enc:v1:") {
		t.Fatal("KeyContent should be stored with the enc:v1: prefix")
	}

	out, err := s.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(out.Identities) != 1 || out.Identities[0].KeyContent != keyText || out.Identities[0].Password != "pp" {
		t.Fatalf("bad keyText round-trip: %+v", out)
	}
}

func TestIdentityStoreEmpty(t *testing.T) {
	s, _ := NewIdentityStore(t.TempDir())
	out, err := s.Load()
	if err != nil {
		t.Fatalf("load empty: %v", err)
	}
	if out.Identities == nil || len(out.Identities) != 0 {
		t.Fatalf("expected empty, got %+v", out)
	}
}

func mustIdentityStore(t *testing.T) *IdentityStore {
	t.Helper()
	s, err := NewIdentityStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewIdentityStore: %v", err)
	}
	s.SetPasswordStore(fakeCipherStore{})
	return s
}

// TestIdentityStoreSyncRoundTrip pins the sync exchange contract for
// identities.json: the blob must carry plaintext secrets and survive a
// round-trip through a store on another directory.
func TestIdentityStoreSyncRoundTrip(t *testing.T) {
	a := mustIdentityStore(t)
	seed := session.IdentityStoreData{Identities: []session.Identity{{
		ID: "i1", Name: "id", Username: "deploy", AuthType: "password", Password: "idp",
	}}}
	if err := a.Save(seed); err != nil {
		t.Fatalf("Save: %v", err)
	}
	plain, err := a.ExportPlain()
	if err != nil {
		t.Fatalf("ExportPlain: %v", err)
	}
	if !contains(string(plain), "idp") || contains(string(plain), "enc:v1:") {
		t.Fatalf("blob must carry plaintext secrets: %s", plain)
	}
	b := mustIdentityStore(t)
	if err := b.ImportPlain(plain); err != nil {
		t.Fatalf("ImportPlain: %v", err)
	}
	got, err := b.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Identities) != 1 || got.Identities[0].ID != "i1" || got.Identities[0].Password != "idp" {
		t.Fatalf("identities lost: %+v", got.Identities)
	}
}

func TestIdentityStoreTOTPSecretEncrypted(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	dir := t.TempDir()
	s, err := NewIdentityStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetPasswordStore(fakePasswordStore{prefix: "enc:v1:"})
	in := session.IdentityStoreData{Identities: []session.Identity{{ID: "i1", AuthType: "password", Password: "pw",
		TOTPEnabled: true, TOTPSecret: secret, TOTPMode: session.TOTPModeAppend, TOTPReuseMinutes: 10}}}
	if err := s.Save(in); err != nil {
		t.Fatal(err)
	}
	raw, err := readFileString(filepath.Join(dir, "identities.json"))
	if err != nil {
		t.Fatal(err)
	}
	if contains(raw, `"totpSecret": "`+secret+`"`) || !contains(raw, `"totpSecret": "enc:v1:`) {
		t.Fatal("TOTP secret was not encrypted on disk")
	}
	out, err := s.Load()
	if err != nil || out.Identities[0] != in.Identities[0] {
		t.Fatalf("round trip lost the OTP settings: %v", err)
	}
}
