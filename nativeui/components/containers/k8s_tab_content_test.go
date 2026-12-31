//go:build fluidui && !server && !android

package containers

import (
	"testing"
)

func TestFluidUIK8sPaths(t *testing.T) {
	for _, tc := range []struct{ ns, kind, path string }{
		{"", "pods", "/api/v1/pods"}, {"prod-01", "deployments", "/apis/apps/v1/namespaces/prod-01/deployments"}, {"prod", "nodes", "/api/v1/nodes"}, {"prod", "jobs", "/apis/batch/v1/namespaces/prod/jobs"}, {"a/b", "pods", ""}, {"default", "unknown", ""},
	} {
		got, err := ListPath(tc.ns, tc.kind)
		if got != tc.path || (err == nil) != (tc.path != "") {
			t.Fatalf("%+v: %s %v", tc, got, err)
		}
	}
}
