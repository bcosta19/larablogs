//go:build browser

// Browser tests drive headless Chromium against the real handlers (go test -tags browser).
// They started as a port of the Laravel app's Dusk suite (tests/Browser/LarablogsTest.php).
package web

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/bcosta19/gblog/internal/testutil"
)

type browser struct {
	*env
	ctx context.Context
}

const step = 30 * time.Second

func newBrowser(t *testing.T, signedIn bool) *browser {
	t.Helper()
	if _, err := exec.LookPath("chromium"); err != nil {
		if _, err := exec.LookPath("google-chrome"); err != nil {
			t.Skip("no Chromium or Chrome installed")
		}
	}
	e := newEnv(t)
	// CI runners have no session bus: without this, Chrome retries dbus and can
	// stall before answering (observed: ErrStartTimeout on a cold first launch).
	// The start timeout is raised above chromedp's 30s for the same slow runners.
	allocOpts := append(slices.Clone(chromedp.DefaultExecAllocatorOptions[:]),
		chromedp.StartTimeout(2*time.Minute),
		chromedp.Env("DBUS_SESSION_BUS_ADDRESS=/dev/null"),
	)
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), allocOpts...)
	ctx, cancelCtx := chromedp.NewContext(alloc)
	t.Cleanup(func() { cancelCtx(); cancelAlloc() })
	// The first call starts the browser; it must not carry a timeout.
	if err := chromedp.Do(ctx); err != nil {
		t.Fatal(err)
	}

	// Fixtures: two blogs and an article the reader can fetch from the fake web.
	reader := e.blog("Reader fixture", "http://reader.example", true)
	e.addPost(reader, "fixture", "An article for reading", "http://reader.example/article", time.Now())
	other := e.blog("Other blog", "http://other.example", true)
	e.addPost(other, "other", "Other blog article", "http://other.example/article", time.Now().Add(-time.Hour))
	e.web.Handle("reader.example/article", testutil.Response{
		Body:    `<article><h1>An article for reading</h1><p>This is the isolated reader content.</p></article>`,
		Headers: map[string]string{"Content-Type": "text/html"},
	})

	b := &browser{env: e, ctx: ctx}
	if signedIn {
		id := e.user("browser@example.com", "browser-fixture-password", true, false)
		e.actingAs(id)
		u, _ := url.Parse(e.http.URL)
		var token string
		for _, c := range e.client.Jar.Cookies(u) {
			if c.Name == sessionCookie {
				token = c.Value
			}
		}
		httpOnly := true
		if _, err := chromedp.Call(ctx, network.SetCookie, network.SetCookieParams{
			Name: sessionCookie, Value: token, URL: e.http.URL, HTTPOnly: &httpOnly,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func (b *browser) run(actions ...chromedp.Action[chromedp.Void]) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, step)
	defer cancel()
	if err := chromedp.Do(ctx, actions...); err != nil {
		b.t.Fatalf("%v\npage: %s", err, b.snapshot())
	}
}

func (b *browser) visit(path string) { b.run(chromedp.Navigate(b.http.URL + path)) }

// waitFor waits until sel matches a rendered element. It polls in the page like until does:
// chromedp's WaitVisible tracks DOM nodes, and after an hx-boost swap replaced the body it
// timed out on CI with the element already on screen.
func (b *browser) waitFor(sel string) {
	b.t.Helper()
	b.until(fmt.Sprintf(`(() => {
		const el = document.querySelector(%q);
		if (!el) return false;
		const r = el.getBoundingClientRect(), s = getComputedStyle(el);
		return r.width > 0 && r.height > 0 && s.visibility !== 'hidden';
	})()`, sel))
}

type clickPoint struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Hit bool    `json:"hit"`
}

// click presses the real mouse at the element's centre, but only once the
// centre is verified to hit the element. A bare coordinate click proved
// flaky on CI Chrome: layout can shift between measuring the target and
// dispatching the mouse, and the click is lost entirely (no navigation,
// observed with the tab anchors under hx-boost). Waiting for the fonts
// settles that shift; if the hit test still fails, fall back to a DOM
// click, which htmx's delegated handlers and form submission still answer.
// The caller's next wait asserts the outcome either way.
func (b *browser) click(sel string) {
	b.t.Helper()
	b.waitFor(sel)
	b.until("document.fonts.status === 'loaded'")
	for range 5 {
		p := evalAs[clickPoint](b, fmt.Sprintf(`(() => {
			const el = document.querySelector(%q);
			if (!el) return {x: 0, y: 0, hit: false};
			el.scrollIntoView({block: 'center', inline: 'center'});
			const r = el.getBoundingClientRect();
			const x = r.left + r.width / 2, y = r.top + r.height / 2;
			const top = document.elementFromPoint(x, y);
			return {x, y, hit: !!top && (top === el || el.contains(top))};
		})()`, sel))
		if p.Hit {
			b.run(chromedp.MouseClickXY(p.X, p.Y))
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	evalAs[bool](b, fmt.Sprintf(`document.querySelector(%q).click()`, sel))
}

// clickAndLoad clicks something that loads a new page and waits until that page has replaced the
// current one. Waiting for text instead is not enough when the old page already shows it (the
// browser's own language is often the one being picked), and the next click would then land on a
// page that is going away.
func (b *browser) clickAndLoad(sel string) {
	b.t.Helper()
	evalAs[bool](b, `(document.documentElement.dataset.stale = '1', true)`)
	b.click(sel)
	b.until(`document.readyState === 'complete' && !document.documentElement.dataset.stale`)
}

func hook(name string) string { return `[data-test="` + name + `"]` }

// until waits for a JavaScript condition to become true.
// A navigation during the wait (form posts, htmx refreshes) ends the poll with an error; the
// wait then starts again on the new page.
func (b *browser) until(expr string) {
	b.t.Helper()
	deadline := time.Now().Add(step)
	for {
		ctx, cancel := context.WithDeadline(b.ctx, deadline)
		_, err := chromedp.Run(ctx, chromedp.Poll[chromedp.Void](expr, chromedp.WithPollingTimeout(time.Until(deadline))))
		cancel()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("waiting for %s: %v\npage: %s", expr, err, b.snapshot())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// snapshot is a best-effort dump of where the page is when a wait times out,
// so a CI flake shows whether navigation happened instead of only the timeout.
func (b *browser) snapshot() string {
	ctx, cancel := context.WithTimeout(b.ctx, 5*time.Second)
	defer cancel()
	s, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.href + ' | ' + (document.body ? document.body.innerText.slice(0, 2000) : '<no body>')`))
	if err != nil {
		return fmt.Sprintf("<unavailable: %v>", err)
	}
	return s
}

func (b *browser) waitText(text string) {
	b.t.Helper()
	b.until(fmt.Sprintf("document.body && document.body.innerText.includes(%q)", text))
}

func evalAs[T any](b *browser, expr string) T {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, step)
	defer cancel()
	v, err := chromedp.Run(ctx, chromedp.Evaluate[T](expr))
	if err != nil {
		b.t.Fatal(err)
	}
	return v
}

func (b *browser) seesText(text string) bool {
	return evalAs[bool](b, fmt.Sprintf("document.body.innerText.includes(%q)", text))
}

// selectOption changes a select like a person would, firing the change event htmx listens to.
func (b *browser) selectOption(sel, value string) {
	evalAs[bool](b, fmt.Sprintf(`(() => { const s = document.querySelector(%q); s.value = %q; s.dispatchEvent(new Event('change', {bubbles: true})); return true })()`, sel, value))
}

func (b *browser) value(sel string) string {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, step)
	defer cancel()
	v, err := chromedp.Run(ctx, chromedp.Value(chromedp.CSS(sel)))
	if err != nil {
		b.t.Fatal(err)
	}
	return v
}

func (b *browser) typeInto(sel string, text string) {
	b.run(chromedp.SetValue(chromedp.CSS(sel), ""), chromedp.SendKeys(chromedp.CSS(sel), text))
}

// setLocale picks a language and waits for the page the server refreshes into.
func (b *browser) setLocale(l string) {
	b.t.Helper()
	b.waitFor(hook("locale-select"))
	if evalAs[string](b, "document.documentElement.lang") == l {
		return
	}
	b.selectOption(hook("locale-select"), l)
	b.until(fmt.Sprintf("document.readyState === 'complete' && document.documentElement.lang === %q", l))
}

func TestBrowserHomepageLoadsWithHtmx(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("input-url"))
	b.waitText("gblog")
	b.waitFor(hook("input-email"))
	if !evalAs[bool](b, `typeof htmx === 'object'`) {
		t.Fatal("htmx did not load (CSP or asset path)")
	}
}

func TestBrowserDarkModeIsDefaultAndToggles(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("theme-toggle"))
	b.until(`document.documentElement.classList.contains('dark')`)
	b.click(hook("theme-toggle"))
	b.until(`!document.documentElement.classList.contains('dark')`)
	b.waitFor(hook("theme-toggle"))
	b.click(hook("theme-toggle"))
	b.until(`document.documentElement.classList.contains('dark')`)
}

func TestBrowserSwitchesLanguages(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("locale-select"))
	for _, c := range []struct{ l, heading, button string }{
		{"en", "Subscribe a new publication", "Add to Registry"},
		{"es", "Inscribir nueva publicación", "Agregar al Registro"},
		{"pt-BR", "Inscrever nova publicação", "Adicionar ao Registro"},
	} {
		b.setLocale(c.l)
		b.waitText(c.heading)
		b.until(fmt.Sprintf("document.body.innerText.toLowerCase().includes(%q)", strings.ToLower(c.button)))
	}
}

func TestBrowserAlternateThemesFollowTheLanguageAndKeepTheirPalette(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("design-menu"))
	b.click(hook("design-menu"))
	b.click(hook("design-submenu"))
	b.selectOption(hook("design-select"), "bento")
	b.until(`document.querySelector('[data-test="theme-toggle"]') === null`)
	b.setLocale("en")
	b.waitText("Subscribe a new publication")
	b.waitText("Registered Publications")
	if evalAs[bool](b, `document.documentElement.classList.contains('dark')`) {
		t.Fatal("bento must stay light")
	}
	b.setLocale("de")
	b.waitText("Neue Publikation abonnieren")
}

func TestBrowserEachTabShowsOnlyItsList(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("locale-select"))
	b.setLocale("en")
	b.waitText("Check now")
	if b.seesText("Read article →") {
		t.Fatal("posts shown on the blogs tab")
	}
	b.click(hook("tab-posts"))
	b.waitText("Read article →")
	if b.seesText("Check now") {
		t.Fatal("blogs shown on the posts tab")
	}
	b.click(hook("tab-blogs"))
	b.waitText("Check now")
}

func TestBrowserRecipientDefaultsToTheOwnerAndSuggestionsKeepIt(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("input-email"))
	if v := b.value(hook("input-email")); v != "browser@example.com" {
		t.Fatalf("default recipient %q", v)
	}
	b.typeInto(hook("input-email"), "alerts@example.com")
	b.click(hook("suggest-laravel-news"))
	b.until(`document.querySelector('[data-test="input-url"]').value === 'https://laravel-news.com'`)
	if b.value(hook("input-title")) != "Laravel News" || b.value(hook("input-email")) != "alerts@example.com" {
		t.Fatalf("suggestion lost input: %q %q", b.value(hook("input-title")), b.value(hook("input-email")))
	}
}

func TestBrowserThemeSelectionAppliesAndSurvivesAReload(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("design-menu"))
	b.click(hook("design-menu"))
	b.click(hook("design-submenu"))
	b.selectOption(hook("design-select"), "terminal")
	b.waitText("REGISTER_FEED_TARGET")
	b.run(chromedp.Reload())
	b.waitText("REGISTER_FEED_TARGET")
	b.click(hook("design-menu"))
	b.click(hook("design-submenu"))
	b.selectOption(hook("design-select"), "editorial")
	b.waitFor(hook("blog-initial"))
}

func TestBrowserEditorialShowsInitialsWithoutRemoteIcons(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitText("Reader fixture")
	initials := evalAs[string](b, `[...document.querySelectorAll('[data-test="blog-initial"]')].map(e => e.textContent).join('')`)
	if !strings.Contains(initials, "R") || !strings.Contains(initials, "O") {
		t.Fatalf("initials %q", initials)
	}
	if evalAs[int](b, `document.querySelectorAll('img[src^="http"]').length`) != 0 {
		t.Fatal("remote images requested")
	}
}

func TestBrowserOwnerConfiguresEmailWithoutSeeingTheKey(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("design-menu"))
	b.setLocale("en")
	b.click(hook("design-menu"))
	b.click(hook("mail-menu"))
	b.typeInto("#mail-recipient", "recipient@example.com")
	b.click(hook("mail-test"))
	b.waitText("Save your email settings before sending a test.")
	b.typeInto("#mail-key", "browser-test-key")
	b.typeInto("#mail-from", "reader@example.com")
	b.click(hook("mail-save"))
	b.waitText("Email settings saved.")
	b.run(chromedp.Reload())
	b.waitFor(hook("design-menu"))
	b.click(hook("design-menu"))
	b.click(hook("mail-menu"))
	if b.value("#mail-from") != "reader@example.com" || b.value("#mail-key") != "" {
		t.Fatalf("from %q key %q", b.value("#mail-from"), b.value("#mail-key"))
	}
}

func TestBrowserFollowsAQueuedTestUntilItFinishes(t *testing.T) {
	b := newBrowser(t, true)
	e := b.env
	e.exec(`INSERT INTO mail_test_results (id, status, created_at, updated_at) VALUES ('browser-test', 'pending', ?, ?)`,
		time.Now().UTC().Format("2006-01-02 15:04:05"), time.Now().UTC().Format("2006-01-02 15:04:05"))
	b.visit("/")
	b.waitFor(hook("locale-select"))
	b.setLocale("en")
	b.visit("/?mail_test=browser-test#mail")
	b.waitText("Sending...")
	e.exec(`UPDATE mail_test_results SET status = 'sent' WHERE id = 'browser-test'`)
	b.waitText("Email sent.")
}

func TestBrowserBlogNavigationOpensTheInternalReader(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitText("Reader fixture")
	b.click(`a[href="/blogs/1"]`)
	b.until(`location.pathname === '/blogs/1' && document.querySelector('.blog-posts-list') !== null`)
	b.waitText("An article for reading")
	if b.seesText("Other blog article") {
		t.Fatal("other blog's post listed")
	}
	b.click(`.blog-posts-list a[href="/posts/1/read"]`)
	b.waitFor(hook("article-content"))
	path := evalAs[string](b, `location.pathname`)
	if path != "/posts/1/read" {
		t.Fatalf("path %q", path)
	}
	b.waitText("This is the isolated reader content.")
}

func TestBrowserFailedAlertsAreShown(t *testing.T) {
	b := newBrowser(t, true)
	b.exec(`UPDATE blog_posts SET notification_error = 'Article notification could not be delivered.' WHERE guid = 'fixture'`)
	b.visit("/")
	b.waitFor(hook("locale-select"))
	b.setLocale("en")
	b.waitText("1 new article alert(s) could not be delivered.")
	b.waitFor(hook("failed-notifications"))
	b.click(hook("tab-posts"))
	b.waitFor(hook("notification-failed"))
}

func TestBrowserFirstLoginRequiresChangingTheTemporaryPassword(t *testing.T) {
	b := newBrowser(t, false)
	b.user("temporary@example.com", "temporary-fixture-password", true, true)
	b.visit("/account/password")
	b.waitFor("#login-email")
	b.typeInto("#login-email", "temporary@example.com")
	b.typeInto("#login-password", "temporary-fixture-password")
	b.click(hook("login-submit"))
	b.waitFor("#current-password")
	b.typeInto("#current-password", "temporary-fixture-password")
	b.typeInto("#new-password", "new-browser-fixture-password")
	b.typeInto("#confirm-password", "new-browser-fixture-password")
	b.click(hook("password-submit"))
	b.waitFor(hook("design-menu"))
	path := evalAs[string](b, `location.pathname`)
	if path != "/" {
		t.Fatalf("path %q", path)
	}
}

func TestBrowserRemovesABlogAfterConfirmation(t *testing.T) {
	b := newBrowser(t, true)
	b.visit("/")
	b.waitFor(hook("locale-select"))
	b.setLocale("en")
	b.click(hook("remove-1"))
	b.waitFor(hook("confirm-remove-1"))
	b.click(hook("confirm-remove-1"))
	b.waitText("Removed Reader fixture and its history.")
	if b.count(`SELECT COUNT(*) FROM blogs WHERE id = 1`) != 0 {
		t.Fatal("blog not removed")
	}
}

// Without JavaScript the pages still work: forms post and redirect, and the language picker
// has its own apply button.
func TestBrowserWorksWithoutJavaScript(t *testing.T) {
	b := newBrowser(t, true)
	if _, err := chromedp.Call(b.ctx, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true}); err != nil {
		t.Fatal(err)
	}
	b.visit("/")
	b.waitFor(hook("locale-select"))
	b.run(chromedp.SetValue(chromedp.CSS(hook("locale-select")), "en"))
	b.clickAndLoad(`form[action="/preferences"] noscript button, form[action="/preferences"] button[type="submit"]`)
	b.waitText("Subscribe a new publication")
	b.click(hook("toggle-1"))
	b.waitText("Paused Reader fixture.")
	b.click(hook("remove-2"))
	b.click(hook("confirm-remove-2"))
	b.waitText("Removed Other blog and its history.")
}
