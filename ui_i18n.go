//go:build fluidui && !server && !android

package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed frontend/src/i18n/locales/*.json
var i18nLocalesFS embed.FS

// uiI18n loads the existing uniTerm JSON locale bundles (12 languages)
// directly into Go so the FluidUI native interface shares 100% of the
// translations with zero duplication.
type uiI18n struct {
	mu       sync.RWMutex
	locale   string
	en       map[string]string
	messages map[string]string
	cache    map[string]map[string]string
}

func newUII18n(langSetting string) *uiI18n {
	i := &uiI18n{
		cache: make(map[string]map[string]string),
	}
	i.en = i.loadBundle("en")
	i.SetLanguage(langSetting)
	return i
}

func (i *uiI18n) loadBundle(loc string) map[string]string {
	if cached, ok := i.cache[loc]; ok {
		return cached
	}
	raw, err := i18nLocalesFS.ReadFile("frontend/src/i18n/locales/" + loc + ".json")
	if err != nil {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	i.cache[loc] = m
	return m
}

func (i *uiI18n) SetLanguage(langSetting string) {
	resolved := resolveTrayLanguage(langSetting)
	i.mu.Lock()
	defer i.mu.Unlock()
	i.locale = resolved
	if resolved == "en" {
		i.messages = i.en
		return
	}
	if b := i.loadBundle(resolved); b != nil {
		i.messages = b
	} else {
		i.messages = i.en
	}
}

func (i *uiI18n) Locale() string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.locale
}

// T translates a dot-separated key with optional key-value replacements
// (e.g. T("sidebar.deleteConfirm", "name", conn.Name)).
func (i *uiI18n) T(key string, kv ...any) string {
	i.mu.RLock()
	val, ok := i.messages[key]
	if !ok {
		val, ok = i.en[key]
	}
	i.mu.RUnlock()
	if !ok {
		return key
	}
	if len(kv) >= 2 {
		for idx := 0; idx+1 < len(kv); idx += 2 {
			k := fmt.Sprint(kv[idx])
			v := fmt.Sprint(kv[idx+1])
			val = strings.ReplaceAll(val, "{"+k+"}", v)
		}
	}
	return val
}

var uiSupportedLocales = []struct {
	Code  string
	Label string
}{
	{"system", "System"},
	{"zh-CN", "简体中文"},
	{"zh-TW", "繁體中文"},
	{"en", "English"},
	{"ja", "日本語"},
	{"ko", "한국어"},
	{"de", "Deutsch"},
	{"es", "Español"},
	{"fr", "Français"},
	{"ru", "Русский"},
	{"pt", "Português"},
	{"vi", "Tiếng Việt"},
	{"tr", "Türkçe"},
}
