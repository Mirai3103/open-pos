package tunnel

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type gatewayFixture struct {
	addr   string
	expose atomic.Bool

	mu   sync.Mutex
	last *http.Request
}

func portOf(t *testing.T, rawURL string) int {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newGatewayFixture(t *testing.T, upstream http.HandlerFunc) *gatewayFixture {
	t.Helper()
	f := &gatewayFixture{}
	pos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.last = r.Clone(r.Context())
		f.mu.Unlock()
		if upstream != nil {
			upstream(w, r)
		}
	}))
	t.Cleanup(pos.Close)
	port := portOf(t, pos.URL)
	gw := httptest.NewServer(NewGatewayHandler(GatewayOptions{
		ServerPort:  func() int { return port },
		ExposeStaff: f.expose.Load,
	}))
	t.Cleanup(gw.Close)
	f.addr = strings.TrimPrefix(gw.URL, "http://")
	return f
}

func (f *gatewayFixture) lastRequest() *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

// raw sends the request target byte for byte, without client normalisation.
func (f *gatewayFixture) raw(t *testing.T, target string, headers ...string) (int, string) {
	t.Helper()
	conn, err := net.Dial("tcp", f.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: order.example.com\r\nConnection: close\r\n", target)
	for _, h := range headers {
		fmt.Fprintf(conn, "%s\r\n", h)
	}
	fmt.Fprint(conn, "\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("%s: %v", target, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestGateway_PathPolicy(t *testing.T) {
	guest := []string{"/guest", "/guest/", "/guest/t/abc", "/api/v1/guest/t/abc/menu", "/media/a.jpg", "/guest/t/abc?x=/../y"}
	staff := []string{"/", "/health", "/auth/login", "/api/v1/auth/identities", "/api/v1/guest-orders", "/api/v1/guest", "/guestx", "/API/v1/guest/t/a", "/media"}
	never := []string{
		"/api/v1/auth/bootstrap", "/api/v1/auth/bootstrap/", "/api/v1/auth/%62ootstrap", "/swagger", "/swagger/index.html",
		"/guest/../api/v1/staff", "/guest/%2e%2e/api/v1/staff", "/guest%2f..%2fapi", "/guest/%5c..%5capi", "/guest/a%2Fb",
		"//api/v1/auth/bootstrap", "/guest//x", "/guest/./x", `/guest/..\api`,
	}
	for _, expose := range []bool{false, true} {
		f := newGatewayFixture(t, nil)
		f.expose.Store(expose)
		check := func(targets []string, allowed bool) {
			for _, target := range targets {
				want := http.StatusNotFound
				if allowed {
					want = http.StatusOK
				}
				f.mu.Lock()
				f.last = nil
				f.mu.Unlock()
				if got, _ := f.raw(t, target); got != want {
					t.Errorf("expose=%v %s: got %d want %d", expose, target, got, want)
				}
				if reached := f.lastRequest() != nil; reached != allowed {
					t.Errorf("expose=%v %s: reached server=%v want %v", expose, target, reached, allowed)
				}
			}
		}
		check(guest, true)
		check(staff, expose)
		check(never, false)
	}
}

func TestGateway_ForwardsCanonicalPath(t *testing.T) {
	f := newGatewayFixture(t, nil)
	if code, _ := f.raw(t, "/%67uest/t/abc?q=1"); code != http.StatusOK {
		t.Fatalf("code=%d", code)
	}
	if got := f.lastRequest().RequestURI; got != "/guest/t/abc?q=1" {
		t.Fatalf("server must see the path the policy checked, got %q", got)
	}
}

func TestGateway_OverwritesForwardingHeaders(t *testing.T) {
	f := newGatewayFixture(t, nil)
	f.raw(t, "/guest/",
		"X-Forwarded-For: 1.2.3.4", "X-Forwarded-Host: evil.example", "X-Forwarded-Proto: http",
		"X-Real-IP: 1.2.3.4", "Forwarded: for=1.2.3.4", "X-Open-POS-Tunnel: 0", "CF-Connecting-IP: 203.0.113.9")
	r := f.lastRequest()
	want := map[string]string{
		"X-Forwarded-For": "203.0.113.9", "X-Real-Ip": "203.0.113.9", "X-Forwarded-Proto": "https",
		"X-Open-Pos-Tunnel": "1", "Forwarded": "", "X-Forwarded-Host": "",
	}
	for k, v := range want {
		if got := strings.Join(r.Header.Values(k), ","); got != v {
			t.Errorf("%s=%q want %q", k, got, v)
		}
	}
	if r.Host != "order.example.com" {
		t.Errorf("Host=%q", r.Host)
	}
}

func TestGateway_MissingOrInvalidCFIP(t *testing.T) {
	f := newGatewayFixture(t, nil)
	for _, headers := range [][]string{nil, {"CF-Connecting-IP: not-an-ip"}} {
		f.raw(t, "/guest/", headers...)
		if got := f.lastRequest().Header.Get("X-Forwarded-For"); got != "127.0.0.1" {
			t.Errorf("headers=%v X-Forwarded-For=%q", headers, got)
		}
	}
}

func TestGateway_ToggleAppliesToNextRequest(t *testing.T) {
	f := newGatewayFixture(t, nil)
	f.expose.Store(true)
	if code, _ := f.raw(t, "/"); code != http.StatusOK {
		t.Fatalf("exposed: %d", code)
	}
	f.expose.Store(false)
	if code, _ := f.raw(t, "/"); code != http.StatusNotFound {
		t.Fatalf("hidden: %d", code)
	}
}

func TestGateway_LongPollPasses(t *testing.T) {
	f := newGatewayFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Second)
		_, _ = io.WriteString(w, "changed")
	})
	f.expose.Store(true)
	if code, body := f.raw(t, "/api/v1/changes"); code != http.StatusOK || body != "changed" {
		t.Fatalf("code=%d body=%q", code, body)
	}
}

func TestGateway_ServerDown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	h := NewGatewayHandler(GatewayOptions{ServerPort: func() int { return port }, ExposeStaff: func() bool { return false }})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/guest/", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Quán tạm thời chưa kết nối được. Vui lòng thử lại sau.") {
		t.Fatalf("code=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestStartGateway_LoopbackOnlyAndBusy(t *testing.T) {
	opts := GatewayOptions{ServerPort: func() int { return 1 }, ExposeStaff: func() bool { return false }}
	g, err := StartGateway(0, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(g.Addr(), "127.0.0.1:") {
		t.Fatalf("addr=%s", g.Addr())
	}
	_, portText, _ := net.SplitHostPort(g.Addr())
	port, _ := strconv.Atoi(portText)
	if _, err := StartGateway(port, opts); !errors.Is(err, ErrGatewayPortBusy) {
		t.Fatalf("busy err=%v", err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := StartGateway(port, opts)
	if err != nil {
		t.Fatalf("port must be free after Close: %v", err)
	}
	_ = again.Close()
}
