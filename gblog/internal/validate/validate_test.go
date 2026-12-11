package validate

import "testing"

func TestEmail(t *testing.T) {
	for s, want := range map[string]bool{
		"owner@example.com":              true,
		"first.last+tag@sub.example.org": true,
		"":                               false,
		"no-at.example.com":              false,
		"Name <owner@example.com>":       false,
		"owner@localhost":                false,
		"owner@example.com ":             false,
		"owner@.example.com":             false,
	} {
		if got := Email(s); got != want {
			t.Errorf("Email(%q) = %v, want %v", s, got, want)
		}
	}
}
