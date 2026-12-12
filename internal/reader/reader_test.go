package reader

import (
	"context"
	"strings"
	"testing"

	"github.com/bcosta19/gblog/internal/testutil"
)

const article = `<!DOCTYPE html><html><head><title>t</title><script>evil()</script></head><body>
<nav><p>Menu item</p></nav>
<div class="sidebar"><p>short</p></div>
<article>
  <h1>Title   here</h1>
  <p>First
     paragraph.</p>
  <p hidden>Hidden text</p>
  <div aria-hidden="true"><p>Also hidden</p></div>
  <ul><li>One</li><li>Two</li></ul>
  <blockquote>Quoted</blockquote>
  <pre>  code
    indented</pre>
  <form><p>form text</p></form>
  <p>   </p>
</article>
<footer><p>Footer</p></footer>
</body></html>`

func TestExtract(t *testing.T) {
	blocks, err := Extract([]byte(article))
	if err != nil {
		t.Fatal(err)
	}
	want := []Block{
		{"heading", "Title here"}, {"paragraph", "First paragraph."}, {"list", "One"}, {"list", "Two"},
		{"quote", "Quoted"}, {"code", "code\n    indented"},
	}
	if len(blocks) != len(want) {
		t.Fatalf("got %+v", blocks)
	}
	for i := range want {
		if blocks[i] != want[i] {
			t.Errorf("block %d: got %+v, want %+v", i, blocks[i], want[i])
		}
	}
}

func TestExtractPicksLongestCandidateAndFallsBackToBody(t *testing.T) {
	blocks, _ := Extract([]byte(`<main><p>short</p></main><div class="x post-content y"><p>a much longer paragraph</p></div>`))
	if len(blocks) != 1 || blocks[0].Text != "a much longer paragraph" {
		t.Fatalf("got %+v", blocks)
	}
	blocks, _ = Extract([]byte(`<body><p>only body</p></body>`))
	if len(blocks) != 1 || blocks[0].Text != "only body" {
		t.Fatalf("body fallback: %+v", blocks)
	}
	if _, err := Extract([]byte(`<body><div>no blocks</div></body>`)); err != ErrNoContent {
		t.Fatalf("want ErrNoContent, got %v", err)
	}
	many := "<article>" + strings.Repeat("<p>x</p>", 700) + "</article>"
	if blocks, _ := Extract([]byte(many)); len(blocks) != 600 {
		t.Fatalf("limit: %d", len(blocks))
	}
}

func TestBlocksFetchesAndCaches(t *testing.T) {
	web := testutil.NewWeb(t)
	web.Handle("news.test/a", testutil.Response{Body: article, Headers: map[string]string{"Content-Type": "text/html; charset=utf-8"}})
	web.Handle("news.test/json", testutil.Response{Body: `{}`, Headers: map[string]string{"Content-Type": "application/json"}})
	r := New(web.Client)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if blocks, err := r.Blocks(ctx, "http://news.test/a"); err != nil || len(blocks) != 6 {
			t.Fatalf("fetch %d: %v %v", i, blocks, err)
		}
	}
	if web.Hits("news.test/a") != 1 {
		t.Fatalf("cache missed: %d hits", web.Hits("news.test/a"))
	}
	if _, err := r.Blocks(ctx, "http://news.test/json"); err != ErrUnavailable {
		t.Fatalf("non-HTML: %v", err)
	}
	if _, err := r.Blocks(ctx, "http://127.0.0.1/a"); err == nil {
		t.Fatal("private address must be refused")
	}
}

func TestExtractDecodesEntitiesAndDropsInlineScripts(t *testing.T) {
	blocks, err := Extract([]byte(`<html><body><nav><p>Navigation</p></nav><article><h2>Olá &amp; hello</h2><p>Real <strong>article</strong> text<script>alert(1)</script>.</p><pre>first
second</pre></article></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if blocks[0].Text != "Olá & hello" || blocks[1].Text != "Real article text." || blocks[2].Text != "first\nsecond" {
		t.Fatalf("got %+v", blocks)
	}
}

func TestBlocksRefusesNonPublicTargets(t *testing.T) {
	r := New(testutil.NewWeb(t).Client)
	for _, u := range []string{"http://127.0.0.1", "http://10.0.0.1", "http://100.64.0.1", "http://[::1]", "http://[::ffff:127.0.0.1]",
		"file:///etc/passwd", "https://user:pass@example.com", "http://192.168.1.1:8080"} {
		if _, err := r.Blocks(context.Background(), u); err == nil {
			t.Errorf("%s was fetched", u)
		}
	}
}
