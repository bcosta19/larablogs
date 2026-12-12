package feed_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bcosta19/gblog/internal/feed"
	"github.com/bcosta19/gblog/internal/i18n"
	lc "github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/queue"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/testutil"
)

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Tech Blog Exemplo</title>
    <link>http://techblog.test</link>
    <item>
      <title>Primeiro Artigo Incrível</title>
      <link>http://techblog.test/posts/primeiro</link>
      <guid>guid-12345</guid>
      <pubDate>Sun, 25 Oct 2026 12:00:00 +0000</pubDate>
    </item>
  </channel>
</rss>`

const sampleHTML = `<!DOCTYPE html>
<html><head><title>Meu Blog de Tecnologia</title>
<link rel="alternate" type="application/rss+xml" title="Feed RSS" href="http://techblog.test/feed.xml" />
</head><body><h1>Bem-vindo ao blog</h1></body></html>`

var rssHeader = map[string]string{"Content-Type": "application/rss+xml"}

type env struct {
	svc *feed.Service
	web *testutil.Web
	q   *queue.Queue
}

func newEnv(t *testing.T) env {
	t.Helper()
	d := testutil.DB(t)
	web := testutil.NewWeb(t)
	q := queue.New(d, nil)
	q.Register(feed.KindNotifyPost, queue.Handler{Run: func(context.Context, json.RawMessage) error { return nil }})
	return env{svc: &feed.Service{HTTP: web.Client, DB: d, Queue: q}, web: web, q: q}
}

func (e env) blog(t *testing.T, b store.Blog) store.Blog {
	t.Helper()
	if b.Locale == "" {
		b.Locale = "pt-BR"
	}
	created, err := store.CreateBlog(context.Background(), e.svc.DB.W, b)
	if err != nil {
		t.Fatal(err)
	}
	if b.BaselinedAt.Valid() {
		e.svc.DB.W.Exec(`UPDATE blogs SET baselined_at = ? WHERE id = ?`, b.BaselinedAt, created.ID)
		created.BaselinedAt = b.BaselinedAt
	}
	return created
}

func (e env) jobs(t *testing.T) int {
	n, err := e.q.Pending(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func guids(t *testing.T, e env, blogID int64) []string {
	rows, err := e.svc.DB.R.Query(`SELECT guid FROM blog_posts WHERE blog_id = ? ORDER BY id`, blogID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var g string
		rows.Scan(&g)
		out = append(out, g)
	}
	return out
}

func TestDiscoverFromHTML(t *testing.T) {
	e := newEnv(t)
	e.web.Handle("techblog.test/", testutil.Response{Body: sampleHTML, Headers: map[string]string{"Content-Type": "text/html"}})
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Body: sampleRSS, Headers: rssHeader})
	got, err := e.svc.Discover(context.Background(), "http://techblog.test")
	if err != nil {
		t.Fatal(err)
	}
	want := feed.Discovered{Title: "Meu Blog de Tecnologia", FeedURL: "http://techblog.test/feed.xml", WebsiteURL: "http://techblog.test/"}
	if got != want {
		t.Fatalf("got %+v", got)
	}
}

func TestDiscoverFeedURLDirectly(t *testing.T) {
	e := newEnv(t)
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Body: sampleRSS})
	got, err := e.svc.Discover(context.Background(), "HTTP://TechBlog.test:80/feed.xml#latest")
	if err != nil {
		t.Fatal(err)
	}
	if got.FeedURL != "http://techblog.test/feed.xml" || got.Title != "Tech Blog Exemplo" || got.WebsiteURL != "http://techblog.test" {
		t.Fatalf("got %+v", got)
	}
}

func TestDiscoverRelativeFeedAfterRedirect(t *testing.T) {
	e := newEnv(t)
	e.web.Handle("techblog.test/old", testutil.Response{Status: 302, Headers: map[string]string{"Location": "/posts/index?lang=en"}})
	e.web.Handle("techblog.test/posts/index?lang=en", testutil.Response{Body: `<link rel="alternate" type="application/rss+xml" href="rss.xml">`})
	e.web.Handle("techblog.test/posts/rss.xml", testutil.Response{Body: sampleRSS})
	got, err := e.svc.Discover(context.Background(), "http://techblog.test/old")
	if err != nil {
		t.Fatal(err)
	}
	if got.FeedURL != "http://techblog.test/posts/rss.xml" {
		t.Fatalf("got %+v", got)
	}
}

func TestDiscoverCommonPaths(t *testing.T) {
	e := newEnv(t)
	e.web.Handle("techblog.test/blog", testutil.Response{Body: "<html><title>No links</title></html>"})
	e.web.Handle("techblog.test/blog/index.xml", testutil.Response{Body: sampleRSS})
	got, err := e.svc.Discover(context.Background(), "http://techblog.test/blog")
	if err != nil {
		t.Fatal(err)
	}
	if got.FeedURL != "http://techblog.test/blog/index.xml" || got.Title != "No links" {
		t.Fatalf("got %+v", got)
	}
}

func TestDiscoverErrors(t *testing.T) {
	e := newEnv(t)
	e.web.Handle("techblog.test/nofeed", testutil.Response{Body: "<html></html>"})
	e.web.Handle("techblog.test/down", testutil.Response{Status: 503})
	for url, want := range map[string]string{
		"http://techblog.test/nofeed": "No valid RSS or Atom feed was found.",
		"http://techblog.test/down":   "The site returned HTTP 503.",
		"http://127.0.0.1/feed":       "The site could not be reached over public HTTP or HTTPS.",
	} {
		_, err := e.svc.Discover(context.Background(), url)
		if got := feed.Message("en", err); got != want {
			t.Errorf("%s: got %q, want %q", url, got, want)
		}
	}
	if e.web.Hits("127.0.0.1/feed") != 0 {
		t.Error("private address was contacted")
	}
}

func TestFirstCheckIsSilentBaseline(t *testing.T) {
	e := newEnv(t)
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Body: sampleRSS, Headers: rssHeader})
	b := e.blog(t, store.Blog{Title: "", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml", NotifyEmail: "cli@example.com"})
	n, err := e.svc.Check(context.Background(), b, "en")
	if err != nil || n != 1 {
		t.Fatalf("check: %d %v", n, err)
	}
	if e.jobs(t) != 0 {
		t.Fatal("baseline must not queue alerts")
	}
	got, _ := store.BlogByID(context.Background(), e.svc.DB.R, b.ID)
	if !got.BaselinedAt.Valid() || got.Title != "Tech Blog Exemplo" || got.LastError.Valid {
		t.Fatalf("blog after baseline: %+v", got)
	}
}

func TestRepeatedChecksQueueANewPostOnce(t *testing.T) {
	e := newEnv(t)
	b := e.blog(t, store.Blog{Title: "Tech Blog Exemplo", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml",
		NotifyEmail: "leitor@example.com", BaselinedAt: lc.Now()})
	store.InsertPostIfMissing(context.Background(), e.svc.DB.W, b.ID, "guid-12345", "Primeiro", "http://techblog.test/posts/primeiro", time.Now())
	updated := strings.Replace(sampleRSS, "</channel>", `<item><title>Segundo Artigo Fresquinho</title><link>http://techblog.test/posts/segundo</link>
		<guid>guid-67890</guid><pubDate>Mon, 26 Oct 2026 01:00:00 -0300</pubDate></item></channel>`, 1)
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Body: updated, Headers: rssHeader})

	if n, err := e.svc.Check(context.Background(), b, "en"); err != nil || n != 1 {
		t.Fatalf("first check: %d %v", n, err)
	}
	if n, err := e.svc.Check(context.Background(), b, "en"); err != nil || n != 0 {
		t.Fatalf("second check: %d %v", n, err)
	}
	if e.jobs(t) != 1 {
		t.Fatalf("jobs = %d, want 1", e.jobs(t))
	}
	var published string
	e.svc.DB.R.QueryRow(`SELECT CAST(published_at AS TEXT) || '|' || typeof(published_at) FROM blog_posts WHERE guid = 'guid-67890'`).Scan(&published)
	if published != "2026-10-26 04:00:00|text" {
		t.Fatalf("published_at stored as %q", published)
	}
}

func TestPausedBlogArchivesWithoutAlerts(t *testing.T) {
	e := newEnv(t)
	b := e.blog(t, store.Blog{Title: "T", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml", NotifyEmail: "a@example.com", BaselinedAt: lc.Now()})
	store.SetBlogActive(context.Background(), e.svc.DB.W, b.ID, false)
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Body: sampleRSS})
	if n, err := e.svc.Check(context.Background(), b, "en"); err != nil || n != 1 || e.jobs(t) != 0 {
		t.Fatalf("paused: %d %v jobs=%d", n, err, e.jobs(t))
	}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestSharedLegacyIDStaysWithItsArticle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	b := e.blog(t, store.Blog{Title: "T", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml", NotifyEmail: "a@example.com", BaselinedAt: lc.Now()})
	prefix := strings.Repeat("x", 250)
	archivedID, _ := store.InsertPostIfMissing(ctx, e.svc.DB.W, b.ID, prefix, "Second", "http://techblog.test/second", time.Now())
	store.MarkPostNotified(ctx, e.svc.DB.W, archivedID)
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Body: `<rss version="2.0"><channel><title>T</title>
		<item><title>First</title><link>http://techblog.test/first</link><guid>` + prefix + `a</guid></item>
		<item><title>Second</title><link>http://techblog.test/second</link><guid>` + prefix + `b</guid></item>
		</channel></rss>`})

	if n, err := e.svc.Check(ctx, b, "en"); err != nil || n != 1 {
		t.Fatalf("check: %d %v", n, err)
	}
	archived, _ := store.PostByID(ctx, e.svc.DB.R, archivedID)
	if archived.GUID != sha(prefix+"b") || !archived.NotifiedAt.Valid() {
		t.Fatalf("archived post: %+v", archived)
	}
	var url string
	e.svc.DB.R.QueryRow(`SELECT url FROM blog_posts WHERE guid = ?`, sha(prefix+"a")).Scan(&url)
	if url != "http://techblog.test/first" {
		t.Fatalf("new post url %q", url)
	}
}

func TestOlderScanCannotQueueAfterBaseline(t *testing.T) {
	e := newEnv(t)
	b := e.blog(t, store.Blog{Title: "Blog", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml", NotifyEmail: "r@example.com"})
	running := b // loaded before the first check finished
	e.web.Handle("techblog.test/feed.xml",
		testutil.Response{Body: sampleRSS},
		testutil.Response{Body: strings.Replace(sampleRSS, "guid-12345", "older-guid", 1)})
	if n, err := e.svc.Check(context.Background(), b, "en"); err != nil || n != 1 {
		t.Fatalf("first: %d %v", n, err)
	}
	if n, err := e.svc.Check(context.Background(), running, "en"); err != nil || n != 0 {
		t.Fatalf("stale scan: %d %v", n, err)
	}
	if e.jobs(t) != 0 || strings.Join(guids(t, e, b.ID), ",") != "guid-12345" {
		t.Fatalf("jobs=%d guids=%v", e.jobs(t), guids(t, e, b.ID))
	}
}

func TestFailedCheckRecordsTranslatedError(t *testing.T) {
	e := newEnv(t)
	b := e.blog(t, store.Blog{Title: "Blog", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml", NotifyEmail: "r@example.com"})
	e.web.Handle("techblog.test/feed.xml", testutil.Response{Status: 503})
	_, err := e.svc.Check(context.Background(), b, i18n.Locale("pt-BR"))
	var fe *feed.Error
	if !errors.As(err, &fe) {
		t.Fatalf("want feed error, got %v", err)
	}
	got, _ := store.BlogByID(context.Background(), e.svc.DB.R, b.ID)
	if got.LastError.String != i18n.B("pt-BR", "The site returned HTTP :status.", "status", "503") || !got.LastCheckedAt.Valid() || got.BaselinedAt.Valid() {
		t.Fatalf("blog after failure: %+v", got)
	}
}
