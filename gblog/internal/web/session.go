package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/bcosta19/gblog/internal/db"
)

const (
	sessionCookie   = "gblog_session"
	sessionLifetime = 120 * time.Minute // SESSION_LIFETIME of the Laravel app
)

// sessionData is what a session stores between requests.
type sessionData struct {
	UserID   int64                        `json:"user_id,omitempty"`
	Intended string                       `json:"intended,omitempty"`
	Flash    map[string]string            `json:"flash,omitempty"`  // shown on the next request
	Errors   map[string]map[string]string `json:"errors,omitempty"` // bag -> field -> message key/text
	Old      map[string]string            `json:"old,omitempty"`    // previous input
}

// Session is one request's view of the session: what the previous request flashed (Flash,
// Errors, Old) and what this request flashes for the next one.
type Session struct {
	store *sessionStore
	token string // raw cookie value; "" until the session is saved
	data  sessionData
	dirty bool

	// Read-only values flashed by the previous request.
	Flash  map[string]string
	Errors map[string]map[string]string
	Old    map[string]string

	mu        sync.Mutex
	committed bool
	destroyed bool
}

type sessionStore struct {
	db     *db.DB
	secure bool
	now    func() time.Time
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// load reads the session for r; a missing or expired one yields an empty session.
func (s *sessionStore) load(ctx context.Context, r *http.Request) *Session {
	sess := &Session{store: s}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return sess
	}
	var raw string
	err = s.db.R.QueryRowContext(ctx, `SELECT data FROM go_sessions WHERE id = ? AND expires_at > ?`,
		hashToken(c.Value), s.now().Unix()).Scan(&raw)
	if err != nil || json.Unmarshal([]byte(raw), &sess.data) != nil {
		return sess
	}
	sess.token = c.Value
	// Flashed values live for exactly one request.
	sess.Flash, sess.Errors, sess.Old = sess.data.Flash, sess.data.Errors, sess.data.Old
	if sess.Flash != nil || sess.Errors != nil || sess.Old != nil {
		sess.data.Flash, sess.data.Errors, sess.data.Old = nil, nil, nil
		sess.dirty = true
	}
	// Sliding expiry: refresh the row (cheap, one user).
	sess.dirty = true
	return sess
}

func (s *Session) UserID() int64 { return s.data.UserID }

// Login stores the user and rotates the session id (session fixation).
func (s *Session) Login(userID int64) {
	s.Regenerate()
	s.data.UserID = userID
	s.dirty = true
}

// Logout clears everything and rotates the id, like Laravel's invalidate().
func (s *Session) Logout() {
	s.Regenerate()
	s.data = sessionData{}
	s.dirty = true
}

// Regenerate gives the session a new id; the old row is deleted at commit.
func (s *Session) Regenerate() {
	if s.token != "" {
		s.store.db.W.Exec(`DELETE FROM go_sessions WHERE id = ?`, hashToken(s.token))
	}
	s.token = ""
	s.dirty = true
}

// FlashNext stores a message for the next request.
func (s *Session) FlashNext(key, value string) {
	if s.data.Flash == nil {
		s.data.Flash = map[string]string{}
	}
	s.data.Flash[key] = value
	s.dirty = true
}

// WithErrors flashes validation errors (and the input to refill the form) for the next request.
func (s *Session) WithErrors(bag string, errs map[string]string, old map[string]string) {
	if s.data.Errors == nil {
		s.data.Errors = map[string]map[string]string{}
	}
	s.data.Errors[bag] = errs
	if old != nil {
		s.data.Old = old
	}
	s.dirty = true
}

func (s *Session) SetIntended(path string) { s.data.Intended = path; s.dirty = true }

// PullIntended returns and forgets the URL a guest tried to open before logging in.
func (s *Session) PullIntended() string {
	v := s.data.Intended
	if v != "" {
		s.data.Intended = ""
		s.dirty = true
	}
	return v
}

// DeleteOtherSessions logs the user out everywhere else.
func (s *Session) DeleteOtherSessions(ctx context.Context, userID int64) error {
	keep := ""
	if s.token != "" {
		keep = hashToken(s.token)
	}
	_, err := s.store.db.W.ExecContext(ctx, `DELETE FROM go_sessions WHERE user_id = ? AND id != ?`, userID, keep)
	return err
}

// commit saves the session and sets the cookie. It runs once, before the response headers.
func (s *Session) commit(w http.ResponseWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.committed {
		return
	}
	s.committed = true
	if !s.dirty {
		return
	}
	// Do not create rows for anonymous visitors with nothing to remember.
	empty := s.data.UserID == 0 && s.data.Flash == nil && s.data.Errors == nil && s.data.Old == nil && s.data.Intended == ""
	if empty {
		if s.token != "" {
			s.store.db.W.Exec(`DELETE FROM go_sessions WHERE id = ?`, hashToken(s.token))
			http.SetCookie(w, s.store.cookie("", -1))
		}
		return
	}
	if s.token == "" {
		s.token = newToken()
	}
	raw, _ := json.Marshal(s.data)
	var uid sql.NullInt64
	if s.data.UserID != 0 {
		uid = sql.NullInt64{Int64: s.data.UserID, Valid: true}
	}
	expires := s.store.now().Add(sessionLifetime)
	_, err := s.store.db.W.Exec(`INSERT INTO go_sessions (id, user_id, data, expires_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET user_id = excluded.user_id, data = excluded.data, expires_at = excluded.expires_at`,
		hashToken(s.token), uid, string(raw), expires.Unix())
	if err != nil {
		return
	}
	http.SetCookie(w, s.store.cookie(s.token, int(sessionLifetime/time.Second)))
}

func (s *sessionStore) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: sessionCookie, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true,
		Secure: s.secure, SameSite: http.SameSiteLaxMode}
}

// purgeExpired deletes expired rows (called from the scheduler loop).
func (s *sessionStore) purgeExpired(ctx context.Context) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM go_sessions WHERE expires_at <= ?`, s.now().Unix())
	return err
}

type sessionKey struct{}

func sessionFrom(r *http.Request) *Session {
	s, _ := r.Context().Value(sessionKey{}).(*Session)
	if s == nil {
		panic(errors.New("web: no session in request context"))
	}
	return s
}

// committingWriter saves the session right before the first header or body byte is written.
type committingWriter struct {
	http.ResponseWriter
	sess *Session
}

func (w *committingWriter) WriteHeader(code int) {
	w.sess.commit(w.ResponseWriter)
	w.ResponseWriter.WriteHeader(code)
}

func (w *committingWriter) Write(b []byte) (int, error) {
	w.sess.commit(w.ResponseWriter)
	return w.ResponseWriter.Write(b)
}

func (w *committingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
