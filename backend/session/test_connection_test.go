package session

// Regression tests for the "database" connection test dispatch. redis /
// mongodb / elasticsearch are stored as type "database" with a dbType field,
// so ProbeConnection must route them to their dedicated probes instead of
// falling through to the SQL provider registry (which would fail with
// "unsupported database type: ...").

import (
	"strings"
	"testing"
)

func TestProbeConnectionDatabaseDispatchesByDBType(t *testing.T) {
	// An invalid port exercises dispatch without waiting for MongoDB's
	// server selection timeout on an unreachable address.
	for _, dbType := range []string{"redis", "mongodb", "elasticsearch"} {
		t.Run(dbType, func(t *testing.T) {
			config := ConnectionConfig{
				Type:   "database",
				DBType: dbType,
				Host:   "127.0.0.1",
				Port:   65536,
			}
			_, err := ProbeConnection(config)
			if err == nil {
				t.Fatal("expected error probing invalid port")
			}
			if strings.Contains(err.Error(), "unsupported database type") {
				t.Fatalf("dbType %q was not dispatched to its dedicated probe: %v", dbType, err)
			}
			if !strings.Contains(err.Error(), dbType) {
				t.Fatalf("error should mention the probed database type %q, got: %v", dbType, err)
			}
		})
	}
}
