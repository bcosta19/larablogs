package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/bcosta19/gblog/internal/reader"
	"github.com/bcosta19/gblog/internal/safehttp"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/web/views"
)

const postsPerPage = 20

func (s *Server) blogPosts(w http.ResponseWriter, r *http.Request, st *state) {
	b, ok := s.blogFor(w, r, st)
	if !ok {
		return
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	posts, total, err := store.BlogPostsPage(r.Context(), s.App.DB.R, b.ID, page, postsPerPage)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	d := views.BlogPostsPage{
		Blog:        views.BlogRef{ID: b.ID, Title: b.Title, URL: b.URL},
		Total:       total,
		CurrentPage: page,
		LastPage:    max(1, (total+postsPerPage-1)/postsPerPage),
	}
	for _, p := range posts {
		d.Posts = append(d.Posts, views.PostRef{ID: p.ID, Title: p.Title, URL: p.URL, PublishedAt: p.PublishedAt.Ptr()})
	}
	render(w, r, http.StatusOK, views.BlogPosts(s.page(r, st, b.Title), d))
}

// fontSize reads ?size=, keeping the reader's steps (16 to 28, by 2, default 20).
func fontSize(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil || n < 16 || n > 28 || n%2 != 0 {
		return 20
	}
	return n
}

func (s *Server) readPost(w http.ResponseWriter, r *http.Request, st *state) {
	id, ok := pathID(r)
	if !ok {
		s.fail(w, r, st, http.StatusNotFound)
		return
	}
	post, err := store.PostByID(r.Context(), s.App.DB.R, id)
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, st, http.StatusNotFound)
		return
	}
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	blog, err := store.BlogByID(r.Context(), s.App.DB.R, post.BlogID)
	if err != nil {
		s.serverError(w, r, st, err)
		return
	}
	d := views.ReaderPage{
		Post:     views.PostRef{ID: post.ID, Title: post.Title, URL: post.URL, PublishedAt: post.PublishedAt.Ptr()},
		Blog:     views.BlogRef{ID: blog.ID, Title: blog.Title, URL: blog.URL},
		FontSize: fontSize(r),
	}
	if lower := strings.ToLower(post.URL); strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		d.SourceURL = post.URL
	}
	blocks, err := s.Reader.Blocks(r.Context(), post.URL)
	if err != nil {
		slog.Warn("Article reader could not load content.", "post_id", post.ID, "error_type", errorType(err))
		d.Unavailable = true
	}
	for _, b := range blocks {
		d.Blocks = append(d.Blocks, views.Block{Type: b.Type, Text: b.Text})
	}
	render(w, r, http.StatusOK, views.Reader(s.page(r, st, post.Title), d))
}

// errorType names the failure without logging URLs, addresses or response details.
func errorType(err error) string {
	for _, known := range []error{reader.ErrUnavailable, reader.ErrNoContent, safehttp.ErrInvalidURL, safehttp.ErrInvalidHost,
		safehttp.ErrUnavailable, safehttp.ErrNotPublic, safehttp.ErrTooLarge, safehttp.ErrTimeout, safehttp.ErrTooManyHops,
		safehttp.ErrMissingRedirect, context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return fmt.Sprintf("%T", err)
}
