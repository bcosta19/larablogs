package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bcosta19/gblog/internal/testutil"
)

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Tech Blog Exemplo</title>
    <link>http://techblog.exemplo.com</link>
    <item>
      <title>Primeiro Artigo Incrível</title>
      <link>http://techblog.exemplo.com/posts/primeiro</link>
      <guid>guid-12345</guid>
      <pubDate>Sun, 25 Oct 2026 12:00:00 +0000</pubDate>
    </item>
  </channel>
</rss>`

const sampleHTML = `<!DOCTYPE html><html><head><title>Meu Blog de Tecnologia</title>
<link rel="alternate" type="application/rss+xml" title="Feed RSS" href="http://techblog.exemplo.com/feed.xml" />
</head><body><h1>Bem-vindo ao blog</h1></body></html>`

var (
	rssHeaders  = map[string]string{"Content-Type": "application/rss+xml"}
	htmlHeaders = map[string]string{"Content-Type": "text/html; charset=utf-8"}
)

func TestDashboardListsBlogsAndStats(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.blog("Blog de Teste", "https://teste.example", true)
	e.blog("Paused Blog", "https://paused.example", false)
	r := e.get("/")
	if r.status != http.StatusOK {
		t.Fatalf("got %d", r.status)
	}
	r.contains(t, "Blog de Teste", "Paused Blog", "2 registered publications", "1 active")
	e.get("/?tab=posts").contains(t, "No articles archived yet.")
}

func TestStoreDiscoversTheFeedAndArchivesWithoutNotifying(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.web.Handle("techblog.exemplo.com/", testutil.Response{Body: sampleHTML, Headers: htmlHeaders})
	e.web.Handle("techblog.exemplo.com/feed.xml", testutil.Response{Body: sampleRSS, Headers: rssHeaders})

	r := e.post("/blogs", url.Values{"url": {"http://techblog.exemplo.com"}, "notify_email": {"leitor@exemplo.com"}, "title": {""}})
	r.redirectsTo(t, "/")
	e.follow(r).contains(t, "Added Meu Blog de Tecnologia. Archived posts: 1.", "Primeiro Artigo Incrível")
	if n := e.count(`SELECT COUNT(*) FROM blogs WHERE feed_url = 'http://techblog.exemplo.com/feed.xml' AND notify_email = 'leitor@exemplo.com' AND locale = 'en'`); n != 1 {
		t.Fatal("blog not stored")
	}
	if n := e.count(`SELECT COUNT(*) FROM blog_posts WHERE guid = 'guid-12345'`); n != 1 {
		t.Fatal("baseline post not archived")
	}
	if n := e.count(`SELECT COUNT(*) FROM go_jobs`); n != 0 {
		t.Fatalf("baseline queued %d jobs", n)
	}
}

func TestStoreAddsHTTPSAndKeepsTheGivenTitle(t *testing.T) {
	e := newEnv(t)
	e.owner()
	// Without a scheme the URL becomes https://, which the fake web cannot serve: the error is
	// the translated "unreachable" message and nothing is stored.
	r := e.post("/blogs", url.Values{"url": {"techblog.exemplo.com"}, "notify_email": {"leitor@exemplo.com"}, "title": {"Mine"}})
	page := e.follow(r)
	page.contains(t, "The site could not be reached over public HTTP or HTTPS.", `value="techblog.exemplo.com"`, `value="Mine"`)
	if e.count(`SELECT COUNT(*) FROM blogs`) != 0 {
		t.Fatal("blog stored")
	}
}

func TestFeedValidationMessagesUseTheRequestLanguage(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.lang = "fr"
	r := e.post("/blogs", url.Values{"notify_email": {"not-an-email"}})
	e.follow(r).contains(t, "Saisissez l’URL du blog ou du flux.", "Saisissez une adresse e-mail valide.")
}

func TestNonPublicFeedURLsAreRejectedWithoutRequests(t *testing.T) {
	e := newEnv(t)
	e.owner()
	r := e.post("/blogs", url.Values{"url": {"http://127.0.0.1/feed"}, "notify_email": {"reader@example.com"}})
	e.follow(r).contains(t, "The site could not be reached over public HTTP or HTTPS.")
	if e.web.TotalHits() != 0 || e.count(`SELECT COUNT(*) FROM blogs`) != 0 {
		t.Fatal("private address was requested or stored")
	}
}

func TestCheckQueuesANewPostOnce(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("Tech Blog Exemplo", "http://techblog.exemplo.com", true)
	e.exec(`UPDATE blogs SET baselined_at = '2026-10-01 00:00:00' WHERE id = ?`, id)
	e.addPost(id, "guid-12345", "Primeiro Artigo Incrível", "http://techblog.exemplo.com/posts/primeiro", time.Now().Add(-24*time.Hour))
	updated := strings.Replace(sampleRSS, "</channel>", `<item><title>Segundo Artigo Fresquinho</title>
		<link>http://techblog.exemplo.com/posts/segundo</link><guid>guid-67890</guid>
		<pubDate>Mon, 26 Oct 2026 01:00:00 -0300</pubDate></item></channel>`, 1)
	e.web.Handle("techblog.exemplo.com/feed.xml", testutil.Response{Body: updated, Headers: rssHeaders})

	path := "/blogs/" + itoa(id) + "/check"
	r := e.post(path, url.Values{})
	r.redirectsTo(t, "/")
	e.follow(r).contains(t, "New posts found in Tech Blog Exemplo: 1.")
	e.follow(e.post(path, url.Values{})).contains(t, "No new posts in Tech Blog Exemplo.")
	if n := e.count(`SELECT COUNT(*) FROM go_jobs`); n != 1 {
		t.Fatalf("jobs: %d", n)
	}
	if n := e.count(`SELECT COUNT(*) FROM blog_posts WHERE guid = 'guid-67890' AND CAST(published_at AS TEXT) = '2026-10-26 04:00:00'`); n != 1 {
		t.Fatal("new post not stored in UTC")
	}
}

func TestFailedFirstCheckStaysABaselineAndDuplicatesAreRejected(t *testing.T) {
	e := newEnv(t)
	e.owner()
	e.web.Handle("techblog.exemplo.com/feed.xml",
		testutil.Response{Body: sampleRSS, Headers: rssHeaders},
		testutil.Response{Status: http.StatusServiceUnavailable},
		testutil.Response{Body: sampleRSS},
		testutil.Response{Body: sampleRSS, Headers: rssHeaders})
	input := url.Values{"url": {"http://techblog.exemplo.com/feed.xml"}, "notify_email": {"reader@example.com"}}

	e.follow(e.post("/blogs", input)).contains(t, "Added Tech Blog Exemplo. Its first successful check will archive existing posts.")
	if e.count(`SELECT COUNT(*) FROM blogs WHERE baselined_at IS NULL`) != 1 {
		t.Fatal("blog should not be baselined yet")
	}
	e.follow(e.post("/blogs/1/check", url.Values{})).contains(t, "New posts found in Tech Blog Exemplo: 1.")
	if e.count(`SELECT COUNT(*) FROM blogs WHERE baselined_at IS NOT NULL`) != 1 || e.count(`SELECT COUNT(*) FROM go_jobs`) != 0 {
		t.Fatal("first successful check must baseline without notifying")
	}
	input.Set("url", "HTTP://techblog.exemplo.com:80/feed.xml#latest")
	e.follow(e.post("/blogs", input)).contains(t, "This feed is already subscribed for this email address.")
	if e.count(`SELECT COUNT(*) FROM blogs`) != 1 {
		t.Fatal("duplicate stored")
	}
}

func TestCheckFailureIsFlashedAsAnError(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("Broken", "http://broken.example", true)
	e.web.Handle("broken.example/feed.xml", testutil.Response{Status: http.StatusServiceUnavailable})
	e.follow(e.post("/blogs/"+itoa(id)+"/check", url.Values{})).contains(t, "Could not check Broken. The site returned HTTP 503.")
}

func TestToggleAndDelete(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("Blog Ativo", "https://ativo.example", true)
	post := e.addPost(id, "temp-1", "Post Temp", "https://ativo.example/1", time.Now())

	e.follow(e.post("/blogs/"+itoa(id)+"/toggle", url.Values{})).contains(t, "Paused Blog Ativo.")
	if e.count(`SELECT is_active FROM blogs WHERE id = ?`, id) != 0 {
		t.Fatal("not paused")
	}
	e.follow(e.post("/blogs/"+itoa(id)+"/toggle", url.Values{})).contains(t, "Resumed Blog Ativo.")
	if e.count(`SELECT is_active FROM blogs WHERE id = ?`, id) != 1 {
		t.Fatal("not resumed")
	}
	r := e.do("POST", "/blogs/"+itoa(id)+"/delete", url.Values{}, map[string]string{"Referer": e.http.URL + "/blogs/" + itoa(id)})
	r.redirectsTo(t, "/")
	e.follow(r).contains(t, "Removed Blog Ativo and its history.")
	if e.count(`SELECT COUNT(*) FROM blogs`) != 0 || e.count(`SELECT COUNT(*) FROM blog_posts WHERE id = ?`, post) != 0 {
		t.Fatal("blog or posts left behind")
	}
	if r := e.post("/blogs/999/toggle", url.Values{}); r.status != http.StatusNotFound {
		t.Fatalf("missing blog: %d", r.status)
	}
}

func TestUndeliveredAlertsAreReported(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("Blog", "https://blog.example", true)
	post := e.addPost(id, "new", "New post", "https://blog.example/post", time.Now())
	e.exec(`UPDATE blog_posts SET notification_error = 'Article notification could not be delivered.' WHERE id = ?`, post)
	r := e.get("/")
	r.contains(t, `data-test="failed-notifications"`, "1 new article alert(s) could not be delivered.")
	e.get("/?tab=posts").contains(t, `data-test="notification-failed"`)
}

func TestFlashesShowOnlyOnce(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("Once", "https://once.example", true)
	e.follow(e.post("/blogs/"+itoa(id)+"/toggle", url.Values{})).contains(t, "Paused Once.")
	e.get("/").lacks(t, "Paused Once.")
}

func TestTheFormDefaultsToTheOwnerEmailAndSuggestionsKeepIt(t *testing.T) {
	e := newEnv(t)
	e.owner()
	page := e.get("/")
	page.contains(t, `name="notify_email" value="owner@example.com"`, `<html lang="en" class="dark"`, `data-test="suggest-laravel-news"`)
	s := e.get("/?url=&notify_email=alerts%40example.com&title=&suggest=laravel-news")
	s.contains(t, `name="url" value="https://laravel-news.com"`, `name="title" value="Laravel News"`, `name="notify_email" value="alerts@example.com"`)
	e.get("/?suggest=unknown&url=x").contains(t, `name="url" value=""`)
}
