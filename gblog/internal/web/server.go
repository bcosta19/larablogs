// Package web serves the dashboard, the reader and the account pages as server-rendered HTML.
package web

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/bcosta19/gblog/internal/app"
	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/reader"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/web/views"
)

//go:embed static
var embedded embed.FS

// Static holds the files served under /static (CSS, htmx, fonts, icons).
var Static, _ = fs.Sub(embedded, "static")

const (
	localeCookie       = "gblog_locale"
	legacyLocaleCookie = "larablogs_locale"
	themeCookie        = "gblog_theme"
	themeModeCookie    = "gblog_theme_mode"
	maxFormBytes       = 64 << 10
)

// Server is the HTTP handler of the app.
type Server struct {
	App    *app.App
	Reader *reader.Reader

	sessions *sessionStore
	logins   *limiter
	handler  http.Handler
}

func New(a *app.App) (*Server, error) {
	if err := views.SetAssets(Static); err != nil {
		return nil, err
	}
	s := &Server{
		App:      a,
		Reader:   reader.New(a.HTTP),
		sessions: &sessionStore{db: a.DB, secure: a.Cfg.SecureCookie, now: time.Now},
		logins:   newLimiter(5, time.Minute),
	}
	s.handler = s.routes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// PurgeSessions deletes expired sessions; the scheduler calls it.
func (s *Server) PurgeSessions(ctx context.Context) error { return s.sessions.purgeExpired(ctx) }

// state is what the middleware resolves for each request.
type state struct {
	sess *Session
	user *store.User
	l    i18n.Locale
}

type handler func(http.ResponseWriter, *http.Request, *state)

type stateKey struct{}

func stateFrom(r *http.Request) *state { return r.Context().Value(stateKey{}).(*state) }

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	files := http.FileServerFS(Static)
	mux.Handle("GET /static/", http.StripPrefix("/static", cacheStatic(files)))
	for _, name := range []string{"favicon.ico", "favicon.svg", "apple-touch-icon.png", "robots.txt"} {
		mux.Handle("GET /"+name, cacheStatic(files))
	}
	mux.HandleFunc("GET /up", s.up)

	guest := func(h handler) http.Handler { return s.web(s.guest(h)) }
	account := func(h handler) http.Handler { return s.web(s.auth(s.owner(h))) }
	private := func(h handler) http.Handler { return s.web(s.auth(s.owner(s.changedPassword(h)))) }

	mux.Handle("POST /preferences", s.web(s.preferences))
	mux.Handle("GET /login", guest(s.loginPage))
	mux.Handle("POST /login", guest(s.login))
	mux.Handle("GET /account/password", account(s.passwordPage))
	mux.Handle("POST /account/password", account(s.updatePassword))
	mux.Handle("POST /logout", account(s.logout))

	mux.Handle("GET /{$}", private(s.dashboard))
	mux.Handle("GET /blogs/{id}", private(s.blogPosts))
	mux.Handle("GET /posts/{id}/read", private(s.readPost))
	mux.Handle("POST /blogs", private(s.storeBlog))
	mux.Handle("POST /blogs/{id}/check", private(s.checkBlog))
	mux.Handle("POST /blogs/{id}/toggle", private(s.toggleBlog))
	mux.Handle("POST /blogs/{id}/delete", private(s.deleteBlog))
	mux.Handle("POST /settings/mail", private(s.saveMail))
	mux.Handle("POST /settings/mail/test", private(s.testMail))
	mux.Handle("GET /settings/mail/test/{id}", private(s.mailStatus))

	mux.Handle("/", s.web(func(w http.ResponseWriter, r *http.Request, st *state) {
		s.fail(w, r, st, http.StatusNotFound)
	}))

	return recoverer(securityHeaders(http.NewCrossOriginProtection().Handler(mux)))
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) up(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DB.R.PingContext(r.Context()); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("ok\n"))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		next.ServeHTTP(w, r)
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("panic serving request", "path", r.URL.Path, "panic", v)
				http.Error(w, "Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// web loads the session, the user and the locale, and saves the session before responding.
func (s *Server) web(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
		sess := s.sessions.load(r.Context(), r)
		st := &state{sess: sess, l: locale(r)}
		if id := sess.UserID(); id != 0 {
			if u, err := store.UserByID(r.Context(), s.App.DB.R, id); err == nil {
				st.user = &u
			} else {
				sess.Logout()
			}
		}
		cw := &committingWriter{ResponseWriter: w, sess: sess}
		h(cw, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)), st)
		sess.commit(w)
	})
}

func locale(r *http.Request) i18n.Locale {
	saved := ""
	if c, err := r.Cookie(localeCookie); err == nil {
		saved = c.Value
	} else if c, err := r.Cookie(legacyLocaleCookie); err == nil {
		saved = c.Value
	}
	return i18n.Negotiate(saved, r.Header.Get("Accept-Language"))
}

func (s *Server) guest(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, st *state) {
		if st.user != nil {
			redirect(w, r, "/")
			return
		}
		h(w, r, st)
	}
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

func (s *Server) auth(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, st *state) {
		if st.user == nil {
			if wantsJSON(r) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"message":"Unauthenticated."}`))
				return
			}
			if r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" {
				st.sess.SetIntended(r.URL.RequestURI())
			}
			redirect(w, r, "/login")
			return
		}
		h(w, r, st)
	}
}

func (s *Server) owner(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, st *state) {
		if !st.user.IsOwner {
			s.fail(w, r, st, http.StatusForbidden)
			return
		}
		h(w, r, st)
	}
}

// changedPassword sends an owner with a temporary password to the password form.
func (s *Server) changedPassword(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, st *state) {
		if st.user.MustChangePassword {
			redirect(w, r, "/account/password")
			return
		}
		h(w, r, st)
	}
}

// redirect answers with 303 so that a POST is followed by a GET.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// localPath accepts only paths on this site ("/x"), never "//host" or "/\host".
func localPath(p string) bool {
	return strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "/\\")
}

// back is Laravel's back(): the referring page on this site, or the dashboard.
func back(r *http.Request) string {
	ref, err := url.Parse(r.Header.Get("Referer"))
	if err != nil || ref.Host != r.Host || ref.Path == "" {
		return "/"
	}
	p := ref.EscapedPath()
	if ref.RawQuery != "" {
		p += "?" + ref.RawQuery
	}
	if !localPath(p) {
		return "/"
	}
	return p
}

func cookieValue(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) page(r *http.Request, st *state, title string) views.Page {
	// Dark is the default palette; the owner can switch to light.
	return views.Page{L: st.l, Title: title, Dark: cookieValue(r, themeModeCookie) != "light", Back: r.URL.RequestURI()}
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("render failed", "path", r.URL.Path, "error", err)
	}
}

var statusMessages = map[int]string{
	http.StatusForbidden:           "Forbidden",
	http.StatusNotFound:            "Not Found",
	http.StatusInternalServerError: "Server Error",
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, st *state, status int) {
	msg := statusMessages[status]
	if msg == "" {
		msg = http.StatusText(status)
	}
	if wantsJSON(r) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(`{"message":"` + msg + `"}`))
		return
	}
	render(w, r, status, views.ErrorPage(s.page(r, st, msg), status, msg))
}

// serverError logs err and shows the generic error page.
func (s *Server) serverError(w http.ResponseWriter, r *http.Request, st *state, err error) {
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	s.fail(w, r, st, http.StatusInternalServerError)
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// preferences stores the language and theme choices in cookies.
func (s *Server) preferences(w http.ResponseWriter, r *http.Request, st *state) {
	r.ParseForm()
	set := func(name, value string) {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: 365 * 24 * 3600,
			Secure: s.App.Cfg.SecureCookie, SameSite: http.SameSiteLaxMode})
	}
	if l := r.PostForm.Get("locale"); i18n.Valid(l) {
		set(localeCookie, l)
	}
	if t := r.PostForm.Get("theme"); t != "" && views.ThemeByKey(t).Key == t {
		set(themeCookie, t)
	}
	if m := r.PostForm.Get("theme_mode"); m == "light" || m == "dark" {
		set(themeModeCookie, m)
	}
	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	to := r.PostForm.Get("back")
	if !localPath(to) {
		to = "/"
	}
	redirect(w, r, to)
}

func formValue(r *http.Request, name string) string { return strings.TrimSpace(r.PostForm.Get(name)) }
