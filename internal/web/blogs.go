package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bcosta19/gblog/internal/feed"
	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/validate"
	"github.com/bcosta19/gblog/internal/web/views"
)

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, st *state) {
	ctx := r.Context()
	blogs, err := store.DashboardBlogs(ctx, s.App.DB.R)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	recent, err := store.RecentPosts(ctx, s.App.DB.R, 12)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	stats, err := store.DashboardStats(ctx, s.App.DB.R)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	p := s.page(r, st, "")
	q := r.URL.Query()
	old := st.sess.Old
	form := views.BlogForm{URL: old["url"], NotifyEmail: old["notify_email"], Title: old["title"], Errors: st.sess.Errors["default"]}
	if _, ok := old["notify_email"]; !ok {
		form.NotifyEmail = st.user.Email // alerts go to the owner unless they choose otherwise
	}
	if s, ok := views.SuggestionByKey(q.Get("suggest")); ok {
		form.URL, form.Title = s.URL, s.Title
		if q.Has("notify_email") {
			form.NotifyEmail = q.Get("notify_email")
		}
	}
	mail := views.MailMenu{
		Available:  st.user.IsOwner,
		Errors:     st.sess.Errors["mailSettings"],
		TestErrors: st.sess.Errors["mailTest"],
		Recipient:  old["recipient"],
	}
	if setting, err := store.GetMailSetting(ctx, s.App.DB.R); err == nil {
		mail.FromAddress = setting.FromAddress
	} else if !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, r, st, err)
		return
	}
	if v, ok := old["from_address"]; ok && mail.Errors != nil {
		mail.FromAddress = v
	}
	if id := q.Get("mail_test"); id != "" && len(id) <= 64 {
		mail.TestID = id
		mail.TestStatus = s.mailTestStatus(r, id)
	}
	d := views.Dashboard{
		Page: p, Blogs: blogs, Recent: recent, Stats: stats,
		Success: p.Msg(st.sess.Flash["success"]), Error: p.Msg(st.sess.Flash["error"]), Info: p.Msg(st.sess.Flash["info"]),
		Form: form, Tab: q.Get("tab"),
		Theme:     views.ThemeByKey(cookieValue(r, themeCookie)),
		OwnerDark: cookieValue(r, themeModeCookie) != "light",
		Mail:      mail,
		Now:       time.Now(),
	}
	d.Page.Dark = d.ShowsDark()
	render(w, r, http.StatusOK, views.DashboardPage(d))
}

var httpScheme = regexp.MustCompile(`(?i)^https?://`)

func tooLong(field string, max int) string {
	return "The " + field + " field must not be greater than " + strconv.Itoa(max) + " characters."
}

// storeBlog subscribes to a feed and archives its current posts without notifying.
func (s *Server) storeBlog(w http.ResponseWriter, r *http.Request, st *state) {
	r.ParseForm()
	l := st.l
	rawURL, email, title := formValue(r, "url"), formValue(r, "notify_email"), formValue(r, "title")
	old := map[string]string{"url": rawURL, "notify_email": email, "title": title}
	errs := map[string]string{}
	switch {
	case rawURL == "":
		errs["url"] = i18n.B(l, "Enter the blog or feed URL.")
	case utf8.RuneCountInString(rawURL) > 500:
		errs["url"] = tooLong("url", 500)
	}
	switch {
	case email == "":
		errs["notify_email"] = i18n.B(l, "Enter an email address for notifications.")
	case !validate.Email(email):
		errs["notify_email"] = i18n.B(l, "Enter a valid email address.")
	}
	if utf8.RuneCountInString(title) > 255 {
		errs["title"] = tooLong("title", 255)
	}
	back := back(r)
	if len(errs) > 0 {
		st.sess.WithErrors("default", errs, old)
		redirect(w, r, back)
		return
	}
	if !httpScheme.MatchString(rawURL) {
		rawURL = "https://" + rawURL
	}
	found, err := s.App.Feeds.Discover(r.Context(), rawURL)
	if err != nil {
		st.sess.WithErrors("default", map[string]string{"url": feed.Message(l, err)}, old)
		redirect(w, r, back)
		return
	}
	if title == "" || title == "0" {
		title = found.Title
	}
	site := found.WebsiteURL
	if site == "" {
		site = rawURL
	}
	blog, err := store.CreateBlog(r.Context(), s.App.DB.W, store.Blog{
		Title: title, URL: site, FeedURL: found.FeedURL, NotifyEmail: email, Locale: string(l),
	})
	if errors.Is(err, store.ErrDuplicateSubscription) {
		st.sess.WithErrors("default", map[string]string{"url": i18n.B(l, "This feed is already subscribed for this email address.")}, old)
		redirect(w, r, back)
		return
	}
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	var msg string
	if n, err := s.App.Feeds.Check(r.Context(), blog, l); err == nil {
		msg = i18n.B(l, "Added :blog. Archived posts: :count.", "blog", blog.Title, "count", n)
	} else {
		msg = i18n.B(l, "Added :blog. Its first successful check will archive existing posts.", "blog", blog.Title)
	}
	st.sess.FlashNext("success", msg)
	redirect(w, r, "/")
}

// blogFor loads the blog named in the path, answering 404 when it does not exist.
func (s *Server) blogFor(w http.ResponseWriter, r *http.Request, st *state) (store.Blog, bool) {
	id, ok := pathID(r)
	if !ok {
		s.fail(w, r, st, http.StatusNotFound)
		return store.Blog{}, false
	}
	b, err := store.BlogByID(r.Context(), s.App.DB.R, id)
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, st, http.StatusNotFound)
		return b, false
	}
	if err != nil {
		s.serverError(w, r, st, err)
		return b, false
	}
	return b, true
}

func (s *Server) checkBlog(w http.ResponseWriter, r *http.Request, st *state) {
	b, ok := s.blogFor(w, r, st)
	if !ok {
		return
	}
	n, err := s.App.Feeds.Check(r.Context(), b, st.l)
	switch {
	case err != nil:
		st.sess.FlashNext("error", i18n.B(st.l, "Could not check :blog. :reason", "blog", b.Title, "reason", feed.Message(st.l, err)))
	case n > 0:
		st.sess.FlashNext("success", i18n.B(st.l, "New posts found in :blog: :count.", "blog", b.Title, "count", n))
	default:
		st.sess.FlashNext("info", i18n.B(st.l, "No new posts in :blog.", "blog", b.Title))
	}
	redirect(w, r, back(r))
}

func (s *Server) toggleBlog(w http.ResponseWriter, r *http.Request, st *state) {
	b, ok := s.blogFor(w, r, st)
	if !ok {
		return
	}
	if err := store.SetBlogActive(r.Context(), s.App.DB.W, b.ID, !b.IsActive); err != nil {
		s.serverError(w, r, st, err)
		return
	}
	if b.IsActive {
		st.sess.FlashNext("success", i18n.B(st.l, "Paused :blog.", "blog", b.Title))
	} else {
		st.sess.FlashNext("success", i18n.B(st.l, "Resumed :blog.", "blog", b.Title))
	}
	redirect(w, r, back(r))
}

func (s *Server) deleteBlog(w http.ResponseWriter, r *http.Request, st *state) {
	b, ok := s.blogFor(w, r, st)
	if !ok {
		return
	}
	if err := store.DeleteBlog(r.Context(), s.App.DB.W, b.ID); err != nil {
		s.serverError(w, r, st, err)
		return
	}
	st.sess.FlashNext("success", i18n.B(st.l, "Removed :blog and its history.", "blog", b.Title))
	to := back(r)
	if to != "/" && !strings.HasPrefix(to, "/?") {
		to = "/" // the blog's own page no longer exists
	}
	redirect(w, r, to)
}
