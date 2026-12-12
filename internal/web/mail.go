package web

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/mailer"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/validate"
	"github.com/bcosta19/gblog/internal/web/views"
)

// mailTestDeadline is how long the page waits for the worker before giving up on a test.
const mailTestDeadline = 6 * time.Minute

func (s *Server) saveMail(w http.ResponseWriter, r *http.Request, st *state) {
	r.ParseForm()
	provider, key, from := formValue(r, "provider"), formValue(r, "api_key"), formValue(r, "from_address")
	errs := map[string]string{}
	if provider != "resend" {
		errs["provider"] = "The selected provider is invalid."
	}
	if key == "" || utf8.RuneCountInString(key) > 255 {
		errs["api_key"] = "mail.invalid_key"
	}
	if !validate.Email(from) {
		errs["from_address"] = "mail.invalid_from"
	}
	if len(errs) > 0 {
		// The API key is never flashed back.
		st.sess.WithErrors("mailSettings", errs, map[string]string{"provider": provider, "from_address": from})
		redirect(w, r, mailAnchor(back(r), ""))
		return
	}
	encrypted, err := s.App.Encrypter.EncryptString(key)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	if err := store.SaveMailSetting(r.Context(), s.App.DB.W, provider, encrypted, from); err != nil {
		s.serverError(w, r, st, err)
		return
	}
	st.sess.FlashNext("success", "mail.saved")
	redirect(w, r, back(r))
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// mailAnchor returns to the page with the mail menu open (and the test being tracked).
func mailAnchor(to, testID string) string {
	u, err := url.Parse(to)
	if err != nil {
		u = &url.URL{Path: "/"}
	}
	q := u.Query()
	q.Del("mail_test")
	if testID != "" {
		q.Set("mail_test", testID)
	}
	u.RawQuery = q.Encode()
	u.Fragment = "mail"
	return u.String()
}

func (s *Server) testMail(w http.ResponseWriter, r *http.Request, st *state) {
	r.ParseForm()
	recipient, l := formValue(r, "recipient"), formValue(r, "locale")
	to := back(r)
	errs := map[string]string{}
	if !validate.Email(recipient) {
		errs["recipient"] = "mail.invalid_recipient"
	}
	if l != "" && !i18n.Valid(l) {
		errs["locale"] = "The selected locale is invalid."
	}
	if l == "" {
		l = "en"
	}
	fail := func(errs map[string]string) {
		st.sess.WithErrors("mailTest", errs, map[string]string{"recipient": recipient})
		redirect(w, r, mailAnchor(to, ""))
	}
	if len(errs) > 0 {
		fail(errs)
		return
	}
	if _, err := store.GetMailSetting(r.Context(), s.App.DB.R); errors.Is(err, store.ErrNotFound) {
		fail(map[string]string{"recipient": "mail.setup_required"})
		return
	} else if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	id := newUUID()
	err := s.App.DB.Tx(r.Context(), func(tx *sql.Tx) error {
		if err := store.CreateMailTestResult(r.Context(), tx, id); err != nil {
			return err
		}
		return s.App.Queue.Enqueue(r.Context(), tx, mailer.KindMailTest,
			mailer.MailTestPayload{Recipient: recipient, ResultID: id, Locale: i18n.Locale(l)})
	})
	if err != nil {
		slog.Error("mail test could not be queued", "error_type", fmt.Sprintf("%T", err))
		fail(map[string]string{"recipient": "mail.queue_error"})
		return
	}
	redirect(w, r, mailAnchor(to, id))
}

// mailTestStatus is the test's state as the page shows it: a test that is missing, or still
// pending after the deadline, is "unknown".
func (s *Server) mailTestStatus(r *http.Request, id string) string {
	status, created, err := store.MailTestResult(r.Context(), s.App.DB.R, id)
	if err != nil {
		return "unknown"
	}
	if status == "pending" && created.Valid() && time.Since(created.Time) > mailTestDeadline {
		return "unknown"
	}
	return status
}

func (s *Server) mailStatus(w http.ResponseWriter, r *http.Request, st *state) {
	id := r.PathValue("id")
	if wantsJSON(r) {
		status, err := store.MailTestStatus(r.Context(), s.App.DB.R, id)
		if errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, st, http.StatusNotFound)
			return
		}
		if err != nil {
			s.serverError(w, r, st, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": status})
		return
	}
	render(w, r, http.StatusOK, views.MailTestStatus(s.page(r, st, ""), id, s.mailTestStatus(r, id)))
}
