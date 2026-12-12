package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bcosta19/gblog/internal/mailer"
	"github.com/bcosta19/gblog/internal/store"
)

func TestMailSetupEncryptsTheKeyAndNeverShowsIt(t *testing.T) {
	e := newEnv(t)
	e.owner()
	r := e.post("/settings/mail", url.Values{"provider": {"resend"}, "api_key": {"test-secret-key"}, "from_address": {"reader@example.com"}})
	r.redirectsTo(t, "/")
	e.follow(r).contains(t, "Email settings saved.")
	s, err := store.GetMailSetting(ctx, e.db.R)
	if err != nil {
		t.Fatal(err)
	}
	if s.APIKey == "test-secret-key" {
		t.Fatal("key stored in plain text")
	}
	if plain, err := e.app.Encrypter.DecryptString(s.APIKey); err != nil || plain != "test-secret-key" {
		t.Fatalf("decrypt: %q %v", plain, err)
	}
	page := e.get("/")
	page.contains(t, `value="reader@example.com"`)
	page.lacks(t, "test-secret-key")
}

func TestInvalidMailInputNeverFlashesTheKey(t *testing.T) {
	e := newEnv(t)
	e.owner()
	r := e.post("/settings/mail", url.Values{"provider": {"resend"}, "api_key": {"test-secret-key"}, "from_address": {"invalid"}})
	page := e.follow(r)
	page.contains(t, "Enter a valid sender.", `value="invalid"`)
	page.lacks(t, "test-secret-key")
	var data string
	e.db.R.QueryRow(`SELECT data FROM go_sessions`).Scan(&data)
	if strings.Contains(data, "test-secret-key") {
		t.Fatal("key stored in the session")
	}
}

func TestInvalidTestRequestsReportTranslatedErrors(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.follow(e.post("/settings/mail/test", url.Values{"recipient": {"invalid"}, "locale": {"xx"}})).contains(t, "Enter a valid recipient.")
	if e.count(`SELECT COUNT(*) FROM mail_test_results`) != 0 {
		t.Fatal("result created")
	}
}

func TestTestEmailRequiresSavedSettings(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.follow(e.post("/settings/mail/test", url.Values{"recipient": {"recipient@example.com"}})).contains(t, "Save your email settings before sending a test.")
}

func TestTestEmailIsQueuedEncryptedAndTracked(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.post("/settings/mail", url.Values{"provider": {"resend"}, "api_key": {"test-secret-key"}, "from_address": {"onboarding@resend.dev"}})
	r := e.post("/settings/mail/test", url.Values{"recipient": {"recipient@example.com"}, "locale": {"en"}})
	if r.status != http.StatusSeeOther || !strings.HasPrefix(r.location, "/?mail_test=") || !strings.HasSuffix(r.location, "#mail") {
		t.Fatalf("redirect: %d %q", r.status, r.location)
	}
	loc, _ := url.Parse(r.location)
	id := loc.Query().Get("mail_test")
	var payload string
	if err := e.db.R.QueryRow(`SELECT payload FROM go_jobs WHERE kind = 'send_mail_test'`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(payload, "recipient@example.com") || strings.Contains(payload, "test-secret-key") {
		t.Fatal("payload is not encrypted")
	}
	page := e.get(loc.RequestURI())
	page.contains(t, "Sending...", `hx-get="/settings/mail/test/`+id+`"`)

	// The fragment the page polls; after the worker fails the job it reports the result.
	e.get("/settings/mail/test/"+id).contains(t, "Sending...")
	store.SetMailTestStatus(ctx, e.db.W, id, "failed")
	frag := e.get("/settings/mail/test/" + id)
	frag.contains(t, "Could not send the email.")
	frag.lacks(t, "hx-get")
	json := e.do("GET", "/settings/mail/test/"+id, nil, map[string]string{"Accept": "application/json"})
	if json.status != http.StatusOK || !strings.Contains(json.body, `"status":"failed"`) {
		t.Fatalf("json status: %d %s", json.status, json.body)
	}
	if r := e.do("GET", "/settings/mail/test/missing", nil, map[string]string{"Accept": "application/json"}); r.status != http.StatusNotFound {
		t.Fatalf("missing json: %d", r.status)
	}
	e.get("/settings/mail/test/missing").contains(t, "Could not confirm delivery.")
}

func TestStaleMailTestsBecomeUnknown(t *testing.T) {
	e := newEnv(t)
	e.owner()
	old := time.Now().UTC().Add(-7 * time.Minute).Format("2006-01-02 15:04:05")
	e.exec(`INSERT INTO mail_test_results (id, status, created_at, updated_at) VALUES ('stale', 'pending', ?, ?)`, old, old)
	e.get("/settings/mail/test/stale").contains(t, "Could not confirm delivery.")
}

func TestWorkerSendsTheQueuedTest(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.post("/settings/mail", url.Values{"provider": {"resend"}, "api_key": {"test-secret-key"}, "from_address": {"onboarding@resend.dev"}})
	r := e.post("/settings/mail/test", url.Values{"recipient": {"recipient@example.com"}})
	loc, _ := url.Parse(r.location)
	// Outside production with saved settings the mailer would use SMTP; swap in a recorder.
	var sent []string
	e.app.Mailer.NewSender = func(key string) mailer.Sender {
		if key != "test-secret-key" {
			t.Errorf("sender got key %q", key)
		}
		return recorder(func(m mailer.Message) { sent = append(sent, m.To) })
	}
	if _, err := e.app.Queue.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != "recipient@example.com" {
		t.Fatalf("sent: %v", sent)
	}
	e.get("/settings/mail/test/"+loc.Query().Get("mail_test")).contains(t, "Email sent.")
}

type recorder func(mailer.Message)

func (r recorder) Send(_ context.Context, m mailer.Message) error { r(m); return nil }
