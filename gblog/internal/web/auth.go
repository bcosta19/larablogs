package web

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/validate"
	"github.com/bcosta19/gblog/internal/web/views"
)

// limiter is Laravel's RateLimiter for one process: max hits per key within decay.
type limiter struct {
	mu    sync.Mutex
	max   int
	decay time.Duration
	now   func() time.Time
	hits  map[string]limitEntry
}

type limitEntry struct {
	count int
	reset time.Time
}

func newLimiter(max int, decay time.Duration) *limiter {
	return &limiter{max: max, decay: decay, now: time.Now, hits: map[string]limitEntry{}}
}

func (l *limiter) tooMany(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.hits[key]
	if ok && l.now().After(e.reset) {
		delete(l.hits, key)
		return false
	}
	return ok && e.count >= l.max
}

func (l *limiter) hit(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, e := range l.hits {
		if now.After(e.reset) {
			delete(l.hits, k)
		}
	}
	e, ok := l.hits[key]
	if !ok {
		e.reset = now.Add(l.decay)
	}
	e.count++
	l.hits[key] = e
}

func (l *limiter) clear(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// dummyHash keeps the response time the same when the email is unknown.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("gblog-timing-guard"), bcrypt.DefaultCost)

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request, st *state) {
	p := s.page(r, st, i18n.T(st.l, "auth.login"))
	render(w, r, http.StatusOK, views.Login(p, st.sess.Old["email"], st.sess.Errors["default"]))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request, st *state) {
	r.ParseForm()
	email := strings.ToLower(formValue(r, "email"))
	password := r.PostForm.Get("password")
	fail := func(key string) {
		st.sess.WithErrors("default", map[string]string{"email": key}, map[string]string{"email": formValue(r, "email")})
		redirect(w, r, "/login")
	}
	if !validate.Email(email) || password == "" {
		fail("auth.failed")
		return
	}
	key := "login:" + hex.EncodeToString(func() []byte { s := sha256.Sum256([]byte(email + "|" + clientIP(r))); return s[:] }())
	if s.logins.tooMany(key) {
		fail("auth.throttled")
		return
	}
	u, err := store.UserByEmail(r.Context(), s.App.DB.R, email)
	hash := dummyHash
	if err == nil {
		hash = []byte(u.Password)
	} else if err != store.ErrNotFound {
		s.serverError(w, r, st, err)
		return
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil || !u.IsOwner {
		s.logins.hit(key)
		fail("auth.failed")
		return
	}
	s.logins.clear(key)
	st.sess.Login(u.ID)
	if u.MustChangePassword {
		redirect(w, r, "/account/password")
		return
	}
	to := st.sess.PullIntended()
	if !localPath(to) {
		to = "/"
	}
	redirect(w, r, to)
}

func (s *Server) passwordPage(w http.ResponseWriter, r *http.Request, st *state) {
	p := s.page(r, st, i18n.T(st.l, "auth.change_password"))
	render(w, r, http.StatusOK, views.ChangePassword(p, st.sess.Errors["default"]))
}

func (s *Server) updatePassword(w http.ResponseWriter, r *http.Request, st *state) {
	r.ParseForm()
	current := r.PostForm.Get("current_password")
	password := r.PostForm.Get("password")
	errs := map[string]string{}
	if current == "" || bcrypt.CompareHashAndPassword([]byte(st.user.Password), []byte(current)) != nil {
		errs["current_password"] = "auth.current_invalid"
	}
	switch {
	case password == "":
		errs["password"] = "auth.password_min"
	case password != r.PostForm.Get("password_confirmation"):
		errs["password"] = "auth.password_confirmation"
	case utf8.RuneCountInString(password) < 12:
		errs["password"] = "auth.password_min"
	case password == current:
		errs["password"] = "auth.password_different"
	}
	if len(errs) > 0 {
		st.sess.WithErrors("default", errs, nil)
		redirect(w, r, "/account/password")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	if err := store.UpdatePassword(r.Context(), s.App.DB.W, st.user.ID, string(hash)); err != nil {
		s.serverError(w, r, st, err)
		return
	}
	if err := st.sess.DeleteOtherSessions(r.Context(), st.user.ID); err != nil {
		s.serverError(w, r, st, err)
		return
	}
	st.sess.Login(st.user.ID)
	redirect(w, r, "/")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, st *state) {
	st.sess.Logout()
	redirect(w, r, "/login")
}
