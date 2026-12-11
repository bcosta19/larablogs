// Package validate holds the input rules shared by the CLI and the web handlers.
package validate

import (
	"net/mail"
	"strings"
)

// Email accepts a bare address (no display name, a dot in the domain), close to the checks
// Laravel's "email" rule and PHP's FILTER_VALIDATE_EMAIL apply.
func Email(s string) bool {
	if s == "" || len(s) > 255 || strings.ContainsAny(s, " \t\r\n<>") {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" {
		return false
	}
	at := strings.LastIndex(s, "@")
	domain := s[at+1:]
	return at > 0 && strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}
