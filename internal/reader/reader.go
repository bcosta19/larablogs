// Package reader fetches an article page through the SSRF guard and extracts readable blocks,
// porting the Laravel ArticleFetcher and ArticleReader.
package reader

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/bcosta19/gblog/internal/safehttp"
)

// Block is one piece of an article: heading, paragraph, list, quote or code.
type Block struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

var (
	ErrUnavailable = errors.New("article content is unavailable")
	ErrNoContent   = errors.New("no readable article content")
)

const (
	maxBytes  = 2 << 20
	maxBlocks = 600
	cacheTTL  = 6 * time.Hour
	cacheSize = 200
)

type entry struct {
	blocks  []Block
	expires time.Time
}

// Reader fetches and caches article blocks.
type Reader struct {
	HTTP *safehttp.Client
	Now  func() time.Time

	mu    sync.Mutex
	cache map[string]entry
}

func New(client *safehttp.Client) *Reader {
	return &Reader{HTTP: client, Now: time.Now, cache: map[string]entry{}}
}

// CacheKey mirrors the Laravel key reader:<sha256(url)>.
func CacheKey(url string) string {
	sum := sha256.Sum256([]byte(url))
	return "reader:" + hex.EncodeToString(sum[:])
}

// Put stores blocks for url (tests seed the cache like the PHP tests did).
func (r *Reader) Put(url string, blocks []Block) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) >= cacheSize {
		now := r.Now()
		for k, e := range r.cache {
			if now.After(e.expires) || len(r.cache) >= cacheSize {
				delete(r.cache, k)
			}
		}
	}
	r.cache[CacheKey(url)] = entry{blocks: blocks, expires: r.Now().Add(cacheTTL)}
}

// Blocks returns the article's blocks, from the cache when fresh. Failures are not cached.
func (r *Reader) Blocks(ctx context.Context, url string) ([]Block, error) {
	r.mu.Lock()
	e, ok := r.cache[CacheKey(url)]
	r.mu.Unlock()
	if ok && r.Now().Before(e.expires) {
		return e.blocks, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := r.HTTP.Get(ctx, url, "text/html,application/xhtml+xml", maxBytes)
	if err != nil {
		return nil, err
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !resp.Successful() || !(strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml+xml")) {
		return nil, ErrUnavailable
	}
	blocks, err := Extract(resp.Body)
	if err != nil {
		return nil, err
	}
	r.Put(url, blocks)
	return blocks, nil
}

var (
	removed    = map[string]bool{"script": true, "style": true, "nav": true, "footer": true, "aside": true, "form": true, "iframe": true, "noscript": true, "button": true}
	blockTypes = map[string]string{"h1": "heading", "h2": "heading", "h3": "heading", "h4": "heading", "p": "paragraph", "li": "list", "blockquote": "quote", "pre": "code"}
	contentCls = []string{"entry-content", "post-content", "article-body"}
	spaces     = regexp.MustCompile(`[ \t\n\v\f\r]+`)
)

// Extract finds the main content (the longest article/main/content candidate, else body)
// and returns up to 600 blocks.
func Extract(page []byte) ([]Block, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, ErrNoContent
	}
	prune(doc)

	var root, body *html.Node
	best := 0
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "body" && body == nil {
				body = n
			}
			if candidate(n) {
				if l := utf8.RuneCountInString(text(n)); l > best {
					root, best = n, l
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if root == nil {
		root = body
	}
	if root == nil {
		return nil, ErrNoContent
	}
	var blocks []Block
	walk(root, &blocks)
	if len(blocks) == 0 {
		return nil, ErrNoContent
	}
	if len(blocks) > maxBlocks {
		blocks = blocks[:maxBlocks]
	}
	return blocks, nil
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func prune(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.ElementNode {
			_, hidden := attr(c, "hidden")
			aria, _ := attr(c, "aria-hidden")
			if removed[c.Data] || hidden || aria == "true" {
				n.RemoveChild(c)
				c = next
				continue
			}
		}
		prune(c)
		c = next
	}
}

func candidate(n *html.Node) bool {
	if n.Data == "article" || n.Data == "main" {
		return true
	}
	if role, _ := attr(n, "role"); role == "main" {
		return true
	}
	class, _ := attr(n, "class")
	for _, c := range contentCls {
		if strings.Contains(class, c) {
			return true
		}
	}
	return false
}

func text(n *html.Node) string {
	var sb strings.Builder
	var rec func(*html.Node)
	rec = func(m *html.Node) {
		if m.Type == html.TextNode {
			sb.WriteString(m.Data)
		}
		for c := m.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return sb.String()
}

func phpTrim(s string) string { return strings.Trim(s, " \t\n\r\x00\x0B") }

func walk(n *html.Node, blocks *[]Block) {
	if n.Type == html.ElementNode {
		if typ, ok := blockTypes[n.Data]; ok {
			var t string
			if n.Data == "pre" {
				t = phpTrim(text(n))
			} else {
				t = phpTrim(spaces.ReplaceAllString(text(n), " "))
			}
			if t != "" {
				*blocks = append(*blocks, Block{Type: typ, Text: t})
			}
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, blocks)
	}
}
