package container

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"strings"
)

type Capabilities struct {
	ImageArchive    bool `json:"imageArchive"`
	ImageTag        bool `json:"imageTag"`
	NetworkModes    bool `json:"networkModes"`
	NetworkAttach   bool `json:"networkAttach"`
	IPAM            bool `json:"ipam"`
	TerminalOptions bool `json:"terminalOptions"`
	Restart         bool `json:"restart"`
	Rename          bool `json:"rename"`
	Commit          bool `json:"commit"`
	Namespaces      bool `json:"namespaces"`
}

func (p *Provider) Capabilities() Capabilities {
	wsl := p.rt == RuntimeWSLC
	return Capabilities{
		ImageArchive:    p.rt == RuntimeDocker,
		ImageTag:        !wsl,
		NetworkModes:    p.rt == RuntimeNerdctl,
		NetworkAttach:   p.rt != RuntimeNerdctl,
		IPAM:            !wsl,
		TerminalOptions: !wsl,
		Restart:         !wsl,
		Rename:          !wsl,
		Commit:          p.rt == RuntimeDocker,
		Namespaces:      p.rt == RuntimeNerdctl,
	}
}

type Resource struct {
	Name       string `json:"name"`
	ID         string `json:"id"`
	Driver     string `json:"driver"`
	Mountpoint string `json:"mountpoint"`
	Scope      string `json:"scope"`
	CreatedAt  string `json:"createdAt"`
	Protected  bool   `json:"protected"`
}

type ResourceChange struct {
	Kind      string `json:"kind"`
	Action    string `json:"action"`
	Name      string `json:"name"`
	Subnet    string `json:"subnet"`
	Gateway   string `json:"gateway"`
	Container string `json:"container"`
	Namespace string `json:"namespace"`
}

func protectedNetwork(rt Runtime, name string) bool {
	switch rt {
	case RuntimeDocker, RuntimeNerdctl:
		return name == "bridge" || name == "host" || name == "none"
	case RuntimePodman:
		return name == "podman"
	case RuntimeWSLC:
		return name == "default"
	}
	return false
}

func validResource(kind, name string) bool {
	return (kind == "network" || kind == "volume") && strings.TrimSpace(name) != "" &&
		!strings.HasPrefix(name, "-") && !strings.ContainsAny(name, "\x00\r\n")
}

func (p *Provider) Resources(ctx context.Context, kind string) ([]Resource, error) {
	if kind != "volume" && kind != "network" {
		return nil, fmt.Errorf("invalid resource type %q", kind)
	}
	if p.rt == RuntimeDocker {
		return p.dockerResources(ctx, kind)
	}
	cmd, format := "ls", jsonFormat
	if p.rt == RuntimePodman {
		format = "json"
	}
	if p.rt == RuntimeWSLC {
		cmd, format = "list", "json"
	}
	out, err := p.runner.Run(ctx, withNS(p.rt, p.ns, kind, cmd, "--format", format))
	if err != nil {
		return nil, err
	}
	return parseResources(p.rt, kind, out)
}

// Accept arrays (inspect, Podman, WSLC) and streams of JSON objects (nerdctl).
func parseResources(rt Runtime, kind string, out []byte) ([]Resource, error) {
	rows := []Resource{}
	out = bytes.TrimSpace(out)
	var objects []map[string]any
	if len(out) > 0 && out[0] == '[' {
		if err := json.Unmarshal(out, &objects); err != nil {
			return nil, err
		}
	} else {
		dec := json.NewDecoder(bytes.NewReader(out))
		for {
			var obj map[string]any
			err := dec.Decode(&obj)
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			objects = append(objects, obj)
		}
	}
	for _, m := range objects {
		name := pickStr(m, "Name", "name", "NetworkName", "VolumeName")
		if !validResource(kind, name) {
			return nil, fmt.Errorf("%s list: missing or invalid name", kind)
		}
		rows = append(rows, Resource{Name: name, ID: pickStr(m, "ID", "Id", "id", "NetworkID"),
			Driver: resourceDriver(m), Scope: pickStr(m, "Scope", "scope"),
			Mountpoint: pickStr(m, "Mountpoint", "MountPoint", "mountpoint", "Path", "path"),
			CreatedAt:  pickStr(m, "CreatedAt", "Created", "created", "createdAt", "CreationTime"),
			Protected:  kind == "network" && protectedNetwork(rt, name)})
	}
	return rows, nil
}

func resourceDriver(m map[string]any) string {
	if driver := pickStr(m, "Driver", "driver", "Type", "type"); driver != "" {
		return driver
	}
	// Podman 3.x CNI network list uses Plugins[].Network.type.
	if plugins, ok := m["Plugins"].([]any); ok && len(plugins) > 0 {
		plugin, _ := plugins[0].(map[string]any)
		return pickStr(nestedMap(plugin, "Network"), "type")
	}
	return ""
}

type ResourceDetail struct {
	Raw          string   `json:"raw"`
	Related      []string `json:"related"`
	RelatedError string   `json:"relatedError"`
}

func (p *Provider) ResourceInspect(ctx context.Context, kind, name string) (ResourceDetail, error) {
	if !validResource(kind, name) {
		return ResourceDetail{}, fmt.Errorf("invalid resource")
	}
	args := withNS(p.rt, p.ns, kind, "inspect", name)
	out, err := p.runner.Run(ctx, args)
	if err != nil {
		return ResourceDetail{}, err
	}
	detail := ResourceDetail{Raw: string(out)}
	// Docker's network inspect already includes endpoint names and addresses.
	// Use a single filtered query for volumes and CNI networks, never one per container.
	if p.rt == RuntimeWSLC || (kind == "network" && p.rt == RuntimeDocker) {
		return detail, nil
	}
	args = withNS(p.rt, p.ns, "ps", "-a", "--filter", kind+"="+name, "--format", "{{.Names}}")
	related, err := p.runner.Run(ctx, args)
	if err != nil {
		detail.RelatedError = err.Error()
		return detail, nil
	}
	for _, line := range strings.Split(string(related), "\n") {
		if n := strings.TrimSpace(line); n != "" && !dockerWarning(n) {
			detail.Related = append(detail.Related, n)
		}
	}
	return detail, nil
}

func (p *Provider) ChangeResource(ctx context.Context, o ResourceChange) error {
	if !validResource(o.Kind, o.Name) {
		return fmt.Errorf("invalid resource")
	}
	if p.rt == RuntimeNerdctl && p.ns != o.Namespace {
		return fmt.Errorf("namespace changed")
	}
	args := []string{o.Kind, o.Action}
	switch o.Action {
	case "create":
		if o.Subnet != "" || o.Gateway != "" {
			if o.Kind != "network" || !p.Capabilities().IPAM {
				return fmt.Errorf("unsupported network options")
			}
			subnet, err := netip.ParsePrefix(o.Subnet)
			if err != nil {
				return fmt.Errorf("invalid subnet: %w", err)
			}
			args = append(args, "--subnet", o.Subnet)
			if o.Gateway != "" {
				ip, err := netip.ParseAddr(o.Gateway)
				if err != nil || !subnet.Contains(ip) {
					return fmt.Errorf("gateway must be inside the subnet")
				}
				args = append(args, "--gateway", o.Gateway)
			}
		}
		args = append(args, o.Name)
	case "rm":
		if o.Kind == "network" && protectedNetwork(p.rt, o.Name) {
			return fmt.Errorf("cannot delete built-in network %q", o.Name)
		}
		args = append(args, o.Name)
	case "connect", "disconnect":
		if o.Kind != "network" || !p.Capabilities().NetworkAttach || !validResource(o.Kind, o.Container) {
			return fmt.Errorf("invalid or unsupported network operation")
		}
		args = append(args, o.Name, o.Container)
	default:
		return fmt.Errorf("unknown resource operation %q", o.Action)
	}
	_, err := p.runner.Run(ctx, withNS(p.rt, p.ns, args...))
	return err
}
