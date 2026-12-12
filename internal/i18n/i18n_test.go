package i18n

import (
	"testing"
	"time"
)

func TestEveryLocaleHasTheSameKeys(t *testing.T) {
	want := map[string]bool{}
	for _, k := range Keys("en") {
		want[k] = true
	}
	for _, l := range Supported {
		got := map[string]bool{}
		for _, k := range Keys(l) {
			got[k] = true
			if !want[k] {
				t.Errorf("%s has extra key %s", l, k)
			}
		}
		for k := range want {
			if !got[k] {
				t.Errorf("%s is missing %s", l, k)
			}
		}
	}
}

func TestT(t *testing.T) {
	if got := T("en", "header.stats_active", "count", 3); got != "3 active" {
		t.Errorf("got %q", got)
	}
	if got := T("en", "does.not.exist"); got != "does.not.exist" {
		t.Errorf("missing key: %q", got)
	}
}

func TestB(t *testing.T) {
	if got := B("fr", "Enter the blog or feed URL."); got != "Saisissez l’URL du blog ou du flux." {
		t.Errorf("got %q", got)
	}
	if got := B("en", "New posts found in :blog: :count.", "blog", "Go Blog", "count", 2); got != "New posts found in Go Blog: 2." {
		t.Errorf("got %q", got)
	}
	if got := B("en", "Unknown :x", "x", "y"); got != "Unknown y" {
		t.Errorf("untranslated: %q", got)
	}
}

func TestNegotiate(t *testing.T) {
	for _, tc := range []struct {
		saved, header string
		want          Locale
	}{
		{"en", "pt-BR,pt;q=0.9", "en"},
		{"", "es-ES,es;q=0.9,en;q=0.8", "es"},
		{"invalid", "pt-BR,pt;q=0.9", "pt-BR"},
		{"", "", "pt-BR"},
		{"", "ja-JP", "pt-BR"},
		{"", "pt", "pt-BR"},
		{"", "de-AT;q=0.5, fr;q=0.8", "fr"},
		{"", "en-US", "en"},
	} {
		if got := Negotiate(tc.saved, tc.header); got != tc.want {
			t.Errorf("Negotiate(%q, %q) = %s, want %s", tc.saved, tc.header, got, tc.want)
		}
	}
}

func TestFormatDateMatchesIntl(t *testing.T) {
	time.Local = time.UTC
	at := time.Date(2026, 10, 26, 7, 5, 0, 0, time.UTC)
	may := time.Date(2026, 5, 3, 16, 30, 0, 0, time.UTC)
	for l, want := range map[Locale][4]string{
		"pt-BR": {"26 de out. de 2026, 07:05", "03 de mai. de 2026, 16:30", "26 de out.", "03 de mai."},
		"en":    {"Oct 26, 2026, 07:05 AM", "May 03, 2026, 04:30 PM", "Oct 26", "May 03"},
		"es":    {"26 oct 2026, 07:05", "03 may 2026, 16:30", "26 oct", "03 may"},
		"fr":    {"26 oct. 2026, 07:05", "03 mai 2026, 16:30", "26 oct.", "03 mai"},
		"de":    {"26. Okt. 2026, 07:05", "03. Mai 2026, 16:30", "26. Okt.", "03. Mai"},
	} {
		got := [4]string{FormatDate(l, &at), FormatDate(l, &may), FormatRelative(l, &at, at.Add(48*time.Hour)), FormatRelative(l, &may, may.Add(72*time.Hour))}
		if got != want {
			t.Errorf("%s: got %q, want %q", l, got, want)
		}
	}
	if got := FormatRelative("en", &at, at.Add(5*time.Minute)); got != "5m ago" {
		t.Errorf("relative minutes: %q", got)
	}
	if got := FormatDate("en", nil); got != T("en", "time.date_unknown") {
		t.Errorf("nil date: %q", got)
	}
}
