// Package feed discovers, parses and checks RSS/Atom feeds.
//
// The parser is a line-by-line port of the Laravel FeedParser. Post identity (guid and
// legacy_guid) must come out byte-for-byte identical: a different guid would make every
// archived post look new and send it by email again. The golden tests compare this code
// with the PHP parser's output.
package feed

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/bcosta19/gblog/internal/safehttp"
)

const (
	atomNS = "http://www.w3.org/2005/Atom"
	dcNS   = "http://purl.org/dc/elements/1.1/"
)

// Item is one entry of a parsed feed.
type Item struct {
	GUID        string
	LegacyGUID  string // "" when it equals GUID (PHP null)
	Title       string
	URL         string
	PublishedAt *time.Time
}

// Parsed is a parsed feed.
type Parsed struct {
	Title      string
	WebsiteURL string
	Items      []Item
}

// Error is a user-facing feed problem; Key is the translation key of the message.
type Error struct {
	Key    string
	Params map[string]string
}

func (e *Error) Error() string {
	msg := e.Key
	for k, v := range e.Params {
		msg = strings.ReplaceAll(msg, ":"+k, v)
	}
	return msg
}

var (
	errMalformed = &Error{Key: "Malformed feed XML."}
	errNotFeed   = &Error{Key: "The document is not an RSS or Atom feed."}
)

// Parse parses an RSS 2.0 or Atom document fetched from feedURL.
func Parse(data []byte, feedURL string) (*Parsed, error) {
	data = []byte(phpTrim(string(data)))
	if len(data) == 0 {
		return nil, errMalformed
	}
	root, err := parseXML(data)
	if err != nil {
		return nil, errMalformed
	}
	atom := root.name.Local == "feed" && root.name.Space == atomNS
	var channel *node
	switch {
	case atom:
		channel = root
	case root.name.Local == "rss":
		channel = root.child("channel")
	}
	if channel == nil {
		return nil, errNotFeed
	}

	_, siteURL := link(channel, atom, feedURL)
	itemName := "item"
	if atom {
		itemName = "entry"
	}
	var items []Item
	for _, it := range channel.children {
		if !it.element() || it.name.Space != channel.name.Space || it.name.Local != itemName {
			continue
		}
		title := text(it, "title")
		if title == "" {
			continue
		}
		raw, itemURL := link(it, atom, feedURL)
		var id, date string
		if atom {
			id = text(it, "id")
			date = or(text(it, "published"), text(it, "updated"))
		} else {
			id = text(it, "guid")
			date = text(it, "pubDate")
			if !truthy(date) {
				date = phpTrim(it.firstDescendantNS(dcNS, "date").textContent())
			}
		}

		legacy := or(id, or(raw, md5hex(title)))
		guid := or(id, raw)
		if guid == "" {
			var description string
			if atom {
				description = or(text(it, "summary"), text(it, "content"))
			} else {
				description = text(it, "description")
			}
			guid = "sha256:" + sha256hex(title+"\x00"+date+"\x00"+description)
		} else if len(guid) > 250 {
			guid = "sha256:" + sha256hex(guid)
		}
		item := Item{GUID: guid, Title: title, PublishedAt: parseDate(date)}
		if guid != legacy {
			item.LegacyGUID = substr(legacy, 250)
		}
		item.URL = or(itemURL, or(webURL(id, it, feedURL, true), or(siteURL, feedURL)))
		items = append(items, item)
	}
	return &Parsed{Title: text(channel, "title"), WebsiteURL: siteURL, Items: items}, nil
}

func text(n *node, name string) string {
	return phpTrim(n.child(name).textContent())
}

// link returns the raw link value and its absolute web URL.
func link(n *node, atom bool, feedURL string) (string, string) {
	for _, l := range n.children {
		if !l.element() || l.name.Local != "link" || l.name.Space != n.name.Space {
			continue
		}
		if atom {
			if rel := l.attr("rel"); rel != "" && rel != "alternate" {
				continue
			}
		}
		var raw string
		if atom {
			raw = phpTrim(l.attr("href"))
		} else {
			raw = phpTrim(l.textContent())
		}
		if raw != "" {
			return raw, webURL(raw, l, feedURL, false)
		}
	}
	return "", ""
}

var (
	httpPrefix = regexp.MustCompile(`(?i)^https?://`)
	httpHost   = regexp.MustCompile(`(?i)^https?://[^/]+`)
)

// webURL resolves reference against the feed URL and every xml:base in scope.
func webURL(reference string, n *node, feedURL string, absolute bool) string {
	if reference == "" || (absolute && !httpPrefix.MatchString(reference)) {
		return ""
	}
	var bases []string
	for e := n; e != nil; e = e.parent {
		if b, ok := e.attrNS(xmlNamespace, "base"); ok {
			bases = append(bases, b)
		}
	}
	base := feedURL
	var err error
	for i := len(bases) - 1; i >= 0; i-- {
		if base, err = safehttp.Resolve(base, bases[i]); err != nil {
			return ""
		}
	}
	u, err := safehttp.Resolve(base, reference)
	if err != nil || !httpHost.MatchString(u) {
		return ""
	}
	return u
}

// phpTrim trims the characters PHP's trim() removes by default (ASCII only, unlike
// strings.TrimSpace, which would also strip U+00A0 and change guids).
func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0B")
}

// truthy mirrors PHP's string truthiness used by the ?: operator: "" and "0" are false.
func truthy(s string) bool { return s != "" && s != "0" }

func or(a, b string) string {
	if truthy(a) {
		return a
	}
	return b
}

// substr cuts at a byte offset, like PHP's substr (it may split a multibyte character).
func substr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sha256hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
