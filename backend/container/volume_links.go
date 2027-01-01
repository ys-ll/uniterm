package container

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Only return mount identifiers, never container configuration or environment.
type VolumeLink struct {
	ID     string `json:"id"`
	Volume string `json:"volume"`
}

func (p *Provider) VolumeLinks(ctx context.Context, ns string, ids []string) ([]VolumeLink, error) {
	if p.rt == RuntimeNerdctl && ns != p.ns {
		return nil, fmt.Errorf("namespace changed")
	}
	links := []VolumeLink{}
	for len(ids) > 0 {
		n := min(64, len(ids))
		batch := ids[:n]
		for _, id := range batch {
			if id == "" || strings.HasPrefix(id, "-") || strings.ContainsAny(id, " \r\n\t\x00") {
				return nil, fmt.Errorf("invalid container id")
			}
		}
		args := withNS(p.rt, p.ns, "inspect")
		if p.rt != RuntimeWSLC {
			args = append(args, "--format", "{{.Id}}|{{json .Mounts}}")
		}
		out, err := p.runner.Run(ctx, append(args, batch...))
		raw := p.rt == RuntimeWSLC
		if !raw && err != nil && formatUnsupported(err) {
			raw = true
			out, err = p.runner.Run(ctx, append(withNS(p.rt, p.ns, "inspect"), batch...))
		}
		if err != nil {
			return nil, err
		}
		rows, err := parseVolumeLinks(out, raw, n)
		if err != nil {
			return nil, err
		}
		links = append(links, rows...)
		ids = ids[n:]
	}
	return links, nil
}

func parseVolumeLinks(out []byte, raw bool, expected int) ([]VolumeLink, error) {
	type mount struct{ Name, Source, Type string }
	type inspected struct {
		ID     string
		Mounts []mount
	}
	var rows []inspected
	if raw {
		if err := json.Unmarshal(out, &rows); err != nil {
			return nil, err
		}
	} else {
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || dockerWarning(line) {
				continue
			}
			id, data, ok := strings.Cut(line, "|")
			var row inspected
			if !ok || json.Unmarshal([]byte(data), &row.Mounts) != nil {
				return nil, fmt.Errorf("unexpected mount format")
			}
			row.ID = id
			rows = append(rows, row)
		}
	}
	if len(rows) != expected {
		return nil, fmt.Errorf("incomplete container mount list")
	}
	var links []VolumeLink
	for _, row := range rows {
		if row.ID == "" {
			return nil, fmt.Errorf("missing container id")
		}
		for _, m := range row.Mounts {
			if m.Type != "" && m.Type != "volume" && m.Type != "bind" {
				continue
			}
			name := orDefault(m.Name, m.Source)
			if name != "" {
				links = append(links, VolumeLink{ID: row.ID, Volume: name})
			}
		}
	}
	return links, nil
}
