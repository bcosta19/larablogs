package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/bcosta19/gblog/internal/app"
	"github.com/bcosta19/gblog/internal/config"
	lc "github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/testutil"
)

const rss = `<rss version="2.0"><channel><title>Tech</title><item><title>One</title><guid>g1</guid><link>http://techblog.test/1</link></item></channel></rss>`

func newApp(t *testing.T) (*app.App, *testutil.Web) {
	t.Helper()
	web := testutil.NewWeb(t)
	enc, _ := lc.NewEncrypter([]byte(strings.Repeat("k", 32)))
	return app.Assemble(config.Config{Env: "testing", Locale: "en"}, testutil.DB(t), enc, web.Client), web
}

func TestCheckBlogsReport(t *testing.T) {
	a, web := newApp(t)
	ctx := context.Background()
	var out strings.Builder
	if failed, err := a.CheckBlogs(ctx, 0, &out); err != nil || failed != 0 || !strings.Contains(out.String(), "Nenhum blog ativo") {
		t.Fatalf("empty: %d %v %s", failed, err, out.String())
	}

	store.CreateBlog(ctx, a.DB.W, store.Blog{Title: "Tech", URL: "http://techblog.test", FeedURL: "http://techblog.test/feed.xml", NotifyEmail: "cli@example.com", Locale: "en"})
	web.Handle("techblog.test/feed.xml", testutil.Response{Body: rss})
	out.Reset()
	failed, err := a.CheckBlogs(ctx, 0, &out)
	if err != nil || failed != 0 {
		t.Fatalf("check: %d %v", failed, err)
	}
	for _, want := range []string{"Iniciando verificação de 1 blog(s)...", "1 novo(s) artigo(s)", "Verificação concluída! Novos artigos: 1; falhas: 0."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestCheckBlogsCountsFailures(t *testing.T) {
	a, web := newApp(t)
	ctx := context.Background()
	b, _ := store.CreateBlog(ctx, a.DB.W, store.Blog{Title: "Down", URL: "http://down.test", FeedURL: "http://down.test/feed.xml", NotifyEmail: "r@example.com", Locale: "en"})
	store.SetBlogActive(ctx, a.DB.W, b.ID, false)
	web.Handle("down.test/feed.xml", testutil.Response{Status: 503})
	var out strings.Builder
	if failed, _ := a.CheckBlogs(ctx, 0, &out); failed != 0 || !strings.Contains(out.String(), "Nenhum blog ativo") {
		t.Fatalf("paused blogs are skipped by default: %s", out.String())
	}
	out.Reset()
	failed, err := a.CheckBlogs(ctx, b.ID, &out)
	if err != nil || failed != 1 || !strings.Contains(out.String(), "falhas: 1") || !strings.Contains(out.String(), "The site returned HTTP 503.") {
		t.Fatalf("single paused blog: %d %v\n%s", failed, err, out.String())
	}
	got, _ := store.BlogByID(ctx, a.DB.R, b.ID)
	if got.LastError.String != "The site returned HTTP 503." {
		t.Fatalf("last_error %q", got.LastError.String)
	}
}
