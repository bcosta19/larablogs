package feed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type goldenItem struct {
	GUID        string  `json:"guid"`
	LegacyGUID  *string `json:"legacy_guid"`
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	PublishedAt *string `json:"published_at"`
}

type golden struct {
	FeedURL    string       `json:"feed_url"`
	Error      *string      `json:"error"`
	Title      string       `json:"title"`
	WebsiteURL string       `json:"website_url"`
	Items      []goldenItem `json:"items"`
}

// TestGolden compares Parse with the output of the Laravel FeedParser, recorded once per
// fixture while the PHP app was the reference: the GUIDs must not change, or every stored post
// comes back as new. testdata/corpus holds real feeds and is not committed (the repository is
// public); it is checked when present.
func TestGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/golden/*.json")
	corpus, _ := filepath.Glob("testdata/corpus/*.json")
	if len(files) == 0 {
		t.Fatal("no golden files")
	}
	for _, file := range append(files, corpus...) {
		t.Run(filepath.Base(file), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var want golden
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			xmlData, err := os.ReadFile(strings.TrimSuffix(file, ".json") + ".xml")
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse(xmlData, want.FeedURL)
			if want.Error != nil {
				if err == nil || err.Error() != *want.Error {
					t.Fatalf("want error %q, got %v", *want.Error, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error %v", err)
			}
			if got.Title != want.Title || got.WebsiteURL != want.WebsiteURL {
				t.Errorf("channel: got (%q, %q), want (%q, %q)", got.Title, got.WebsiteURL, want.Title, want.WebsiteURL)
			}
			if len(got.Items) != len(want.Items) {
				t.Fatalf("items: got %d, want %d", len(got.Items), len(want.Items))
			}
			for i, w := range want.Items {
				g := got.Items[i]
				if g.GUID != w.GUID {
					t.Errorf("item %d guid: got %q, want %q", i, g.GUID, w.GUID)
				}
				wantLegacy := ""
				if w.LegacyGUID != nil {
					wantLegacy = *w.LegacyGUID
				}
				if g.LegacyGUID != wantLegacy {
					t.Errorf("item %d legacy_guid: got %q, want %q", i, g.LegacyGUID, wantLegacy)
				}
				if g.Title != w.Title {
					t.Errorf("item %d title: got %q, want %q", i, g.Title, w.Title)
				}
				if g.URL != w.URL {
					t.Errorf("item %d url: got %q, want %q", i, g.URL, w.URL)
				}
				gotDate := ""
				if g.PublishedAt != nil {
					gotDate = g.PublishedAt.UTC().Format(time.RFC3339)
				}
				wantDate := ""
				if w.PublishedAt != nil {
					wantDate = *w.PublishedAt
				}
				if gotDate != wantDate {
					t.Errorf("item %d (%s) published_at: got %q, want %q", i, w.Title, gotDate, wantDate)
				}
			}
		})
	}
}
