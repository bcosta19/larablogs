package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLocaleNegotiation(t *testing.T) {
	cases := []struct {
		name, cookie, value, accept, want string
	}{
		{"saved language wins", localeCookie, "en", "pt-BR,pt;q=0.9", "en"},
		{"browser language without a saved one", "", "", "es-ES,es;q=0.9,en;q=0.8", "es"},
		{"invalid saved language", localeCookie, "invalid", "pt-BR,pt;q=0.9", "pt-BR"},
		{"cookie of the Laravel app", legacyLocaleCookie, "de", "en", "de"},
		{"default", "", "", "", "pt-BR"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.owner()
			e.lang = c.accept
			if c.cookie != "" {
				u, _ := url.Parse(e.http.URL)
				e.client.Jar.SetCookies(u, []*http.Cookie{{Name: c.cookie, Value: c.value, Path: "/"}})
			}
			e.get("/").contains(t, `<html lang="`+c.want+`"`)
		})
	}
}

func TestPreferencesAreStoredInCookies(t *testing.T) {
	e := newEnv(t)
	e.owner()
	r := e.do("POST", "/preferences", url.Values{"locale": {"fr"}, "theme": {"terminal"}, "theme_mode": {"dark"}, "back": {"/?tab=posts"}}, nil)
	r.redirectsTo(t, "/?tab=posts")
	page := e.get("/")
	page.contains(t, `<html lang="fr" class="dark"`, `<option value="terminal" selected>`)

	// htmx asks for a full refresh instead of a redirect.
	r = e.do("POST", "/preferences", url.Values{"locale": {"de"}}, map[string]string{"HX-Request": "true"})
	if r.status != http.StatusNoContent || r.header.Get("HX-Refresh") != "true" {
		t.Fatalf("htmx: %d %v", r.status, r.header)
	}
	e.get("/").contains(t, `<html lang="de"`)

	// Unknown values are ignored and the return path must stay on this site.
	for _, back := range []string{"//evil.example/", "https://evil.example/", "/\\evil.example"} {
		e.do("POST", "/preferences", url.Values{"locale": {"xx"}, "theme": {"nope"}, "back": {back}}, nil).redirectsTo(t, "/")
	}
	e.get("/").contains(t, `<html lang="de"`)
}

func TestLoginPageLanguageCanChangeAsAGuest(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/preferences", url.Values{"locale": {"es"}, "back": {"/login"}}, nil).redirectsTo(t, "/login")
	e.get("/login").contains(t, `<html lang="es"`)
}

func TestStaticFilesHealthAndHeaders(t *testing.T) {
	e := newEnv(t)
	r := e.get("/up")
	if r.status != http.StatusOK {
		t.Fatalf("/up: %d", r.status)
	}
	login := e.get("/login")
	csp := login.header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || login.header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("headers: %v", login.header)
	}
	for _, p := range []string{"/favicon.ico", "/favicon.svg", "/robots.txt", "/static/htmx.min.js", "/static/fonts/instrument-sans-400.woff2"} {
		if r := e.get(p); r.status != http.StatusOK {
			t.Fatalf("%s: %d", p, r.status)
		}
	}
	css := e.get("/static/app.css?v=1")
	if css.status != http.StatusOK || !strings.Contains(css.header.Get("Cache-Control"), "immutable") || !strings.Contains(css.body, ".reader-body") {
		t.Fatalf("app.css: %d %v", css.status, css.header.Get("Cache-Control"))
	}
	if !strings.Contains(login.body, "/static/app.css?v=") {
		t.Fatal("assets are not fingerprinted")
	}
	if r := e.get("/nope"); r.status != http.StatusNotFound {
		t.Fatalf("404: %d", r.status)
	}
}

func TestExpiredSessionsArePurged(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.exec(`INSERT INTO go_sessions (id, user_id, data, expires_at) VALUES ('old', NULL, '{}', 1)`)
	if err := e.srv.PurgeSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT COUNT(*) FROM go_sessions`); n != 1 {
		t.Fatalf("sessions left: %d", n)
	}
}
