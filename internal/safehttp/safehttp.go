// Package safehttp fetches public web pages without letting a stored URL reach private
// networks (SSRF). It ports the Laravel app's PublicArticleUrl and PublicHttp:
//
//   - only http/https on ports 80/443, without userinfo or control characters;
//   - every resolved address must be public; the connection is made to one of those validated
//     addresses (no second DNS lookup), and the dialer checks the address again;
//   - redirects are followed manually (at most 5) and each target is validated again;
//   - responses are size-limited and the whole request shares one deadline.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const userAgent = "gblog/1.0"

var (
	ErrInvalidURL      = errors.New("invalid article URL")
	ErrInvalidHost     = errors.New("invalid article host")
	ErrUnavailable     = errors.New("article host is unavailable")
	ErrNotPublic       = errors.New("only public article hosts are allowed")
	ErrTooLarge        = errors.New("remote response exceeds size limit")
	ErrTimeout         = errors.New("remote request timed out")
	ErrTooManyHops     = errors.New("too many redirects")
	ErrMissingRedirect = errors.New("missing redirect target")
)

var blockedV4 = mustPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
)

var (
	globalV6 = netip.MustParsePrefix("2000::/3")
	docV6    = netip.MustParsePrefix("2001:db8::/32")
)

func mustPrefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Public reports whether addr may be contacted. IPv4-mapped IPv6 addresses are rejected
// because they fall outside 2000::/3.
func Public(addr netip.Addr) bool {
	addr = addr.WithZone("")
	if addr.Is4() {
		for _, p := range blockedV4 {
			if p.Contains(addr) {
				return false
			}
		}
		return true
	}
	return addr.Is6() && globalV6.Contains(addr) && !docV6.Contains(addr)
}

// Resolver looks up the addresses of a host name.
type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// Target is a validated destination.
type Target struct {
	Host      string
	Port      int
	Addresses []netip.Addr
}

// Client performs guarded GET requests. The zero value is not usable; call New.
type Client struct {
	Resolver Resolver
	// Allow decides whether an address is acceptable. Production code uses Public.
	Allow func(netip.Addr) bool
	// Dial opens the TCP connection to a validated address. Tests replace it to reach a local
	// server while the validation still sees the public test address.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)

	transport *http.Transport
}

type pinKey struct{}

// New returns a client using the system resolver.
func New() *Client {
	c := &Client{Resolver: net.DefaultResolver, Allow: Public}
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		// Second barrier: whatever address the socket is about to connect to must be allowed.
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !c.Allow(ip) {
				return ErrNotPublic
			}
			return nil
		},
	}
	c.Dial = dialer.DialContext
	c.transport = &http.Transport{
		Proxy:                 nil,
		DialContext:           c.dialPinned,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
	}
	return c
}

// dialPinned connects only to the addresses validated for this request.
func (c *Client) dialPinned(ctx context.Context, network, address string) (net.Conn, error) {
	target, ok := ctx.Value(pinKey{}).(Target)
	if !ok {
		return nil, errors.New("safehttp: request without validated target")
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, ip := range target.Addresses {
		if !c.Allow(ip) {
			return nil, ErrNotPublic
		}
		conn, err := c.Dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

// Validate checks rawURL and resolves its host to public addresses.
func (c *Client) Validate(ctx context.Context, rawURL string) (Target, error) {
	for i := 0; i < len(rawURL); i++ {
		if rawURL[i] <= 0x20 {
			return Target{}, ErrInvalidURL
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return Target{}, ErrInvalidURL
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.User != nil {
		return Target{}, ErrInvalidURL
	}
	host := strings.ToLower(u.Hostname())
	port := 80
	if scheme == "https" {
		port = 443
	}
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return Target{}, ErrInvalidHost
		}
	}
	if host == "" || (port != 80 && port != 443) {
		return Target{}, ErrInvalidHost
	}

	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{ip}
	} else {
		names, err := c.Resolver.LookupHost(ctx, host)
		if err != nil || len(names) == 0 {
			return Target{}, ErrUnavailable
		}
		// IPv4 first, like the PHP lookup (A records, then AAAA).
		var v4, v6 []netip.Addr
		seen := map[netip.Addr]bool{}
		for _, n := range names {
			ip, err := netip.ParseAddr(n)
			if err != nil {
				return Target{}, ErrNotPublic
			}
			if seen[ip] {
				continue
			}
			seen[ip] = true
			if ip.Is4() {
				v4 = append(v4, ip)
			} else {
				v6 = append(v6, ip)
			}
		}
		addrs = append(v4, v6...)
	}
	for _, ip := range addrs {
		if !c.Allow(ip) {
			return Target{}, ErrNotPublic
		}
	}
	return Target{Host: host, Port: port, Addresses: addrs}, nil
}

// Response is a fully read, size-limited response.
type Response struct {
	URL    string // final URL after redirects, without fragment
	Status int
	Header http.Header
	Body   []byte
}

func (r *Response) Successful() bool { return r.Status >= 200 && r.Status < 300 }

// Get fetches rawURL with the given Accept header, following up to 5 validated redirects.
func (c *Client) Get(ctx context.Context, rawURL, accept string, maxBytes int64) (*Response, error) {
	for hop := 0; hop < 5; hop++ {
		if ctx.Err() != nil {
			return nil, ErrTimeout
		}
		target, err := c.Validate(ctx, rawURL)
		if err != nil {
			return nil, err
		}
		u, err := parseLenient(rawURL)
		if err != nil {
			return nil, ErrInvalidURL
		}
		if u.Path == "" && u.RawPath == "" {
			u.Path = "/"
		}
		rawURL = Normalize(u)

		req, err := http.NewRequestWithContext(context.WithValue(ctx, pinKey{}, target), http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, ErrInvalidURL
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("User-Agent", userAgent)
		resp, err := c.transport.RoundTrip(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ErrTimeout
			}
			return nil, fmt.Errorf("request %s: %w", target.Host, err)
		}

		if resp.StatusCode < 300 || resp.StatusCode >= 400 {
			defer resp.Body.Close()
			if resp.ContentLength > maxBytes {
				return nil, ErrTooLarge
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
			if err != nil {
				if ctx.Err() != nil {
					return nil, ErrTimeout
				}
				return nil, err
			}
			if int64(len(body)) > maxBytes {
				return nil, ErrTooLarge
			}
			return &Response{URL: rawURL, Status: resp.StatusCode, Header: resp.Header, Body: body}, nil
		}

		location := resp.Header.Get("Location")
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if location == "" {
			return nil, ErrMissingRedirect
		}
		if rawURL, err = Resolve(rawURL, location); err != nil {
			return nil, ErrInvalidURL
		}
	}
	return nil, ErrTooManyHops
}
