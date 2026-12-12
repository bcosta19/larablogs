// Package i18n holds the five UI catalogs (converted from the Vue app) and the backend
// messages (Laravel's lang/*.json, under the "backend" key, keyed by the English text).
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Locale is one of the supported language codes.
type Locale string

const Default Locale = "pt-BR"

// Supported lists the locales in the order the Laravel app negotiated them (the first one is
// the fallback when the browser sends nothing usable).
var Supported = []Locale{"pt-BR", "en", "es", "fr", "de"}

// Info describes a locale for the language picker.
type Info struct {
	Code Locale
	Name string
	Flag string
}

var Available = []Info{
	{"pt-BR", "Português", "🇧🇷"},
	{"en", "English", "🇺🇸"},
	{"es", "Español", "🇪🇸"},
	{"fr", "Français", "🇫🇷"},
	{"de", "Deutsch", "🇩🇪"},
}

//go:embed locales/*.json
var files embed.FS

var catalogs = map[Locale]map[string]string{}

func init() {
	for _, l := range Supported {
		raw, err := files.ReadFile("locales/" + string(l) + ".json")
		if err != nil {
			panic(err)
		}
		var tree map[string]any
		if err := json.Unmarshal(raw, &tree); err != nil {
			panic(fmt.Sprintf("locale %s: %v", l, err))
		}
		flat := map[string]string{}
		flatten("", tree, flat)
		catalogs[l] = flat
	}
}

func flatten(prefix string, tree map[string]any, out map[string]string) {
	for k, v := range tree {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch v := v.(type) {
		case string:
			out[key] = v
		case map[string]any:
			if prefix == "" && k == "backend" {
				for msg, tr := range v {
					if s, ok := tr.(string); ok {
						out["backend."+msg] = s
					}
				}
				continue
			}
			flatten(key, v, out)
		}
	}
}

// Valid reports whether s is a supported locale code.
func Valid(s string) bool {
	for _, l := range Supported {
		if string(l) == s {
			return true
		}
	}
	return false
}

// Keys returns the UI keys of a locale (for the completeness test).
func Keys(l Locale) []string {
	keys := make([]string, 0, len(catalogs[l]))
	for k := range catalogs[l] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// T translates a dotted UI key, interpolating {name} placeholders. Missing keys fall back to
// English and then to the key itself, like the Vue translator did.
func T(l Locale, key string, params ...any) string {
	s, ok := catalogs[l][key]
	if !ok {
		if s, ok = catalogs["en"][key]; !ok {
			return key
		}
	}
	if len(params) == 0 {
		return s
	}
	values := pairs(params)
	return placeholder.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := values[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// B translates a backend message (Laravel's __()), replacing :name placeholders; longer
// names first, as Laravel does, so :blog_title is not clobbered by :blog.
func B(l Locale, msg string, params ...any) string {
	s, ok := catalogs[l]["backend."+msg]
	if !ok {
		s = msg
	}
	values := pairs(params)
	names := make([]string, 0, len(values))
	for k := range values {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, k := range names {
		s = strings.ReplaceAll(s, ":"+k, values[k])
	}
	return s
}

func pairs(params []any) map[string]string {
	out := map[string]string{}
	for i := 0; i+1 < len(params); i += 2 {
		k, _ := params[i].(string)
		switch v := params[i+1].(type) {
		case string:
			out[k] = v
		case int:
			out[k] = strconv.Itoa(v)
		case int64:
			out[k] = strconv.FormatInt(v, 10)
		default:
			out[k] = fmt.Sprint(v)
		}
	}
	return out
}

// Negotiate picks the locale for a request: a valid saved cookie wins, then the browser's
// Accept-Language (Symfony's getPreferredLanguage rules), then the default.
func Negotiate(saved, acceptLanguage string) Locale {
	if Valid(saved) {
		return Locale(saved)
	}
	type pref struct {
		tag string
		q   float64
		i   int
	}
	var prefs []pref
	for i, part := range strings.Split(acceptLanguage, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		tag := strings.TrimSpace(fields[0])
		if tag == "" {
			continue
		}
		q := 1.0
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(strings.TrimSpace(f), "q="); ok {
				if parsed, err := strconv.ParseFloat(v, 64); err == nil {
					q = parsed
				}
			}
		}
		if q <= 0 {
			continue
		}
		prefs = append(prefs, pref{strings.ToLower(strings.ReplaceAll(tag, "_", "-")), q, i})
	}
	sort.SliceStable(prefs, func(a, b int) bool { return prefs[a].q > prefs[b].q })
	for _, p := range prefs {
		combos := []string{p.tag}
		if base, _, ok := strings.Cut(p.tag, "-"); ok {
			combos = append(combos, base)
		}
		for _, c := range combos {
			for _, l := range Supported {
				code := strings.ToLower(string(l))
				if code == c || strings.HasPrefix(code, c+"-") {
					return l
				}
			}
		}
	}
	return Default
}
