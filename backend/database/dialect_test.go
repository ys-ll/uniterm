package database

import (
	"testing"
)

func TestTier1KnownDialects(t *testing.T) {
	names := DialectNames()
	for _, want := range []string{"trino", "hive", "sybase"} {
		if _, ok := dialectByName(want); !ok {
			t.Errorf("%s is not registered in the dialect registry", want)
		}
		if !containsString(names, want) {
			t.Errorf("DialectNames() = %v, missing %q", names, want)
		}
		if _, ok := providers[want]; ok {
			t.Errorf("%s must not be registered as a provider (dialect-only preset)", want)
		}
	}
}
