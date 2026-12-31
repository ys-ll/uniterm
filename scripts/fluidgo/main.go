// fluidgo adapts terminal metrics and Windows rendering in a disposable copy of Wails.
// Keep the module cache, tracked module files and conventional builds intact.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const module = "github.com/wailsapp/wails/v3"
const extension = `package fluidui

// Called only on the UI thread. Keep hit testing, scroll extents and paint
// in the same coordinate system, preserving the first visible history row.
func (t *Terminal) SetUniTermMetrics(font, height float64) error {
 if err:=t.registered(); err!=nil{return err}
 offset:=t.root.ScrollY/t.lineH
 t.font,t.lineH,t.cellW=font,height,TerminalCellWidth(font)
 t.updateExtent()
 if t.follow {return t.SetFollowOutput(true)}
 return t.ui.ScrollTo(t.root.ID, t.root.ScrollX, offset*height)
}
`

func run() error {
	if len(os.Args) < 2 || (os.Args[1] != "test" && os.Args[1] != "build") {
		return fmt.Errorf("usage: go run ./scripts/fluidgo (test|build) [flags]")
	}
	list := exec.Command("go", "list", "-mod=readonly", "-modfile=fluidui.mod", "-m", "-f", "{{.Version}}|{{.Dir}}", module)
	list.Stderr = os.Stderr
	result, err := list.Output()
	if err != nil {
		return err
	}
	version, dir, _ := strings.Cut(strings.TrimSpace(string(result)), "|")
	if version != "v3.2.0" || !filepath.IsAbs(dir) {
		return fmt.Errorf("expected locally available Wails v3.2.0, got %q", version)
	}
	tmp, err := os.MkdirTemp("", "uniterm-metrics-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	local := filepath.Join(tmp, "wails")
	if err = os.CopyFS(local, os.DirFS(dir)); err != nil {
		return err
	}
	if err = adaptTabInput(local); err != nil {
		return err
	}
	if err = adaptRendering(local); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(local, "pkg", "fluidui", "uniterm_metrics.go"), []byte(extension), 0600); err != nil {
		return err
	}
	mod := filepath.Join(tmp, "fluidui.mod")
	for _, file := range []string{"fluidui.mod", "fluidui.sum"} {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(tmp, file), data, 0600); err != nil {
			return err
		}
	}
	edit := exec.Command("go", "mod", "edit", "-modfile="+mod, "-replace="+module+"="+local)
	edit.Stderr = os.Stderr
	if err = edit.Run(); err != nil {
		return err
	}
	cmd := exec.Command("go", append([]string{os.Args[1], "-mod=readonly", "-modfile=" + mod}, os.Args[2:]...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "UNITERM_COMPACT_TEST=1")
	return cmd.Run()
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
