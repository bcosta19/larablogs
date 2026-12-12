package web

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// Every theme renders the same data and keeps the hooks the browser tests use.
func TestEveryThemeRendersTheDashboard(t *testing.T) {
	for _, theme := range []struct{ key, marker string }{
		{"editorial", "footer"}, {"linear", "Radar"}, {"terminal", "gblog-daemon"}, {"neobrutalism", "GBLOG!"}, {"bento", "posts.count"},
	} {
		t.Run(theme.key, func(t *testing.T) {
			e := newEnv(t)
			e.owner()
			id := e.blog("Themed Blog", "https://themed.example", true)
			post := e.addPost(id, "g", "Themed Post", "https://themed.example/p", time.Now())
			e.exec(`UPDATE blog_posts SET notification_error = 'x' WHERE id = ?`, post)
			e.do("POST", "/preferences", url.Values{"theme": {theme.key}}, nil)

			r := e.follow(e.post("/blogs/"+itoa(id)+"/toggle", url.Values{}))
			if r.status != http.StatusOK {
				t.Fatalf("status %d", r.status)
			}
			hooks := []string{"Themed Blog", "Themed Post", `data-test="flash-success"`, "Paused Themed Blog.",
				`data-test="input-url"`, `data-test="input-email"`, `data-test="submit-blog"`, `action="/blogs"`,
				`data-test="check-` + itoa(id) + `"`, `data-test="toggle-` + itoa(id) + `"`, `data-test="remove-` + itoa(id) + `"`,
				`action="/blogs/` + itoa(id) + `/delete"`, `data-test="failed-notifications"`, `data-test="design-select"`}
			if theme.key != "bento" {
				r.contains(t, theme.marker)
			} else {
				r.contains(t, "1 detected")
			}
			r.contains(t, hooks...)
			if theme.key != "bento" {
				e.get("/?tab=posts").contains(t, `data-test="notification-failed"`, "Themed Post")
			} else {
				r.contains(t, `data-test="notification-failed"`)
			}
		})
	}
}

func TestFixedPaletteThemesIgnoreTheOwnerMode(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.do("POST", "/preferences", url.Values{"theme": {"linear"}, "theme_mode": {"light"}}, nil)
	page := e.get("/")
	page.contains(t, `<html lang="en" class="dark"`)
	page.lacks(t, `data-test="theme-toggle"`)
	e.do("POST", "/preferences", url.Values{"theme": {"bento"}, "theme_mode": {"dark"}}, nil)
	e.get("/").contains(t, `<html lang="en" class=""`)
}
