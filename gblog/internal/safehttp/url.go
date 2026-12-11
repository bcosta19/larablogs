package safehttp

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Resolve resolves reference against base (RFC 3986) and normalizes the result the way
// Guzzle's Uri does in the Laravel app: lowercase scheme and host, no default port, invalid
// characters percent-encoded, and no fragment.
func Resolve(base, reference string) (string, error) {
	b, err := parseLenient(base)
	if err != nil {
		return "", err
	}
	r, err := parseLenient(reference)
	if err != nil {
		return "", err
	}
	return Normalize(b.ResolveReference(r)), nil
}

// Normalize renders u without its fragment, following Guzzle's normalization.
func Normalize(u *url.URL) string {
	scheme := strings.ToLower(u.Scheme)
	var sb strings.Builder
	if scheme != "" {
		sb.WriteString(scheme)
		sb.WriteByte(':')
	}
	authority := ""
	if u.Host != "" || u.User != nil {
		host := strings.ToLower(u.Hostname())
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		port := u.Port()
		if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
			port = ""
		}
		if u.User != nil {
			authority = u.User.String() + "@"
		}
		authority += host
		if port != "" {
			authority += ":" + port
		}
	}
	path := filterComponent(u.EscapedPath(), false)
	if authority != "" || scheme == "file" {
		sb.WriteString("//")
		sb.WriteString(authority)
		if path != "" && path[0] != '/' {
			path = "/" + path
		}
	}
	sb.WriteString(path)
	if u.ForceQuery || u.RawQuery != "" {
		sb.WriteByte('?')
		sb.WriteString(filterComponent(u.RawQuery, true))
	}
	return sb.String()
}

// parseLenient escapes characters Go's parser rejects but Guzzle encodes (spaces, stray "%")
// before parsing.
func parseLenient(raw string) (*url.URL, error) {
	if raw == "" {
		return &url.URL{}, nil
	}
	u, err := url.Parse(escapeInvalid(raw))
	if err != nil {
		return nil, errors.New("invalid URI")
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n > 65535 {
			return nil, errors.New("invalid URI port")
		}
	}
	return u, nil
}

func escapeInvalid(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && !(i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2])):
			sb.WriteString("%25")
		case c <= 0x20 || c >= 0x7f || c == '"' || c == '<' || c == '>' || c == '\\' || c == '^' || c == '`' || c == '{' || c == '|' || c == '}':
			sb.WriteString(pctEncode(c))
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

// filterComponent mirrors Guzzle's filterPath / filterQueryAndFragment: keep unreserved,
// sub-delims, ":@/" (and "?" in queries) and valid %XX escapes; encode everything else.
func filterComponent(s string, query bool) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case isUnreserved(c) || strings.IndexByte("!$&'()*+,;=:@/", c) >= 0 || (query && c == '?'):
			sb.WriteByte(c)
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			sb.WriteByte(c)
		default:
			sb.WriteString(pctEncode(c))
		}
	}
	return sb.String()
}

func isUnreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~'
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func pctEncode(c byte) string {
	const hex = "0123456789ABCDEF"
	return string([]byte{'%', hex[c>>4], hex[c&15]})
}
