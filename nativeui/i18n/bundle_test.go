//go:build fluidui && !server && !android

package i18n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestFluidUIAllI18nKeysExist(t *testing.T) {
	raw, err := os.ReadFile("../../frontend/src/i18n/locales/zh-CN.json")
	if err != nil {
		t.Fatalf("read zh-CN.json: %v", err)
	}
	var zh map[string]string
	if err := json.Unmarshal(raw, &zh); err != nil {
		t.Fatalf("parse zh-CN.json: %v", err)
	}
	re := regexp.MustCompile(`\.T\("([^"]+)"`)
	var files []string
	if err := filepath.WalkDir("..", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && filepath.Ext(path) == ".go" && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if _, ok := zh[m[1]]; !ok {
				t.Errorf("%s references missing i18n key %q", f, m[1])
			}
		}
	}
}

func TestFluidUI18nAndTheme(t *testing.T) {
	bundle := New("zh-CN", func(lang string) string { return lang })
	if got := bundle.T("header.newConnection"); got == "" || got == "header.newConnection" {
		t.Fatalf("expected localized zh-CN translation for header.newConnection, got %q", got)
	}
	bundle.SetLanguage("en")
	if got := bundle.T("header.newConnection"); got == "" || got == "header.newConnection" {
		t.Fatalf("expected en translation for header.newConnection, got %q", got)
	}

}
