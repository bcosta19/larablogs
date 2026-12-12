// Package testutil provides a migrated in-memory database and a fake public web for tests.
package testutil

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/safehttp"
)

// DB returns a migrated private in-memory database.
func DB(t testing.TB) *db.DB {
	t.Helper()
	d, err := db.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return d
}

// Response is one canned HTTP answer.
type Response struct {
	Status  int
	Headers map[string]string
	Body    string
}

// Web serves canned responses for "host/path?query" keys. Hosts resolve to the TEST-NET-3
// address 203.0.113.10; the client validates it as if it were public and dials the local server.
type Web struct {
	Client *safehttp.Client
	server *httptest.Server

	mu     sync.Mutex
	routes map[string][]Response
	hits   map[string]int
}

const standIn = "203.0.113.10"

func NewWeb(t testing.TB) *Web {
	t.Helper()
	w := &Web{routes: map[string][]Response{}, hits: map[string]int{}}
	w.server = httptest.NewServer(http.HandlerFunc(w.serve))
	t.Cleanup(w.server.Close)

	c := safehttp.New()
	c.Resolver = resolver{}
	stand := netip.MustParseAddr(standIn)
	c.Allow = func(a netip.Addr) bool { return a == stand || safehttp.Public(a) }
	c.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(address)
		if host != standIn {
			return nil, errors.New("testutil: refusing to dial " + address)
		}
		var d net.Dialer
		return d.DialContext(ctx, network, w.server.Listener.Addr().String())
	}
	w.Client = c
	return w
}

type resolver struct{}

func (resolver) LookupHost(_ context.Context, host string) ([]string, error) {
	if host == "unresolvable.test" {
		return nil, errors.New("no such host")
	}
	return []string{standIn}, nil
}

// Handle queues responses for key ("host/path" or "host/path?query"). The last response
// repeats once the others were served.
func (w *Web) Handle(key string, responses ...Response) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.routes[key] = append(w.routes[key], responses...)
}

// Hits counts requests to key.
func (w *Web) Hits(key string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hits[key]
}

// TotalHits counts all requests.
func (w *Web) TotalHits() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, v := range w.hits {
		n += v
	}
	return n
}

func (w *Web) serve(rw http.ResponseWriter, r *http.Request) {
	key := r.Host + r.URL.RequestURI()
	w.mu.Lock()
	w.hits[key]++
	queue := w.routes[key]
	var resp Response
	found := len(queue) > 0
	if found {
		resp = queue[0]
		if len(queue) > 1 {
			w.routes[key] = queue[1:]
		}
	}
	w.mu.Unlock()
	if !found {
		http.NotFound(rw, r)
		return
	}
	for k, v := range resp.Headers {
		rw.Header().Set(k, v)
	}
	if resp.Status == 0 {
		resp.Status = http.StatusOK
	}
	rw.WriteHeader(resp.Status)
	rw.Write([]byte(resp.Body))
}
