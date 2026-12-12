package safehttp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// fakeDNS maps host names to addresses. Tests only use documentation/CGNAT ranges.
type fakeDNS map[string][]string

func (f fakeDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	if a, ok := f[host]; ok {
		return a, nil
	}
	return nil, errors.New("no such host")
}

// testClient validates addresses with the real rules, except that the TEST-NET-3 address
// 203.0.113.10 stands for the local test server, which it dials instead.
func testClient(t *testing.T, srv *httptest.Server, dns fakeDNS) *Client {
	t.Helper()
	c := New()
	c.Resolver = dns
	stand := netip.MustParseAddr("203.0.113.10")
	c.Allow = func(a netip.Addr) bool { return a == stand || Public(a) }
	c.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(address)
		if host != stand.String() || srv == nil {
			return nil, errors.New("test dialer: unexpected address " + address)
		}
		var d net.Dialer
		return d.DialContext(ctx, network, srv.Listener.Addr().String())
	}
	return c
}

func TestPublic(t *testing.T) {
	for s, want := range map[string]bool{
		"93.184.216.34":        true,
		"2606:4700::1111":      true,
		"10.1.2.3":             false,
		"127.0.0.1":            false,
		"169.254.169.254":      false,
		"172.20.0.1":           false,
		"192.168.1.1":          false,
		"100.64.0.1":           false,
		"192.0.0.8":            false,
		"192.0.2.1":            false,
		"198.18.0.1":           false,
		"198.51.100.1":         false,
		"203.0.113.1":          false,
		"224.0.0.1":            false,
		"255.255.255.255":      false,
		"0.0.0.0":              false,
		"::1":                  false,
		"::ffff:10.0.0.1":      false,
		"::ffff:93.184.216.34": false,
		"fe80::1":              false,
		"fd00::1":              false,
		"2001:db8::1":          false,
	} {
		if got := Public(netip.MustParseAddr(s)); got != want {
			t.Errorf("Public(%s) = %v, want %v", s, got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	c := New()
	c.Resolver = fakeDNS{
		"public.test": {"93.184.216.34", "2606:4700::1111"},
		"mixed.test":  {"93.184.216.34", "10.0.0.5"},
		"cgnat.test":  {"100.64.0.1"},
	}
	ctx := context.Background()
	for raw, want := range map[string]error{
		"https://public.test/feed":       nil,
		"http://public.test:80/a":        nil,
		"https://93.184.216.34/":         nil,
		"ftp://public.test/":             ErrInvalidURL,
		"https://user:pw@public.test/":   ErrInvalidURL,
		"https://public.test/a b":        ErrInvalidURL,
		"https://public.test:8443/":      ErrInvalidHost,
		"https://mixed.test/":            ErrNotPublic,
		"https://cgnat.test/":            ErrNotPublic,
		"https://missing.test/":          ErrUnavailable,
		"http://127.0.0.1/":              ErrNotPublic,
		"http://[::1]/":                  ErrNotPublic,
		"http://[::ffff:127.0.0.1]/":     ErrNotPublic,
		"http://169.254.169.254/latest/": ErrNotPublic,
	} {
		_, err := c.Validate(ctx, raw)
		if !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("Validate(%q) = %v, want %v", raw, err, want)
		}
	}
	target, _ := c.Validate(ctx, "https://public.test/")
	if len(target.Addresses) != 2 || !target.Addresses[0].Is4() {
		t.Errorf("addresses should list IPv4 first: %v", target.Addresses)
	}
}

func TestGetFollowsValidatedRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/final#frag", http.StatusMovedPermanently)
		case "/final":
			w.Write([]byte("hello"))
		case "/private":
			http.Redirect(w, r, "http://internal.test/", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/empty-location":
			w.WriteHeader(http.StatusFound)
		case "/big":
			w.Write([]byte(strings.Repeat("x", 2048)))
		case "/slow":
			time.Sleep(300 * time.Millisecond)
			w.Write([]byte("late"))
		}
	}))
	defer srv.Close()
	c := testClient(t, srv, fakeDNS{"blog.test": {"203.0.113.10"}, "internal.test": {"192.168.0.10"}})
	ctx := context.Background()

	resp, err := c.Get(ctx, "http://blog.test/start", "text/html", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if resp.URL != "http://blog.test/final" || string(resp.Body) != "hello" || !resp.Successful() {
		t.Fatalf("got %s %q", resp.URL, resp.Body)
	}

	if _, err := c.Get(ctx, "http://blog.test/private", "text/html", 1024); !errors.Is(err, ErrNotPublic) {
		t.Errorf("redirect into private network: %v", err)
	}
	if _, err := c.Get(ctx, "http://blog.test/loop", "text/html", 1024); !errors.Is(err, ErrTooManyHops) {
		t.Errorf("redirect loop: %v", err)
	}
	if _, err := c.Get(ctx, "http://blog.test/empty-location", "text/html", 1024); !errors.Is(err, ErrMissingRedirect) {
		t.Errorf("empty location: %v", err)
	}
	if _, err := c.Get(ctx, "http://blog.test/big", "text/html", 1024); !errors.Is(err, ErrTooLarge) {
		t.Errorf("size limit: %v", err)
	}
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := c.Get(short, "http://blog.test/slow", "text/html", 1024); !errors.Is(err, ErrTimeout) {
		t.Errorf("deadline: %v", err)
	}
}

func TestDialRefusesUnvalidatedAddresses(t *testing.T) {
	c := New()
	c.Resolver = fakeDNS{"blog.test": {"93.184.216.34"}}
	// The real dialer's Control hook rejects private addresses even if a caller bypassed Validate.
	ctx := context.WithValue(context.Background(), pinKey{}, Target{Addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1")}})
	if _, err := c.dialPinned(ctx, "tcp", "blog.test:80"); !errors.Is(err, ErrNotPublic) {
		t.Fatalf("got %v", err)
	}
	if _, err := c.dialPinned(context.Background(), "tcp", "blog.test:80"); err == nil {
		t.Fatal("dial without a validated target should fail")
	}
}

func TestResolve(t *testing.T) {
	for _, tc := range []struct{ base, ref, want string }{
		{"https://Blog.Example.com:443/a/b", "../c?x=1#frag", "https://blog.example.com/c?x=1"},
		{"https://example.com/blog/", "feed.xml", "https://example.com/blog/feed.xml"},
		{"https://example.com/blog", "/feed", "https://example.com/feed"},
		{"https://example.com", "", "https://example.com"},
		{"https://example.com/", "//cdn.example.com/x", "https://cdn.example.com/x"},
		{"http://example.com:8080/", "a b", "http://example.com:8080/a%20b"},
		{"https://example.com/", "100%", "https://example.com/100%25"},
		{"https://example.com/", "ação", "https://example.com/a%C3%A7%C3%A3o"},
	} {
		got, err := Resolve(tc.base, tc.ref)
		if err != nil || got != tc.want {
			t.Errorf("Resolve(%q, %q) = %q, %v; want %q", tc.base, tc.ref, got, err, tc.want)
		}
	}
}

func TestGetNormalizesFinalURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	c := testClient(t, srv, fakeDNS{"blog.test": {"203.0.113.10"}})
	resp, err := c.Get(context.Background(), "http://Blog.Test:80#top", "text/html", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if resp.URL != "http://blog.test/" {
		t.Fatalf("got %q", resp.URL)
	}
}
