package feed

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/safehttp"
	"github.com/bcosta19/gblog/internal/store"
)

const (
	accept   = "application/rss+xml,application/atom+xml,application/xml,text/html,application/xhtml+xml"
	maxBytes = 4 << 20

	// KindNotifyPost is the job that emails a new post. Its payload is NotifyPayload.
	KindNotifyPost = "notify_blog_post"
)

type NotifyPayload struct {
	PostID int64 `json:"post_id"`
}

// Enqueuer stores a job with the caller's transaction.
type Enqueuer interface {
	Enqueue(ctx context.Context, tx store.Q, kind string, payload any) error
}

type Service struct {
	HTTP  *safehttp.Client
	DB    *db.DB
	Queue Enqueuer
}

// Discovered describes the feed found for a URL.
type Discovered struct {
	Title      string
	FeedURL    string
	WebsiteURL string
}

var (
	errUnreachable = &Error{Key: "The site could not be reached over public HTTP or HTTPS."}
	errNoFeed      = &Error{Key: "No valid RSS or Atom feed was found."}
	feedType       = regexp.MustCompile(`(?:xml|rss|atom)`)
	feedStart      = regexp.MustCompile(`(?i)^\s*(?:<\?xml\b|<(?:[\w.-]+:)?(?:rss|feed)\b)`)
)

// Message translates a feed error; other errors get the generic message.
func Message(l i18n.Locale, err error) string {
	var fe *Error
	if errors.As(err, &fe) {
		params := make([]any, 0, 2*len(fe.Params))
		for k, v := range fe.Params {
			params = append(params, k, v)
		}
		return i18n.B(l, fe.Key, params...)
	}
	return i18n.B(l, "The feed could not be checked.")
}

func (s *Service) download(ctx context.Context, rawURL string) (*safehttp.Response, error) {
	resp, err := s.HTTP.Get(ctx, rawURL, accept, maxBytes)
	if err != nil {
		return nil, errUnreachable
	}
	if !resp.Successful() {
		return nil, &Error{Key: "The site returned HTTP :status.", Params: map[string]string{"status": strconv.Itoa(resp.Status)}}
	}
	return resp, nil
}

// Discover finds the feed for a blog or feed URL within 20 seconds.
func (s *Service) Discover(ctx context.Context, rawURL string) (Discovered, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	page, err := s.download(ctx, rawURL)
	if err != nil {
		return Discovered{}, err
	}
	pageURL := page.URL
	contentType := strings.ToLower(page.Header.Get("Content-Type"))
	fallback := ""
	if u, err := url.Parse(pageURL); err == nil {
		fallback = u.Hostname()
	}
	if !strings.Contains(contentType, "xhtml") && (feedType.MatchString(contentType) || feedStart.Match(page.Body)) {
		parsed, err := Parse(page.Body, pageURL)
		if err != nil {
			return Discovered{}, err
		}
		return Discovered{Title: or(parsed.Title, fallback), FeedURL: pageURL, WebsiteURL: or(parsed.WebsiteURL, pageURL)}, nil
	}

	var candidates []string
	seen := map[string]bool{}
	add := func(c string) {
		if c != "" && c != pageURL && !seen[c] {
			seen[c] = true
			candidates = append(candidates, c)
		}
	}
	title := ""
	if len(page.Body) > 0 {
		var links []string
		title, links = scanHTML(page.Body, pageURL)
		for _, l := range links {
			if len(candidates) >= 4 {
				break
			}
			add(l)
		}
	}

	prefix := ""
	if u, err := url.Parse(pageURL); err == nil {
		prefix = strings.TrimRight(u.EscapedPath(), "/")
	}
	for _, p := range []string{"/feed", "/rss", "/rss.xml", "/feed.xml", "/atom.xml", "/index.xml"} {
		for _, ref := range []string{prefix + p, p} {
			if c, err := safehttp.Resolve(pageURL, ref); err == nil {
				add(c)
			}
		}
	}

	for _, c := range candidates {
		if ctx.Err() != nil {
			break
		}
		resp, err := s.download(ctx, c)
		if err != nil {
			continue
		}
		parsed, err := Parse(resp.Body, resp.URL)
		if err != nil {
			continue
		}
		return Discovered{Title: or(title, or(parsed.Title, fallback)), FeedURL: resp.URL, WebsiteURL: pageURL}, nil
	}
	return Discovered{}, errNoFeed
}

// scanHTML returns the page title and up to all alternate feed links (resolved against
// <base href>), in document order.
func scanHTML(body []byte, pageURL string) (string, []string) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", nil
	}
	var title *html.Node
	var baseHref string
	baseFound := false
	var linkNodes []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if title == nil {
					title = n
				}
			case "base":
				if !baseFound {
					baseFound = true
					baseHref = attr(n, "href")
				}
			case "link":
				linkNodes = append(linkNodes, n)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	base := pageURL
	if baseHref != "" {
		if b := resolveCandidate(pageURL, baseHref); b != "" {
			base = b
		}
	}
	var links []string
	for _, l := range linkNodes {
		typ := strings.ToLower(attr(l, "type"))
		alternate := false
		for _, r := range strings.Fields(strings.ToLower(attr(l, "rel"))) {
			if r == "alternate" {
				alternate = true
			}
		}
		if alternate && (typ == "application/rss+xml" || typ == "application/atom+xml" || typ == "application/xml" || typ == "text/xml") {
			if c := resolveCandidate(base, attr(l, "href")); c != "" {
				links = append(links, c)
			}
		}
	}
	titleText := ""
	if title != nil {
		titleText = phpTrim(nodeText(title))
	}
	return titleText, links
}

func resolveCandidate(base, href string) string {
	href = phpTrim(href)
	if href == "" {
		return ""
	}
	u, err := safehttp.Resolve(base, href)
	if err != nil {
		return ""
	}
	return u
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(m *html.Node) {
		if m.Type == html.TextNode {
			sb.WriteString(m.Data)
		}
		for c := m.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

// Check fetches a blog's feed and archives new posts. The first successful check of a blog
// only archives its snapshot (baseline); later checks also queue an email per new post, in the
// same transaction. On failure the blog's last_error is recorded in locale l and the error is
// returned.
func (s *Service) Check(ctx context.Context, blog store.Blog, l i18n.Locale) (int, error) {
	n, err := s.check(ctx, blog)
	if err != nil {
		var fe *Error
		if !errors.As(err, &fe) {
			// Not a feed problem (database, queue...): the owner only sees the generic message,
			// so keep the cause in the log.
			slog.Error("feed check failed", "blog_id", blog.ID, "error", err)
		}
		if rerr := store.RecordCheckFailure(context.WithoutCancel(ctx), s.DB.W, blog.ID, Message(l, err)); rerr != nil {
			return 0, errors.Join(err, rerr)
		}
		return 0, err
	}
	return n, nil
}

func (s *Service) check(ctx context.Context, blog store.Blog) (int, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	resp, err := s.download(fetchCtx, blog.FeedURL)
	cancel()
	if err != nil {
		return 0, err
	}
	parsed, err := Parse(resp.Body, resp.URL)
	if err != nil {
		return 0, err
	}

	newPosts := 0
	err = s.DB.Tx(ctx, func(tx *sql.Tx) error {
		current, err := store.BlogByID(ctx, tx, blog.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		// A concurrent check already archived the first snapshot: this older one is not news.
		if !blog.BaselinedAt.Valid() && current.BaselinedAt.Valid() {
			return nil
		}
		shouldNotify := current.BaselinedAt.Valid() && current.IsActive
		legacyShares := map[string]int{}
		for _, it := range parsed.Items {
			if it.LegacyGUID != "" {
				legacyShares[it.LegacyGUID]++
			}
		}
		now := time.Now()
		for _, it := range parsed.Items {
			// Adopt the archived row once when an older parser truncated or derived its ID.
			if it.LegacyGUID != "" {
				exists, err := store.PostExists(ctx, tx, current.ID, it.GUID)
				if err != nil {
					return err
				}
				if !exists {
					onlyURL := ""
					// Several items can share one truncated ID; only the one with the archived link may adopt it.
					if legacyShares[it.LegacyGUID] > 1 {
						onlyURL = it.URL
					}
					if err := store.AdoptLegacyGUID(ctx, tx, current.ID, it.LegacyGUID, it.GUID, onlyURL); err != nil {
						return err
					}
				}
			}
			published := now
			if it.PublishedAt != nil {
				published = *it.PublishedAt
			}
			id, err := store.InsertPostIfMissing(ctx, tx, current.ID, it.GUID, it.Title, it.URL, published)
			if err != nil {
				return err
			}
			if id == 0 {
				continue
			}
			newPosts++
			if shouldNotify {
				if err := s.Queue.Enqueue(ctx, tx, KindNotifyPost, NotifyPayload{PostID: id}); err != nil {
					return err
				}
			}
		}
		return store.RecordCheckSuccess(ctx, tx, current.ID, or(current.Title, parsed.Title))
	})
	if err != nil {
		newPosts = 0
	}
	return newPosts, err
}
