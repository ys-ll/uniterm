package container

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// daemonJSONPath is the only file this feature ever touches. Docker Desktop
// manages its registry mirrors through the GUI, so this path is meaningful
// only on a Linux daemon (native or reached over SSH).
const daemonJSONPath = "/etc/docker/daemon.json"

// MirrorConfig is the frontend-facing view of a host's registry mirror setup.
// Raw is the exact daemon.json text read at Config time; the save path uses it
// for optimistic-concurrency checks so an external edit cannot be overwritten.
type MirrorConfig struct {
	Path      string   `json:"path"`
	Mirrors   []string `json:"mirrors"`
	Effective []string `json:"effective"`
	Writable  bool     `json:"writable"`
	Supported bool     `json:"supported"`
	Raw       string   `json:"raw"`
	Error     string   `json:"error,omitempty"`
}

// MirrorSaveResult reports the post-save state plus the backup path so the
// user can roll back manually if the daemon misbehaves after a restart.
type MirrorSaveResult struct {
	Config    MirrorConfig `json:"config"`
	Backup    string       `json:"backup,omitempty"`
	Restarted bool         `json:"restarted"`
}

// parseDaemonMirrors extracts registry-mirrors from a daemon.json payload.
// A missing or null field yields an empty slice (not nil) so JSON clients see
// [] rather than null. Other daemon settings are ignored here but preserved
// by mergeDaemonMirrors on save.
func parseDaemonMirrors(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return []string{}, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var obj map[string]interface{}
	if err := dec.Decode(&obj); err != nil {
		return nil, fmt.Errorf("parse daemon.json: %w", err)
	}
	v, ok := obj["registry-mirrors"]
	if !ok || v == nil {
		return []string{}, nil
	}
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("registry-mirrors is not an array")
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok || strings.TrimSpace(s) == "" {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// validateMirrorURL accepts only absolute http(s) URLs. Besides giving early
// feedback in the UI, this keeps the mirror list free of shell metacharacters
// (the write path also base64-encodes the payload as defence in depth).
func validateMirrorURL(s string) error {
	u := strings.TrimSpace(s)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("mirror URL must start with http:// or https://")
	}
	if strings.ContainsAny(u, "\r\n\t \"'\\`;$|&<>()") {
		return fmt.Errorf("mirror URL contains invalid characters")
	}
	return nil
}

// mergeDaemonMirrors replaces registry-mirrors in-place and returns the new
// JSON text. UseNumber keeps numeric settings (e.g. maximum size fields) at
// their original precision; every other daemon setting survives verbatim at
// the value level. An empty mirrors slice removes the key entirely.
func mergeDaemonMirrors(raw string, mirrors []string) (string, error) {
	clean := make([]string, 0, len(mirrors))
	seen := make(map[string]struct{}, len(mirrors))
	for _, m := range mirrors {
		u := strings.TrimSpace(m)
		if u == "" {
			continue
		}
		if err := validateMirrorURL(u); err != nil {
			return "", err
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		clean = append(clean, u)
	}

	obj := map[string]interface{}{}
	if strings.TrimSpace(raw) != "" {
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil {
			return "", fmt.Errorf("parse daemon.json: %w", err)
		}
	}
	if len(clean) > 0 {
		obj["registry-mirrors"] = clean
	} else {
		delete(obj, "registry-mirrors")
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out) + "\n", nil
}

// parseEffectiveMirrors reads the "Registry Mirrors:" section from a plain
// `docker info` output. daemon.json shows what is configured; docker info
// shows what the running daemon actually picked up (empty until restart).
func parseEffectiveMirrors(info string) []string {
	out := []string{}
	headingIndent := -1
	for _, line := range strings.Split(info, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if headingIndent < 0 {
			if strings.HasPrefix(trimmed, "Registry Mirrors:") {
				headingIndent = indent
			}
			continue
		}
		if trimmed == "" {
			continue
		}
		// docker info indents mirror URLs one level below the heading; the
		// next peer-level key ends the section.
		if indent <= headingIndent {
			break
		}
		if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
			out = append(out, trimmed)
		}
	}
	return out
}

// daemonMirrorsScript builds a POSIX shell script that atomically replaces
// daemon.json. The new content travels as base64 so no URL can break out of
// the shell quoting. A timestamped copy is kept for manual rollback.
func daemonMirrorsScript(newContent string, stamp int64) []string {
	encoded := base64.StdEncoding.EncodeToString([]byte(newContent))
	backup := daemonJSONPath + ".bak.uniterm-" + strconv.FormatInt(stamp, 10)
	script := "set -e\n" +
		"tmp=$(mktemp)\n" +
		"printf '%s' '" + encoded + "' | base64 -d > \"$tmp\"\n" +
		"if [ -f " + daemonJSONPath + " ]; then sudo -n cp " + daemonJSONPath + " " + backup + "; fi\n" +
		"sudo -n mv \"$tmp\" " + daemonJSONPath + "\n"
	return []string{"sh", "-c", script}
}

// ReadMirrors collects the configured mirrors, the effective (running-daemon)
// mirrors, and a write-capability probe. Each probe is best-effort: a failed
// info command or missing file is reported in Error, not as a hard failure,
// so the page can still render its unsupported/permission help state.
func (p *Provider) ReadMirrors(ctx context.Context) (MirrorConfig, error) {
	cfg := MirrorConfig{Path: daemonJSONPath, Mirrors: []string{}, Effective: []string{}}
	if p.rt != RuntimeDocker {
		cfg.Error = "registry mirrors are only available for the docker runtime"
		return cfg, nil
	}

	type result struct {
		raw      []byte
		rawErr   error
		info     []byte
		infoErr  error
		platform []byte
		platErr  error
		sudo     []byte
		sudoErr  error
	}
	var r result
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.raw, r.rawErr = p.runner.Run(ctx, []string{"sh", "-c",
			"if [ -f " + daemonJSONPath + " ]; then cat " + daemonJSONPath + "; else echo __UNITERM_MISSING__; fi"})
		r.info, r.infoErr = p.runner.Run(ctx, []string{"docker", "info"})
		r.platform, r.platErr = p.runner.Run(ctx, []string{"sh", "-c", "uname -s 2>/dev/null || true"})
		r.sudo, r.sudoErr = p.runner.Run(ctx, []string{"sh", "-c", "sudo -n true 2>/dev/null && echo yes || echo no"})
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return cfg, ctx.Err()
	}

	// Windows/macOS: the shell probes cannot run there and Docker Desktop does
	// not use a hand-editable daemon.json for mirrors anyway.
	plat := strings.ToLower(strings.TrimSpace(string(r.platform)))
	if r.platErr != nil || plat == "" || strings.Contains(plat, "mingw") || strings.Contains(plat, "msys") || strings.Contains(plat, "darwin") {
		cfg.Error = "registry mirror editing requires a Linux docker daemon"
		return cfg, nil
	}

	if r.rawErr == nil {
		raw := string(r.raw)
		if strings.TrimSpace(raw) != "__UNITERM_MISSING__" {
			cfg.Raw = raw
			mirrors, err := parseDaemonMirrors(raw)
			if err != nil {
				cfg.Error = err.Error()
			} else {
				cfg.Mirrors = mirrors
			}
		}
	} else {
		cfg.Error = strings.TrimSpace(r.rawErr.Error())
	}
	if r.infoErr == nil {
		cfg.Effective = parseEffectiveMirrors(string(r.info))
	}
	cfg.Writable = r.sudoErr == nil && strings.TrimSpace(string(r.sudo)) == "yes"
	cfg.Supported = true
	return cfg, nil
}

// SaveMirrors re-reads daemon.json and refuses to overwrite it when the file
// changed since the page loaded (optimistic concurrency). The caller decides
// whether to restart the daemon — a restart interrupts in-flight container
// work, so it is never implicit.
func (p *Provider) SaveMirrors(ctx context.Context, expectedRaw string, mirrors []string, restart bool) (MirrorSaveResult, error) {
	var out MirrorSaveResult
	if p.rt != RuntimeDocker {
		return out, fmt.Errorf("registry mirrors are only available for the docker runtime")
	}
	current, err := p.ReadMirrors(ctx)
	if err != nil {
		return out, err
	}
	if !current.Supported {
		return out, fmt.Errorf("%s", current.Error)
	}
	if !current.Writable {
		return out, fmt.Errorf("passwordless sudo is required to write %s", daemonJSONPath)
	}
	if strings.TrimSpace(current.Raw) != strings.TrimSpace(expectedRaw) {
		return out, fmt.Errorf("daemon.json changed on the host since this page was loaded; refresh before saving")
	}
	newContent, err := mergeDaemonMirrors(current.Raw, mirrors)
	if err != nil {
		return out, err
	}
	stamp := time.Now().Unix()
	if _, err := p.runner.Run(ctx, daemonMirrorsScript(newContent, stamp)); err != nil {
		return out, fmt.Errorf("write daemon.json: %w", err)
	}
	out.Backup = daemonJSONPath + ".bak.uniterm-" + strconv.FormatInt(stamp, 10)
	if restart {
		rctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		if _, err := p.runner.Run(rctx, []string{"sh", "-c", "sudo -n systemctl restart docker"}); err != nil {
			return out, fmt.Errorf("daemon.json saved but docker restart failed: %w", err)
		}
		out.Restarted = true
	}
	saved, err := p.ReadMirrors(ctx)
	if err != nil {
		return out, err
	}
	out.Config = saved
	return out, nil
}

