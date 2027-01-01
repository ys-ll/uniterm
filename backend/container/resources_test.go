package container

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestResourceLists(t *testing.T) {
	for _, tc := range []struct {
		rt                           Runtime
		kind, raw, cmd, name, driver string
		protected                    bool
	}{
		{RuntimeDocker, "volume", "WARNING: old cli\r\ndata|local|/data/path with spaces\r\n", "docker volume ls --format " + dockerVolumeFormat, "data", "local", false},
		{RuntimeDocker, "network", "abc|bridge|bridge|local\n", "docker network ls --format " + dockerNetworkFormat, "bridge", "bridge", true},
		{RuntimePodman, "network", `[{"Name":"podman","Plugins":[{"Network":{"type":"bridge"}}]}]`, "podman network ls --format json", "podman", "bridge", true},
		{RuntimePodman, "volume", `[{"Name":"cache","Driver":"local"}]`, "podman volume ls --format json", "cache", "local", false},
		{RuntimeNerdctl, "network", `{"ID":"","Name":"none","Labels":""}`, "nerdctl --namespace dev network ls --format {{json .}}", "none", "", true},
		{RuntimeWSLC, "volume", `[{"name":"files","driver":"vhd"}]`, "wslc volume list --format json", "files", "vhd", false},
	} {
		t.Run(string(tc.rt)+tc.kind, func(t *testing.T) {
			r := &fakeRunner{runOut: []byte(tc.raw)}
			rows, err := NewProvider(tc.rt, "dev", r).Resources(context.Background(), tc.kind)
			if err != nil || len(rows) != 1 || rows[0].Name != tc.name || rows[0].Driver != tc.driver || rows[0].Protected != tc.protected || strings.Join(r.lastArgv, " ") != tc.cmd {
				t.Fatalf("%v %+v %v", err, rows, r.lastArgv)
			}
		})
	}
}

type legacyRunner struct {
	fakeRunner
	calls      int
	initialErr error
}

func (r *legacyRunner) Run(_ context.Context, args []string) ([]byte, error) {
	r.calls++
	switch strings.Join(args, " ") {
	case "docker network ls --format " + dockerNetworkFormat:
		return r.runOut, r.initialErr
	case "docker network ls -q":
		return []byte("123\r\n456\r\n"), nil
	case "docker network inspect 123 456":
		return []byte(`[{"Id":"123","Name":"host"},{"Id":"456","Name":"dev"}]`), nil
	}
	return nil, fmt.Errorf("unexpected command: %v", args)
}

func TestLegacyDockerResourceFallback(t *testing.T) {
	for _, raw := range []string{"{}", "123|host", "123|host|host|local\nbroken", "<no value>", "unknown flag: --format"} {
		r := &legacyRunner{}
		if strings.HasPrefix(raw, "unknown") {
			r.initialErr = errors.New(raw)
		} else {
			r.runOut = []byte(raw)
		}
		rows, err := NewProvider(RuntimeDocker, "", r).Resources(context.Background(), "network")
		if err != nil || r.calls != 3 || len(rows) != 2 || !rows[0].Protected || rows[1].Name != "dev" {
			t.Fatalf("%q: %+v %v", raw, rows, err)
		}
	}
	r := &legacyRunner{}
	p := NewProvider(RuntimeDocker, "", r)
	if rows, err := p.Resources(context.Background(), "network"); err != nil || len(rows) != 0 || r.calls != 1 {
		t.Fatal(rows, err)
	}
	r.initialErr = errors.New("permission denied")
	if _, err := p.Resources(context.Background(), "network"); !errors.Is(err, r.initialErr) || r.calls != 2 {
		t.Fatal(err)
	}
	if _, err := ParseContainers(RuntimeDocker, []byte("{}")); err == nil {
		t.Fatal("invalid container list accepted")
	}
	if _, err := ParseImages(RuntimeDocker, []byte("{}")); err == nil {
		t.Fatal("invalid image list accepted")
	}
	if _, err := ParseStats(RuntimeDocker, []byte("{}")); err == nil {
		t.Fatal("invalid stats accepted")
	}
}

func TestResourceActions(t *testing.T) {
	ctx := context.Background()
	r := &fakeRunner{}
	p := NewProvider(RuntimeNerdctl, "dev", r)
	o := ResourceChange{Namespace: "dev", Kind: "network", Action: "create", Name: "demo", Subnet: "10.90.0.0/16", Gateway: "10.90.0.1"}
	if err := p.ChangeResource(ctx, o); err != nil || strings.Join(r.lastArgv, " ") != "nerdctl --namespace dev network create --subnet 10.90.0.0/16 --gateway 10.90.0.1 demo" {
		t.Fatal(err, r.lastArgv)
	}
	for _, bad := range []ResourceChange{
		{Kind: "volume", Action: "rm", Name: "data", Namespace: "stale"},
		{Kind: "network", Action: "connect", Container: "abc", Name: "demo", Namespace: "dev"},
		{Kind: "network", Action: "rm", Name: "host", Namespace: "dev"},
		{Kind: "volume", Action: "rm", Name: "--force", Namespace: "dev"},
		{Kind: "network", Action: "create", Subnet: "10.0.0.0/24", Gateway: "10.0.1.1", Name: "demo", Namespace: "dev"},
		{Kind: "volume", Action: "prune", Name: "demo", Namespace: "dev"},
	} {
		r.lastArgv = nil
		if err := p.ChangeResource(ctx, bad); err == nil || r.lastArgv != nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	for _, rt := range []Runtime{RuntimeDocker, RuntimePodman, RuntimeWSLC} {
		p = NewProvider(rt, "", r)
		for _, act := range []string{"connect", "disconnect"} {
			err := p.ChangeResource(ctx, ResourceChange{Kind: "network", Action: act, Name: "demo", Container: "web"})
			if err != nil || !slices.Equal(r.lastArgv, []string{string(rt), "network", act, "demo", "web"}) {
				t.Fatal(err, r.lastArgv)
			}
		}
	}
	args := createArgs(RuntimeDocker, "", CreateOptions{Image: "demo", Network: "app", Volumes: []string{"data:/data:ro"}})
	if !strings.Contains(strings.Join(args, " "), "--network app -v data:/data:ro demo") {
		t.Fatal(args)
	}
}

// Explicitly opt in to exercising a local Docker daemon, using only test-owned resources.
func TestDockerResourceIntegration(t *testing.T) {
	if os.Getenv("UNITERM_TEST_DOCKER") != "1" {
		t.Skip("requires local Docker")
	}
	ctx := context.Background()
	p := NewProvider(RuntimeDocker, "", NewLocalRunner())
	for _, kind := range []string{"network", "volume"} {
		t.Run(kind, func(t *testing.T) {
			name := fmt.Sprintf("uniterm-test-%d", time.Now().UnixNano())
			if err := p.ChangeResource(ctx, ResourceChange{Kind: kind, Action: "create", Name: name}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := p.ChangeResource(ctx, ResourceChange{Kind: kind, Action: "rm", Name: name}); err != nil {
					t.Error(err)
				}
			})
			list, err := p.Resources(ctx, kind)
			if err != nil || !slices.ContainsFunc(list, func(r Resource) bool { return r.Name == name }) {
				t.Fatalf("missing %s: %v", kind, err)
			}
			raw, err := p.ResourceInspect(ctx, kind, name)
			if err != nil || !strings.Contains(raw.Raw, name) || raw.RelatedError != "" {
				t.Fatalf("inspect failed: %v", err)
			}
		})
	}
	t.Run("batch", func(t *testing.T) {
		var names []string
		for i := 0; i < 2; i++ {
			name := fmt.Sprintf("uniterm-test-%d-%d", time.Now().UnixNano(), i)
			if err := p.ChangeResource(ctx, ResourceChange{Kind: "volume", Action: "create", Name: name}); err != nil {
				t.Fatal(err)
			}
			names = append(names, name)
			t.Cleanup(func() {
				if t.Failed() {
					_ = p.ChangeResource(ctx, ResourceChange{Kind: "volume", Action: "rm", Name: name})
				}
			})
		}
		failures, err := p.Batch(ctx, "", "volume", "rm", names)
		if err != nil || len(failures) != 0 {
			t.Fatal(err, failures)
		}
		remaining, err := p.Resources(ctx, "volume")
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range remaining {
			if slices.Contains(names, r.Name) {
				t.Fatalf("batch did not remove %s", r.Name)
			}
		}
	})
	containers, err := p.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range containers {
		ids = append(ids, c.ID)
	}
	if _, err := p.VolumeLinks(ctx, "", ids); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Stats(ctx); err != nil {
		t.Fatal(err)
	}
}
