// Package jdbcbridge implements the Go side of the JDBC bridge: it embeds
// the Java bridge jar, runs it as a child JVM process (JSON lines over
// stdio), and exposes it as a database/sql driver so any JDBC-driver-only
// database becomes usable like a native one.
//
// Build constraints: pure Go (no CGo) — the JVM is a separate process, never
// embedded, so CGO_ENABLED=0 builds stay static.
package jdbcbridge

import (
	"archive/zip"
	"crypto/sha256"
	_ "embed"
	"runtime"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ys-ll/uniterm/backend/log"
)

//go:embed bridge.jar
var bridgeJar []byte

// dirLayout under the app data dir: jdbc/ holds only the extracted bridge
// jar (kept out of sight of the user); drivers/ is the user-managed driver
// jar directory.
var (
	baseDir string
	jarPath string
)

// SetDataDir points the bridge at the app data dir and extracts the embedded
// jar into jdbc/. Call once at startup (desktop builds only; Android cannot
// spawn a JVM process and never calls this).
func SetDataDir(dataDir string) {
	baseDir = filepath.Join(dataDir, "jdbc")
	jarPath = filepath.Join(baseDir, "JDBCBridge.jar")
	pluginJarDir = filepath.Join(dataDir, "drivers")
	// The legacy exe-side plugin dir: older builds stored driver jars next to
	// the executable, which is unwritable for installed layouts (Program
	// Files) — migrate any jars from there into the data dir.
	if exe, err := os.Executable(); err == nil {
		legacyPluginJarDir = filepath.Join(filepath.Dir(exe), "plugins", "jdbc")
		migrateLegacyJars()
	} else {
		log.Writef("[jdbcbridge] resolve exe dir: %v", err)
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		log.Writef("[jdbcbridge] mkdir bridge dir: %v", err)
		return
	}
	if err := extractJar(); err != nil {
		log.Writef("[jdbcbridge] extract jar: %v", err)
	}
}

// migrateLegacyJars copies plugin jars from the legacy exe-side plugins/jdbc
// dir into the data-dir location. Runs once per start; skipped when the
// destination already holds jars so a jar deleted in the new location is not
// resurrected from the old one. The legacy dir itself is left untouched (it
// sits next to the executable and may not be writable).
func migrateLegacyJars() {
	if legacyPluginJarDir == "" || pluginJarDir == "" {
		return
	}
	entries, err := os.ReadDir(legacyPluginJarDir)
	if err != nil {
		return // legacy dir absent (fresh install) — nothing to migrate
	}
	if err := os.MkdirAll(pluginJarDir, 0o755); err != nil {
		log.Writef("[jdbcbridge] mkdir plugin dir: %v", err)
		return
	}
	destEntries, err := os.ReadDir(pluginJarDir)
	if err == nil {
		for _, e := range destEntries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".jar") {
				return // already migrated or actively managed
			}
		}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".jar") {
			continue
		}
		src := filepath.Join(legacyPluginJarDir, e.Name())
		dst := filepath.Join(pluginJarDir, e.Name())
		data, err := os.ReadFile(src)
		if err != nil {
			log.Writef("[jdbcbridge] migrate %s: %v", e.Name(), err)
			continue
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			log.Writef("[jdbcbridge] migrate %s: %v", e.Name(), err)
		}
	}
}

func extractJar() error {
	if jarPath == "" {
		return fmt.Errorf("data dir not set")
	}
	sum := sha256.Sum256(bridgeJar)
	if existing, err := os.ReadFile(jarPath); err == nil && sha256.Sum256(existing) == sum {
		return nil // already current
	}
	// Write to a temp file and rename: a partially copied jar would break
	// every start until manually removed.
	tmp := jarPath + ".tmp"
	if err := os.WriteFile(tmp, bridgeJar, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, jarPath)
}

// JavaEnv describes the detected Java runtime for the plugin-management UI.
type JavaEnv struct {
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Reason  string `json:"reason,omitempty"`
}

// DetectJava locates a usable JRE/JDK: UNITERM_JAVA override first, then
// JAVA_HOME, then java on PATH. Java 8 is the minimum (the bridge targets
// Java 8 bytecode); older runtimes are reported but flagged.
func DetectJava() JavaEnv {
	// Windows needs the ".exe" suffix for the stat-based candidates: os.Stat
	// does not do PATHEXT extension search (only exec.Command's LookPath does).
	javaBin := "java"
	if runtime.GOOS == "windows" {
		javaBin = "java.exe"
	}
	candidates := []string{}
	if p := strings.TrimSpace(os.Getenv("UNITERM_JAVA")); p != "" {
		candidates = append(candidates, p)
	}
	if home := strings.TrimSpace(os.Getenv("JAVA_HOME")); home != "" {
		candidates = append(candidates, filepath.Join(home, "bin", javaBin))
	}
	candidates = append(candidates, "java")

	for _, c := range candidates {
		if c != "java" {
			if _, err := os.Stat(c); err != nil {
				continue
			}
		}
		probe := exec.Command(c, "-version")
		probe.SysProcAttr = hideWindowProcAttr()
		out, err := probe.CombinedOutput()
		first := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
		if err != nil {
			// exists but not runnable (broken install); try the next candidate
			continue
		}
		return JavaEnv{Found: true, Path: c, Version: parseJavaVersion(first)}
	}
	return JavaEnv{Found: false, Reason: "no java found (UNITERM_JAVA, JAVA_HOME, PATH)"}
}

// parseJavaVersion extracts the version token from `java -version` output,
// e.g. '"1.8.0_202"' or '"21.0.1"' → "1.8.0_202".
func parseJavaVersion(line string) string {
	if i := strings.IndexByte(line, '"'); i >= 0 {
		if j := strings.LastIndexByte(line, '"'); j > i {
			return line[i+1 : j]
		}
	}
	return line
}

// DriverJar describes one jar in the drivers directory for the UI.
type DriverJar struct {
	File    string   `json:"file"`
	Path    string   `json:"path"` // absolute path (plugin config stores this)
	Size    int64    `json:"size"`
	Classes []string `json:"classes"` // driver classes from META-INF/services
	Error   string   `json:"error,omitempty"`
}

// driverClassesInJar extracts the driver classes a jar declares through
// META-INF/services/java.sql.Driver.
func driverClassesInJar(path string) ([]string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "META-INF/services/java.sql.Driver" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		var classes []string
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				classes = append(classes, line)
			}
		}
		return classes, nil
	}
	// No SPI entry: the driver predates JDBC 4 and needs an explicit
	// driverClass — report empty (not an error).
	return nil, nil
}

var errNotInitialized = fmt.Errorf("jdbc bridge data dir not set")

// pluginJarDir is <dataDir>/drivers — the per-user, always-writable location
// the user drops driver jars into. The bridge jar lives separately in
// <dataDir>/jdbc (out of the user's sight). The legacy exe-side plugins/jdbc
// dir is only read once for migration.
var (
	pluginJarDir       string
	legacyPluginJarDir string
)

// PluginJarDir returns the plugin jar directory ("" until SetDataDir ran).
func PluginJarDir() string { return pluginJarDir }

// EnsurePluginJarDir creates (if needed) and returns the plugin jar dir.
func EnsurePluginJarDir() (string, error) {
	if pluginJarDir == "" {
		return "", errNotInitialized
	}
	if err := os.MkdirAll(pluginJarDir, 0o755); err != nil {
		return "", err
	}
	return pluginJarDir, nil
}

// CheckPluginJar verifies a jar exists and is a readable zip archive.
func CheckPluginJar(path string) error {
	if path == "" {
		return fmt.Errorf("driver jar is not selected")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("driver jar not found: %s", path)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("driver jar is not a readable jar: %w", err)
	}
	defer zr.Close()
	return nil
}

// RemapLegacyJarPath maps a jar path under the legacy exe-side plugin dir to
// the data-dir plugin jar location (same file name). ok=false when the path
// is not inside the legacy dir — such configs are left untouched.
func RemapLegacyJarPath(p string) (string, bool) {
	if legacyPluginJarDir == "" || p == "" {
		return "", false
	}
	if !strings.EqualFold(filepath.Dir(p), legacyPluginJarDir) {
		return "", false
	}
	return filepath.Join(pluginJarDir, filepath.Base(p)), true
}

// ListPluginJars scans the plugin jar directory for driver jars.
func ListPluginJars() []DriverJar {
	dir := pluginJarDir
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []DriverJar
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".jar") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		dj := DriverJar{File: e.Name(), Path: full}
		if fi, err := e.Info(); err == nil {
			dj.Size = fi.Size()
		}
		classes, err := driverClassesInJar(full)
		if err != nil {
			dj.Error = err.Error()
		}
		dj.Classes = classes
		out = append(out, dj)
	}
	return out
}
