package container

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type batchRunner struct {
	fakeRunner
	mu           sync.Mutex
	active, peak int
	commands     []string
}

func (r *batchRunner) Run(_ context.Context, argv []string) ([]byte, error) {
	r.mu.Lock()
	r.active++
	r.peak = max(r.active, r.peak)
	r.commands = append(r.commands, strings.Join(argv, " "))
	r.mu.Unlock()
	time.Sleep(time.Millisecond)
	r.mu.Lock()
	r.active--
	r.mu.Unlock()
	if strings.HasPrefix(argv[len(argv)-1], "busy") {
		return nil, errors.New("in use")
	}
	return nil, nil
}

func TestBatchLimitsAndFailures(t *testing.T) {
	r := &batchRunner{}
	p := NewProvider(RuntimeNerdctl, "dev", r)
	ctx := context.Background()
	failures, err := p.Batch(ctx, "dev", "volume", "rm", []string{"one", "busy1", "two", "three", "busy2", "four"})
	if err != nil || len(failures) != 2 || failures[0].Target != "busy1" || failures[1].Target != "busy2" || r.peak > 3 || len(r.commands) != 6 {
		t.Fatal(err, failures, r.peak, r.commands)
	}
	for _, cmd := range r.commands {
		if !strings.HasPrefix(cmd, "nerdctl --namespace dev volume rm ") {
			t.Fatal(cmd)
		}
	}
	if _, err = p.Batch(ctx, "wrong", "container", "stop", []string{"a"}); err == nil {
		t.Fatal("stale namespace")
	}
	if _, err = p.Batch(ctx, "dev", "image", "rm", []string{"a", "--force"}); err == nil {
		t.Fatal("flag allowed")
	}
	if _, err = p.Batch(ctx, "dev", "image", "start", []string{"a"}); err == nil {
		t.Fatal("invalid action")
	}
	if len(r.commands) != 6 {
		t.Fatal("commands executed after failed validation")
	}
	failures, err = p.Batch(ctx, "dev", "network", "rm", []string{"host", "test"})
	if err != nil || len(failures) != 1 || failures[0].Target != "host" || len(r.commands) != 7 {
		t.Fatal(err, failures, r.commands)
	}
}

func TestBatchImagesByReference(t *testing.T) {
	r := &fakeRunner{}
	p := NewProvider(RuntimePodman, "", r)
	rows, err := ParseImages(RuntimePodman, []byte(`[{"Id":"abc","RepoTags":["host:5000/demo:v1","host:5000/demo:v2"]}]`))
	if err != nil || len(rows) != 2 || rows[0].Repository != "host:5000/demo" || rows[0].Tag != "v1" {
		t.Fatal(err, rows)
	}
	_, err = p.Batch(context.Background(), "", "image", "rm", []string{rows[0].Reference})
	if err != nil || strings.Join(r.lastArgv, " ") != "podman rmi host:5000/demo:v1" {
		t.Fatal(err, r.lastArgv)
	}
}

func TestVolumeLinks(t *testing.T) {
	r := &fakeRunner{runOut: []byte("a|[{\"Type\":\"volume\",\"Name\":\"data\"}]\r\nb|null\r\n")}
	p := NewProvider(RuntimeDocker, "", r)
	links, err := p.VolumeLinks(context.Background(), "", []string{"a", "b"})
	if err != nil || len(links) != 1 || links[0].Volume != "data" || strings.Join(r.lastArgv, " ") != "docker inspect --format {{.Id}}|{{json .Mounts}} a b" {
		t.Fatal(err, links, r.lastArgv)
	}
	if _, err = p.VolumeLinks(context.Background(), "", []string{"a"}); err == nil {
		t.Fatal("invalid count accepted")
	}
	r.runOut = []byte(`[{"id":"wsl","mounts":[{"type":"bind","source":"/path"}]}]`)
	links, err = NewProvider(RuntimeWSLC, "", r).VolumeLinks(context.Background(), "", []string{"wsl"})
	if err != nil || len(links) != 1 || links[0].Volume != "/path" {
		t.Fatal(err, links)
	}
}
