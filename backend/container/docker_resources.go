package container

import (
	"context"
	"fmt"
	"strings"
)

// Only use fields present in the Docker 1.13 list formatter. In particular,
// CreatedAt is not available on old network contexts or most volume contexts.
const (
	dockerVolumeFormat  = "{{.Name}}|{{.Driver}}|{{.Mountpoint}}"
	dockerNetworkFormat = "{{.ID}}|{{.Name}}|{{.Driver}}|{{.Scope}}"
)

func formatUnsupported(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "template") || strings.Contains(msg, "can't evaluate field") ||
		(strings.Contains(msg, "format") && (strings.Contains(msg, "unknown flag") || strings.Contains(msg, "not defined") || strings.Contains(msg, "unrecognized option")))
}

func (p *Provider) dockerResources(ctx context.Context, kind string) ([]Resource, error) {
	format := dockerVolumeFormat
	if kind == "network" {
		format = dockerNetworkFormat
	}
	out, err := p.runner.Run(ctx, []string{"docker", kind, "ls", "--format", format})
	if err != nil && !formatUnsupported(err) {
		return nil, err
	}
	if err == nil {
		rows, parseErr := parseDockerResources(kind, out)
		if parseErr == nil {
			return rows, nil
		}
		err = parseErr
	}
	// Older clients without --format: ask for identifiers, then inspect in
	// batches. Do not interpret a localized or truncated table as resource names.
	ids, quietErr := p.runner.Run(ctx, []string{"docker", kind, "ls", "-q"})
	if quietErr != nil {
		return nil, fmt.Errorf("%v; %s ls -q: %w", err, kind, quietErr)
	}
	names := []string{}
	for _, line := range strings.Split(string(ids), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || dockerWarning(name) {
			continue
		}
		if !validResource(kind, name) || strings.ContainsAny(name, " \t{}|") {
			return nil, fmt.Errorf("invalid docker %s ls -q output", kind)
		}
		names = append(names, name)
	}
	rows := []Resource{}
	for len(names) > 0 {
		count := min(64, len(names))
		raw, err := p.runner.Run(ctx, append([]string{"docker", kind, "inspect"}, names[:count]...))
		if err != nil {
			return nil, err
		}
		batch, err := parseResources(RuntimeDocker, kind, raw)
		if err != nil {
			return nil, err
		}
		if len(batch) != count {
			return nil, fmt.Errorf("incomplete docker %s inspect output", kind)
		}
		rows = append(rows, batch...)
		names = names[count:]
	}
	return rows, nil
}

func dockerWarning(line string) bool {
	return strings.HasPrefix(line, "WARNING:") || strings.HasPrefix(line, "WARN[") || strings.HasPrefix(line, "DEPRECATED:")
}

func parseDockerResources(kind string, out []byte) ([]Resource, error) {
	rows := []Resource{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || dockerWarning(line) {
			continue
		}
		var row Resource
		fields := strings.SplitN(line, "|", 3)
		if kind == "network" {
			fields = strings.Split(line, "|")
			if len(fields) == 4 {
				row.ID, row.Name, row.Driver, row.Scope = fields[0], fields[1], fields[2], fields[3]
				row.Protected = protectedNetwork(RuntimeDocker, row.Name)
			}
		} else if len(fields) == 3 {
			row.Name, row.Driver, row.Mountpoint = fields[0], fields[1], fields[2]
		}
		if !validResource(kind, row.Name) || row.Name == "<no value>" || row.Name == "{}" {
			return nil, fmt.Errorf("unexpected docker %s list format", kind)
		}
		rows = append(rows, row)
	}
	return rows, nil
}
