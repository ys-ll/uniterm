//go:build fluidui && !server && !android

package i18n

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/ys-ll/uniterm/frontend"
)

// Bundle loads the existing uniTerm JSON locale bundles (12 languages)
// directly into Go so the FluidUI native interface shares 100% of the
// translations with zero duplication.
type Bundle struct {
	resolve  func(string) string
	mu       sync.RWMutex
	locale   string
	en       map[string]string
	messages map[string]string
	cache    map[string]map[string]string
}

func New(langSetting string, resolve func(string) string) *Bundle {
	i := &Bundle{
		resolve: resolve,
		cache:   make(map[string]map[string]string),
	}
	i.en = i.loadBundle("en")
	i.SetLanguage(langSetting)
	return i
}

func (i *Bundle) loadBundle(loc string) map[string]string {
	if cached, ok := i.cache[loc]; ok {
		return cached
	}
	raw, err := frontend.Locales.ReadFile("src/i18n/locales/" + loc + ".json")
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

func (i *Bundle) SetLanguage(langSetting string) {
	resolved := i.resolve(langSetting)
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

func (i *Bundle) Locale() string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.locale
}

// T translates a dot-separated key with optional key-value replacements
// (e.g. T("sidebar.deleteConfirm", "name", conn.Name)).
func (i *Bundle) T(key string, kv ...any) string {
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

var SupportedLocales = []struct {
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
