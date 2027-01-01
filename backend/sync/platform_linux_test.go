//go:build linux && !android

package sync

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
	ss "github.com/zalando/go-keyring/secret_service"
)

const testCollection = secretRoot + "/collection/test"
const testItem = testCollection + "/1"
const testSession = secretRoot + "/session/test"

type testSecrets struct {
	mu     sync.Mutex
	locked bool
	secret *ss.Secret
	attrs  map[string]string
}

func (f *testSecrets) Get(_ string, name string) (dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch name {
	case "Collections":
		return dbus.MakeVariant([]dbus.ObjectPath{testCollection}), nil
	case "Attributes":
		return dbus.MakeVariant(f.attrs), nil
	default:
		return dbus.MakeVariant(f.locked), nil
	}
}

func (*testSecrets) ReadAlias(string) (dbus.ObjectPath, *dbus.Error) { return testCollection, nil }
func (*testSecrets) Unlock([]dbus.ObjectPath) ([]dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	return nil, "/", nil
}
func (*testSecrets) OpenSession(string, dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	return dbus.MakeVariant(""), testSession, nil
}
func (*testSecrets) Close() *dbus.Error { return nil }
func (f *testSecrets) CreateItem(props map[string]dbus.Variant, secret ss.Secret, _ bool) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attrs = props["org.freedesktop.Secret.Item.Attributes"].Value().(map[string]string)
	f.secret = &secret
	return testItem, "/", nil
}
func (f *testSecrets) SearchItems(attrs map[string]string) ([]dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.secret == nil {
		return nil, nil
	}
	for k, v := range attrs {
		if f.attrs[k] != v {
			return nil, nil
		}
	}
	return []dbus.ObjectPath{testItem}, nil
}
func (f *testSecrets) GetSecret(dbus.ObjectPath) (ss.Secret, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *f.secret, nil
}
func (f *testSecrets) Delete() (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secret = nil
	return "/", nil
}

func TestSecretServiceEmptyUnlock(t *testing.T) {
	// Run on a private bus, isolated from the user's keyring and global mocks.
	if os.Getenv("UNITERM_TEST_PRIVATE_BUS") != "1" {
		if _, err := exec.LookPath("dbus-run-session"); err != nil {
			t.Skip(err)
		}
		cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestSecretServiceEmptyUnlock$")
		cmd.Env = append(os.Environ(), "UNITERM_TEST_PRIVATE_BUS=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	f := &testSecrets{}
	for path, kind := range map[dbus.ObjectPath]string{secretRoot: "Service", testCollection: "Collection", testItem: "Item", testSession: "Session"} {
		for _, iface := range []string{"org.freedesktop.Secret." + kind, "org.freedesktop.DBus.Properties"} {
			if err := conn.Export(f, path, iface); err != nil {
				t.Fatal(err)
			}
		}
	}
	if reply, err := conn.RequestName(secretService, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request name: %v %v", reply, err)
	}
	if err := keychainSet("test", "name", "value"); err != nil {
		t.Fatal(err)
	}
	if got, err := keychainGet("test", "name"); err != nil || got != "value" {
		t.Fatalf("get: %q %v", got, err)
	}
	if keys, err := keychainList("test"); err != nil || len(keys) != 1 || keys[0] != "name" {
		t.Fatalf("list: %v %v", keys, err)
	}
	f.mu.Lock()
	f.locked = true
	f.mu.Unlock()
	if err := keychainDelete("test", "name"); !unlockMismatch(err) {
		t.Fatalf("locked delete: %v", err)
	}
	f.mu.Lock()
	f.locked = false
	f.mu.Unlock()
	if err := keychainDelete("test", "name"); err != nil {
		t.Fatal(err)
	}
	if _, err := keychainGet("test", "name"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}
