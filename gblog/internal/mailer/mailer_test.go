package mailer_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/feed"
	"github.com/bcosta19/gblog/internal/i18n"
	lc "github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/mailer"
	"github.com/bcosta19/gblog/internal/queue"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/testutil"
)

type fakeSender struct {
	mu   sync.Mutex
	sent []mailer.Message
	key  string
	err  error
}

func (f *fakeSender) Send(_ context.Context, m mailer.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, m)
	return nil
}

type env struct {
	d      *db.DB
	m      *mailer.Mailer
	q      *queue.Queue
	sender *fakeSender
	now    *time.Time
}

func newEnv(t *testing.T, configured bool) env {
	t.Helper()
	d := testutil.DB(t)
	enc, _ := lc.NewEncrypter([]byte(strings.Repeat("k", 32)))
	s := &fakeSender{}
	m := &mailer.Mailer{DB: d, Encrypter: enc, Production: true, NewSender: func(k string) mailer.Sender { s.key = k; return s }}
	q := queue.New(d, enc)
	now := time.Unix(1_800_000_000, 0)
	q.Now = func() time.Time { return now }
	m.RegisterJobs(q)
	if configured {
		key, _ := enc.EncryptString("re_secret_key")
		if err := store.SaveMailSetting(context.Background(), d.W, "resend", key, "alerts@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	return env{d: d, m: m, q: q, sender: s, now: &now}
}

func (e env) post(t *testing.T, active bool) (store.Blog, int64) {
	t.Helper()
	ctx := context.Background()
	b, err := store.CreateBlog(ctx, e.d.W, store.Blog{Title: "Go Blog", URL: "https://blog.example.com", FeedURL: "https://blog.example.com/feed",
		NotifyEmail: "reader@example.com", Locale: "pt-BR"})
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		store.SetBlogActive(ctx, e.d.W, b.ID, false)
	}
	id, _ := store.InsertPostIfMissing(ctx, e.d.W, b.ID, "g1", "Novo post", "https://blog.example.com/novo", time.Date(2026, 10, 26, 4, 5, 0, 0, time.UTC))
	return b, id
}

func (e env) drain(t *testing.T) {
	t.Helper()
	for i := 0; i < 10; i++ {
		found, err := e.q.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			*e.now = e.now.Add(61 * time.Second)
			if n, _ := e.q.Pending(context.Background()); n == 0 {
				return
			}
		}
	}
}

func TestNotifyPostSendsOnceInBlogLanguage(t *testing.T) {
	e := newEnv(t, true)
	_, postID := e.post(t, true)
	ctx := context.Background()
	e.q.Enqueue(ctx, e.d.W, feed.KindNotifyPost, feed.NotifyPayload{PostID: postID})
	e.q.Enqueue(ctx, e.d.W, feed.KindNotifyPost, feed.NotifyPayload{PostID: postID})
	e.drain(t)

	if len(e.sender.sent) != 1 {
		t.Fatalf("sent %d messages", len(e.sender.sent))
	}
	m := e.sender.sent[0]
	if m.To != "reader@example.com" || m.From != "alerts@example.com" || e.sender.key != "re_secret_key" {
		t.Fatalf("message %+v key %q", m, e.sender.key)
	}
	if m.Subject != "[gblog] Novo post em Go Blog: Novo post" {
		t.Fatalf("subject %q", m.Subject)
	}
	if !strings.Contains(m.Text, "26 de outubro de 2026 às 04:05") || !strings.Contains(m.HTML, `href="https://blog.example.com/novo"`) {
		t.Fatalf("body:\n%s\n%s", m.Text, m.HTML)
	}
	p, _ := store.PostByID(ctx, e.d.R, postID)
	if !p.NotifiedAt.Valid() || p.NotificationError.Valid {
		t.Fatalf("post %+v", p)
	}
}

func TestNotifyPostFailureIsRecordedWithoutDetails(t *testing.T) {
	e := newEnv(t, true)
	e.sender.err = errors.New("550 private provider response for reader@example.com")
	_, postID := e.post(t, true)
	ctx := context.Background()
	e.q.Enqueue(ctx, e.d.W, feed.KindNotifyPost, feed.NotifyPayload{PostID: postID})
	e.drain(t)
	p, _ := store.PostByID(ctx, e.d.R, postID)
	if p.NotifiedAt.Valid() || p.NotificationError.String != mailer.DeliveryFailed {
		t.Fatalf("post %+v", p)
	}
}

func TestNotifyPostSkipsPausedBlogs(t *testing.T) {
	e := newEnv(t, true)
	_, postID := e.post(t, false)
	e.q.Enqueue(context.Background(), e.d.W, feed.KindNotifyPost, feed.NotifyPayload{PostID: postID})
	e.drain(t)
	if len(e.sender.sent) != 0 {
		t.Fatal("paused blog was notified")
	}
}

func TestProductionRequiresSettings(t *testing.T) {
	e := newEnv(t, false)
	_, postID := e.post(t, true)
	e.q.Enqueue(context.Background(), e.d.W, feed.KindNotifyPost, feed.NotifyPayload{PostID: postID})
	e.drain(t)
	p, _ := store.PostByID(context.Background(), e.d.R, postID)
	if p.NotificationError.String != mailer.DeliveryFailed {
		t.Fatalf("post %+v", p)
	}
}

func TestMailTestJob(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	store.CreateMailTestResult(ctx, e.d.W, "result-1")
	e.q.Enqueue(ctx, e.d.W, mailer.KindMailTest, mailer.MailTestPayload{Recipient: "owner@example.com", ResultID: "result-1", Locale: "fr"})
	e.drain(t)
	if status, _ := store.MailTestStatus(ctx, e.d.R, "result-1"); status != "sent" {
		t.Fatalf("status %s", status)
	}
	if len(e.sender.sent) != 1 || e.sender.sent[0].Subject != "gblog : test de connexion e-mail" {
		t.Fatalf("sent %+v", e.sender.sent)
	}

	// A retry after the result was recorded does not send again.
	e.q.Enqueue(ctx, e.d.W, mailer.KindMailTest, mailer.MailTestPayload{Recipient: "owner@example.com", ResultID: "result-1", Locale: "fr"})
	e.drain(t)
	if len(e.sender.sent) != 1 {
		t.Fatal("sent twice")
	}

	e.sender.err = errors.New("down")
	store.CreateMailTestResult(ctx, e.d.W, "result-2")
	e.q.Enqueue(ctx, e.d.W, mailer.KindMailTest, mailer.MailTestPayload{Recipient: "owner@example.com", ResultID: "result-2", Locale: "en"})
	e.drain(t)
	if status, _ := store.MailTestStatus(ctx, e.d.R, "result-2"); status != "failed" {
		t.Fatalf("status %s", status)
	}
}

func TestFormatLLL(t *testing.T) {
	at := time.Date(2026, 3, 7, 16, 30, 0, 0, time.UTC)
	early := time.Date(2026, 10, 26, 4, 5, 0, 0, time.UTC)
	for l, want := range map[i18n.Locale][2]string{
		"pt-BR": {"7 de março de 2026 às 16:30", "26 de outubro de 2026 às 04:05"},
		"en":    {"March 7, 2026 4:30 PM", "October 26, 2026 4:05 AM"},
		"es":    {"7 de marzo de 2026 16:30", "26 de octubre de 2026 4:05"},
		"fr":    {"7 mars 2026 16:30", "26 octobre 2026 04:05"},
		"de":    {"7. März 2026 16:30", "26. Oktober 2026 04:05"},
	} {
		if got := mailer.FormatLLL(at, l); got != want[0] {
			t.Errorf("%s: %q", l, got)
		}
		if got := mailer.FormatLLL(early, l); got != want[1] {
			t.Errorf("%s: %q", l, got)
		}
	}
}

func TestHTMLEscapesFeedContent(t *testing.T) {
	m, err := mailer.NewPostMessage(store.Blog{Title: "<b>Blog</b>", Locale: "en", NotifyEmail: "r@example.com"},
		store.Post{Title: `<script>alert(1)</script>`, URL: "javascript:alert(1)"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.HTML, "<script>") || strings.Contains(m.HTML, "javascript:") || strings.Contains(m.HTML, "<b>Blog") {
		t.Fatalf("unescaped HTML:\n%s", m.HTML)
	}
}
