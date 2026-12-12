package web

import (
	"net/http"
	"net/url"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestGuestsAreSentToLogin(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/", "/blogs/1", "/posts/1/read", "/settings/mail/test/example"} {
		e.get(p).redirectsTo(t, "/login")
	}
	for _, p := range []string{"/settings/mail", "/settings/mail/test", "/blogs", "/blogs/1/check", "/blogs/1/toggle", "/blogs/1/delete", "/logout"} {
		e.post(p, url.Values{}).redirectsTo(t, "/login")
	}
	if r := e.get("/login"); r.status != http.StatusOK {
		t.Fatalf("login page: %d", r.status)
	}
	if r := e.do("GET", "/settings/mail/test/example", nil, map[string]string{"Accept": "application/json"}); r.status != http.StatusUnauthorized {
		t.Fatalf("JSON guest: %d", r.status)
	}
}

func TestOnlyTheOwnerCanSignIn(t *testing.T) {
	e := newEnv(t)
	e.user("demo@example.com", "demo-password", false, false)
	r := e.post("/login", url.Values{"email": {"demo@example.com"}, "password": {"demo-password"}})
	r.redirectsTo(t, "/login")
	e.follow(r).contains(t, "Invalid email or password.", `value="demo@example.com"`)
	e.get("/").redirectsTo(t, "/login")

	e.user("owner@example.com", "owner-fixture-password", true, false)
	e.post("/login", url.Values{"email": {"Owner@Example.com "}, "password": {"owner-fixture-password"}}).redirectsTo(t, "/")
	if r := e.get("/"); r.status != http.StatusOK {
		t.Fatalf("dashboard: %d", r.status)
	}
	e.get("/login").redirectsTo(t, "/")
}

func TestLoginReturnsToTheIntendedPage(t *testing.T) {
	e := newEnv(t)
	e.user("owner@example.com", "owner-fixture-password", true, false)
	e.get("/blogs/7?page=2").redirectsTo(t, "/login")
	e.post("/login", url.Values{"email": {"owner@example.com"}, "password": {"owner-fixture-password"}}).redirectsTo(t, "/blogs/7?page=2")
}

func TestTemporaryPasswordOnlyAllowsPasswordChangeAndLogout(t *testing.T) {
	e := newEnv(t)
	id := e.user("owner@example.com", "temporary-fixture-password", true, true)
	e.post("/login", url.Values{"email": {"owner@example.com"}, "password": {"temporary-fixture-password"}}).redirectsTo(t, "/account/password")
	e.get("/").redirectsTo(t, "/account/password")
	e.post("/settings/mail", url.Values{}).redirectsTo(t, "/account/password")

	bad := e.post("/account/password", url.Values{"current_password": {"wrong"}, "password": {"new-fixture-password"}, "password_confirmation": {"new-fixture-password"}})
	e.follow(bad).contains(t, "The current password is incorrect.")
	short := e.post("/account/password", url.Values{"current_password": {"temporary-fixture-password"}, "password": {"short"}, "password_confirmation": {"short"}})
	e.follow(short).contains(t, "at least 12 characters")
	mismatch := e.post("/account/password", url.Values{"current_password": {"temporary-fixture-password"}, "password": {"new-fixture-password"}, "password_confirmation": {"other-fixture-password"}})
	e.follow(mismatch).contains(t, "The password confirmation does not match.")
	same := e.post("/account/password", url.Values{"current_password": {"temporary-fixture-password"}, "password": {"temporary-fixture-password"}, "password_confirmation": {"temporary-fixture-password"}})
	e.follow(same).contains(t, "Choose a different password.")

	// Another session of the same user is signed out by the change.
	other := newEnvClient(e)
	other.actingAs(id)
	e.post("/account/password", url.Values{"current_password": {"temporary-fixture-password"}, "password": {"new-fixture-password"}, "password_confirmation": {"new-fixture-password"}}).redirectsTo(t, "/")

	var hash string
	var must bool
	if err := e.db.R.QueryRow(`SELECT password, must_change_password FROM users WHERE id = ?`, id).Scan(&hash, &must); err != nil {
		t.Fatal(err)
	}
	if must || bcrypt.CompareHashAndPassword([]byte(hash), []byte("new-fixture-password")) != nil {
		t.Fatal("password was not changed")
	}
	if r := e.get("/"); r.status != http.StatusOK {
		t.Fatalf("dashboard after change: %d", r.status)
	}
	other.get("/").redirectsTo(t, "/login")
	e.post("/logout", url.Values{}).redirectsTo(t, "/login")
	e.get("/").redirectsTo(t, "/login")
}

func TestLoginThrottlesRepeatedGuesses(t *testing.T) {
	e := newEnv(t)
	e.user("throttle@example.com", "right-fixture-password", true, false)
	for i := 0; i < 5; i++ {
		e.post("/login", url.Values{"email": {"throttle@example.com"}, "password": {"wrong-password"}})
	}
	r := e.post("/login", url.Values{"email": {"throttle@example.com"}, "password": {"right-fixture-password"}})
	e.follow(r).contains(t, "Too many attempts.")
	e.get("/").redirectsTo(t, "/login")
}

func TestNonOwnerIsForbidden(t *testing.T) {
	e := newEnv(t)
	e.actingAs(e.user("user@example.com", "user-fixture-password", false, false))
	if r := e.get("/"); r.status != http.StatusForbidden {
		t.Fatalf("got %d", r.status)
	}
	for _, p := range []string{"/settings/mail", "/settings/mail/test"} {
		if r := e.post(p, url.Values{"provider": {"resend"}, "api_key": {"k"}, "from_address": {"a@example.com"}, "recipient": {"a@example.com"}}); r.status != http.StatusForbidden {
			t.Fatalf("%s: got %d", p, r.status)
		}
	}
	if n := e.count(`SELECT COUNT(*) FROM mail_settings`); n != 0 {
		t.Fatalf("settings saved: %d", n)
	}
}

func TestCrossOriginPostsAreRejected(t *testing.T) {
	e := newEnv(t)
	e.owner()
	r := e.do("POST", "/blogs/1/delete", url.Values{}, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if r.status != http.StatusForbidden {
		t.Fatalf("got %d", r.status)
	}
}

// newEnvClient is a second browser against the same server.
func newEnvClient(e *env) *env {
	other := *e
	c := *e.client
	jar, _ := cookiejarNew()
	c.Jar = jar
	other.client = &c
	return &other
}
