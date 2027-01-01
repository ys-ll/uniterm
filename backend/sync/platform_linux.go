//go:build linux && !android

package sync

// Linux keychain: go-keyring over the Secret Service D-Bus API
// (zalando/go-keyring/secret_service). Items carry the entry name in their
// "username" attribute and the service in their "service" attribute.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
	ss "github.com/zalando/go-keyring/secret_service"
)

const (
	secretService = "org.freedesktop.secrets"
	secretRoot    = "/org/freedesktop/secrets"
	defaultAlias  = secretRoot + "/aliases/default"
)

// go-keyring v0.2.8 exposes no sentinel for a non-singleton Unlock
// response. Only retry this specific validation error, never a bus error.
func unlockMismatch(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), "failed to unlock correct collection '")
}

func isUnlocked(obj dbus.BusObject, kind string) bool {
	v, err := obj.GetProperty("org.freedesktop.Secret." + kind + ".Locked")
	return err == nil && v.Value() == false
}

// Some providers return no paths for already unlocked objects. Resolve
// default to the real collection, then require positive confirmation
// before continuing. Never re-prompt after a cancelled unlock.
func checkedCollection(svc *ss.SecretService, collection dbus.BusObject, err error) (dbus.BusObject, error) {
	if err == nil {
		return collection, nil
	}
	if !unlockMismatch(err) {
		return nil, err
	}
	if collection.Path() == defaultAlias {
		var path dbus.ObjectPath
		root := svc.Object(secretService, secretRoot)
		if e := root.Call("org.freedesktop.Secret.Service.ReadAlias", 0, "default").Store(&path); e == nil && path.IsValid() && path != "/" {
			collection = svc.Object(secretService, path)
		}
	}
	if !isUnlocked(collection, "Collection") {
		return nil, err
	}
	return collection, nil
}

func retryCollection(err error) (*ss.SecretService, dbus.BusObject, error) {
	svc, e := ss.NewSecretService()
	if e != nil {
		return nil, nil, e
	}
	c, e := checkedCollection(svc, svc.GetLoginCollection(), err)
	return svc, c, e
}

func retryItem(service, key string, err error) (*ss.SecretService, dbus.ObjectPath, error) {
	svc, c, e := retryCollection(err)
	if e != nil {
		return nil, "", e
	}
	paths, e := svc.SearchItems(c, map[string]string{"service": service, "username": key})
	if e != nil {
		return nil, "", e
	}
	if len(paths) == 0 {
		return nil, "", keyring.ErrNotFound
	}
	return svc, paths[0], nil
}

func keychainGet(service, key string) (string, error) {
	value, err := keyring.Get(service, key)
	if !unlockMismatch(err) {
		return value, err
	}
	svc, item, e := retryItem(service, key, err)
	if e != nil {
		return "", e
	}
	if !isUnlocked(svc.Object(secretService, item), "Item") {
		return "", err
	}
	session, e := svc.OpenSession()
	if e != nil {
		return "", e
	}
	defer svc.Close(session)
	secret, e := svc.GetSecret(item, session.Path())
	if e != nil {
		return "", e
	}
	return string(secret.Value), nil
}

func keychainSet(service, key, value string) error {
	err := keyring.Set(service, key, value)
	if !unlockMismatch(err) {
		return err
	}
	svc, c, e := retryCollection(err)
	if e != nil {
		return e
	}
	session, e := svc.OpenSession()
	if e != nil {
		return e
	}
	defer svc.Close(session)
	return svc.CreateItem(c, fmt.Sprintf("Password for '%s' on '%s'", key, service),
		map[string]string{"service": service, "username": key}, ss.NewSecret(session.Path(), value))
}

func keychainDelete(service, key string) error {
	err := keyring.Delete(service, key)
	if !unlockMismatch(err) {
		return err
	}
	svc, item, e := retryItem(service, key, err)
	if e != nil {
		return e
	}
	return svc.Delete(item)
}

// keychainList enumerates the Secret Service items whose "service" attribute
// matches, returning each item's "username" attribute (where go-keyring
// stores the entry name). Attributes are read directly via the D-Bus
// property — go-keyring's ss package only exposes search/secret calls.
func keychainList(service string) ([]string, error) {
	svc, err := ss.NewSecretService()
	if err != nil {
		return nil, err
	}
	collection := svc.GetLoginCollection()
	collection, err = checkedCollection(svc, collection, svc.Unlock(collection.Path()))
	if err != nil {
		return nil, err
	}
	paths, err := svc.SearchItems(collection, map[string]string{"service": service})
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(paths))
	for _, p := range paths {
		variant, err := svc.Object(secretService, p).
			GetProperty("org.freedesktop.Secret.Item.Attributes")
		if err != nil {
			continue
		}
		attrs, ok := variant.Value().(map[string]string)
		if !ok {
			continue
		}
		if name := attrs["username"]; name != "" {
			keys = append(keys, name)
		}
	}
	return keys, nil
}

// syncMetaDir resolves the directory holding sync metadata (sync-config.json
// and the local snapshot repo clone) via the standard user config dir.
func syncMetaDir() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cfgDir, "uniTerm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}
