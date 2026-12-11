package web

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/bcosta19/gblog/internal/app"
	"github.com/bcosta19/gblog/internal/config"
	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/testutil"
)

type env struct {
	t      *testing.T
	db     *db.DB
	app    *app.App
	srv    *Server
	web    *testutil.Web
	http   *httptest.Server
	client *http.Client
	lang   string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	key := make([]byte, 32)
	rand.Read(key)
	cfg := config.Config{Env: "testing", Key: key, Locale: "en"}
	enc, err := laravelcompat.NewEncrypter(cfg.Key)
	if err != nil {
		t.Fatal(err)
	}
	d := testutil.DB(t)
	w := testutil.NewWeb(t)
	a := app.Assemble(cfg, d, enc, w.Client)
	srv, err := New(a)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &env{t: t, db: d, app: a, srv: srv, web: w, http: ts, client: client, lang: "en"}
}

type response struct {
	status   int
	location string
	header   http.Header
	body     string
}

func (e *env) do(method, path string, form url.Values, headers map[string]string) response {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, e.http.URL+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if e.lang != "" {
		req.Header.Set("Accept-Language", e.lang)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return response{status: resp.StatusCode, location: resp.Header.Get("Location"), header: resp.Header, body: string(b)}
}

func (e *env) get(path string) response { return e.do("GET", path, nil, nil) }

// post submits a form from the dashboard (the Referer drives back()).
func (e *env) post(path string, form url.Values) response {
	return e.do("POST", path, form, map[string]string{"Referer": e.http.URL + "/"})
}

// follow GETs the redirect target.
func (e *env) follow(r response) response {
	e.t.Helper()
	if r.status != http.StatusSeeOther {
		e.t.Fatalf("want a redirect, got %d: %.300s", r.status, r.body)
	}
	return e.get(r.location)
}

func (r response) redirectsTo(t *testing.T, path string) {
	t.Helper()
	if r.status != http.StatusSeeOther || r.location != path {
		t.Fatalf("want redirect to %s, got %d %q", path, r.status, r.location)
	}
}

func (r response) contains(t *testing.T, texts ...string) {
	t.Helper()
	body := html.UnescapeString(r.body)
	for _, s := range texts {
		if !strings.Contains(body, s) {
			t.Fatalf("response does not contain %q:\n%.2000s", s, body)
		}
	}
}

func (r response) lacks(t *testing.T, texts ...string) {
	t.Helper()
	body := html.UnescapeString(r.body)
	for _, s := range texts {
		if strings.Contains(body, s) {
			t.Fatalf("response unexpectedly contains %q", s)
		}
	}
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db.W.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.R.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) user(email, password string, owner, mustChange bool) int64 {
	e.t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	now := laravelcompat.Now()
	res, err := e.db.W.Exec(`INSERT INTO users (name, email, password, is_owner, must_change_password, created_at, updated_at)
		VALUES ('Test', ?, ?, ?, ?, ?, ?)`, email, string(hash), owner, mustChange, now, now)
	if err != nil {
		e.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// actingAs signs the client in as the user without the login form.
func (e *env) actingAs(userID int64) {
	e.t.Helper()
	token := newToken()
	raw, _ := json.Marshal(sessionData{UserID: userID})
	e.exec(`INSERT INTO go_sessions (id, user_id, data, expires_at) VALUES (?, ?, ?, ?)`,
		hashToken(token), userID, string(raw), time.Now().Add(time.Hour).Unix())
	u, _ := url.Parse(e.http.URL)
	e.client.Jar.SetCookies(u, []*http.Cookie{{Name: sessionCookie, Value: token, Path: "/"}})
}

func (e *env) owner() int64 {
	id := e.user("owner@example.com", "owner-fixture-password", true, false)
	e.actingAs(id)
	return id
}

func (e *env) blog(title, site string, active bool) int64 {
	e.t.Helper()
	now := laravelcompat.Now()
	res, err := e.db.W.Exec(`INSERT INTO blogs (title, url, feed_url, notify_email, is_active, locale, created_at, updated_at)
		VALUES (?, ?, ?, 'reader@example.com', ?, 'en', ?, ?)`, title, site, site+"/feed.xml", active, now, now)
	if err != nil {
		e.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (e *env) addPost(blogID int64, guid, title, link string, published time.Time) int64 {
	e.t.Helper()
	now := laravelcompat.Now()
	res, err := e.db.W.Exec(`INSERT INTO blog_posts (blog_id, guid, title, url, published_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, blogID, guid, title, link, laravelcompat.At(published), now, now)
	if err != nil {
		e.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

var ctx = context.Background()

func cookiejarNew() (http.CookieJar, error) { return cookiejar.New(nil) }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
