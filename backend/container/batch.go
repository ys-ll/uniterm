package container

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

type BatchFailure struct {
	Target string `json:"target"`
	Error  string `json:"error"`
}

// One provider snapshot per batch keeps every command in the same namespace.
// Limit SSH sessions and collect independent errors in selection order.
func (p *Provider) Batch(ctx context.Context, ns, kind, action string, targets []string) ([]BatchFailure, error) {
	if p.rt == RuntimeNerdctl && p.ns != ns {
		return nil, fmt.Errorf("namespace changed")
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no targets selected")
	}
	switch kind {
	case "container":
		if action != "start" && action != "stop" && action != "restart" && action != "rm" {
			return nil, fmt.Errorf("unsupported batch action")
		}
		if action == "restart" && !p.Capabilities().Restart {
			return nil, fmt.Errorf("restart unsupported")
		}
	case "image", "volume", "network":
		if action != "rm" {
			return nil, fmt.Errorf("unsupported batch action")
		}
	default:
		return nil, fmt.Errorf("unsupported resource type")
	}
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		if strings.TrimSpace(target) == "" || strings.HasPrefix(target, "-") || strings.ContainsAny(target, "\x00\r\n") || seen[target] {
			return nil, fmt.Errorf("invalid or duplicate batch target %q", target)
		}
		seen[target] = true
	}
	run := func(target string) error {
		switch kind {
		case "container":
			return p.Action(ctx, target, action)
		case "image":
			return p.RemoveImage(ctx, target)
		default:
			return p.ChangeResource(ctx, ResourceChange{Kind: kind, Name: target, Namespace: ns, Action: action})
		}
	}

	errs := make([]error, len(targets))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < min(3, len(targets)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					errs[index] = ctx.Err()
					continue
				}
				errs[index] = run(targets[index])
			}
		}()
	}
	for index := range targets {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	failures := []BatchFailure{}
	for i, err := range errs {
		if err != nil {
			failures = append(failures, BatchFailure{Target: targets[i], Error: err.Error()})
		}
	}
	return failures, nil
}
