package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bcosta19/gblog/internal/testutil"
)

func TestBlogPageListsOnlyItsPostsNewestFirst(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("First blog", "https://first.example", true)
	e.addPost(id, "older", "Older", "https://first.example/older", time.Now().Add(-24*time.Hour))
	e.addPost(id, "newest", "Newest", "https://first.example/newest", time.Now())
	other := e.blog("Other blog", "https://other.example", true)
	e.addPost(other, "other", "Other article", "https://other.example/a", time.Now())

	r := e.get("/blogs/" + itoa(id))
	r.contains(t, "First blog", "Newest", "Older")
	r.lacks(t, "Other article")
	if strings.Index(r.body, "Newest") > strings.Index(r.body, "Older") {
		t.Fatal("posts are not newest first")
	}
	if r := e.get("/blogs/999"); r.status != http.StatusNotFound {
		t.Fatalf("missing blog: %d", r.status)
	}
}

func TestBlogPagePaginates(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("Busy", "https://busy.example", true)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 25; i++ {
		e.addPost(id, "g"+itoa(int64(i)), "Post number "+itoa(int64(i)), "https://busy.example/"+itoa(int64(i)), base.Add(time.Duration(i)*time.Hour))
	}
	first := e.get("/blogs/" + itoa(id))
	first.contains(t, "Post number 24", "1 / 2", "?page=2")
	first.lacks(t, "Post number 4<")
	e.get("/blogs/"+itoa(id)+"?page=2").contains(t, "Post number 4", "Post number 0", "2 / 2")
}

func TestReaderShowsAPublicArticle(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("A blog", "http://news.example", true)
	post := e.addPost(id, "a", "An article", "http://news.example/article", time.Now())
	e.web.Handle("news.example/article", testutil.Response{
		Body:    `<article><h2>Article section</h2><p>Readable content.</p><script>alert(1)</script></article>`,
		Headers: map[string]string{"Content-Type": "text/html"},
	})
	r := e.get("/posts/" + itoa(post) + "/read?size=24")
	r.contains(t, "Article section", "Readable content.", "font-size: 24px", `href="http://news.example/article"`)
	r.lacks(t, "alert(1)")
	e.get("/posts/" + itoa(post) + "/read")
	if e.web.Hits("news.example/article") != 1 {
		t.Fatal("article was not cached")
	}
}

func TestReaderRefusesRedirectsIntoThePrivateNetwork(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("A blog", "http://news.example", true)
	post := e.addPost(id, "p", "Private redirect", "http://news.example/article", time.Now())
	e.web.Handle("news.example/article", testutil.Response{Status: http.StatusFound, Headers: map[string]string{"Location": "http://127.0.0.1/admin"}})
	e.get("/posts/"+itoa(post)+"/read").contains(t, "reader-unavailable")
	if e.web.Hits("news.example/article") != 1 || e.web.TotalHits() != 1 {
		t.Fatal("redirect target was requested")
	}
}

func TestReaderHidesNonHTTPSourceLinks(t *testing.T) {
	e := newEnv(t)
	e.owner()
	id := e.blog("A blog", "http://news.example", true)
	post := e.addPost(id, "j", "Script link", "javascript:alert(1)", time.Now())
	r := e.get("/posts/" + itoa(post) + "/read")
	r.contains(t, "reader-unavailable")
	r.lacks(t, `href="javascript:`)
}
