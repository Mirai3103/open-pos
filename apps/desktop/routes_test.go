package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func okNext(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body+" "+r.URL.Path)
	})
}

func doReq(t *testing.T, h http.Handler, method, target string, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, target, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDynamicProxyForwardsSwapsAndHandlesErrors(t *testing.T) {
	up1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "up1 "+r.URL.Path+"?"+r.URL.RawQuery)
	}))
	defer up1.Close()
	up2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "up2 "+r.URL.Path)
	}))
	defer up2.Close()

	// Unconfigured returns 503 JSON for server paths, passes UI/non-server routes to next
	p := NewDynamicProxy(nil)
	if p.Target() != nil {
		t.Fatalf("expected nil initial Target(), got %v", p.Target())
	}
	h := p.Middleware()(okNext("next"))

	rec := doReq(t, h, http.MethodGet, "/api/v1/tables", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured status = %d, want 503", rec.Code)
	}
	for _, nonServer := range []string{"/", "/tables", "/assets/a.js", "/apiary", "/healthz"} {
		if got := doReq(t, h, http.MethodGet, nonServer, "").Body.String(); got != "next "+nonServer {
			t.Fatalf("non-server route %s = %q, want next %s", nonServer, got, nonServer)
		}
	}

	// Set target to up1
	u1, _ := url.Parse(up1.URL)
	p.SetTarget(u1)
	if got := p.Target(); got == nil || got.String() != u1.String() {
		t.Fatalf("Target() = %v, want %v", got, u1)
	}
	if got := doReq(t, h, http.MethodGet, "/api/v1/menu?x=1", "").Body.String(); got != "up1 /api/v1/menu?x=1" {
		t.Fatalf("up1 proxy = %q", got)
	}
	if got := doReq(t, h, http.MethodGet, "/media/a.png", "").Body.String(); got != "up1 /media/a.png?" {
		t.Fatalf("up1 media proxy = %q", got)
	}
	if got := doReq(t, h, http.MethodGet, "/swagger/index", "").Body.String(); got != "up1 /swagger/index?" {
		t.Fatalf("up1 swagger proxy = %q", got)
	}

	// Hot-swap to up2
	u2, _ := url.Parse(up2.URL)
	p.SetTarget(u2)
	if got := doReq(t, h, http.MethodGet, "/health", "").Body.String(); got != "up2 /health" {
		t.Fatalf("up2 proxy = %q", got)
	}

	// Unreachable configured upstream returns 502 {"error":"server_unreachable"}
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL, _ := url.Parse(dead.URL)
	dead.Close()
	p.SetTarget(deadURL)

	rec = doReq(t, h, http.MethodGet, "/api/v1/tables", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("unreachable status = %d, want 502", rec.Code)
	}
	var errBody map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("unmarshal 502 body: %v", err)
	}
	if errBody["error"] != "server_unreachable" {
		t.Fatalf("502 error = %q, want server_unreachable", errBody["error"])
	}
}

func TestDesktopConfigEndpoints(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"status":"healthy","database":"up","version":"v1.2.0"}`)
			return
		}
		_, _ = io.WriteString(w, "ok "+r.URL.Path)
	}))
	defer healthy.Close()

	unhealthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"status":"unhealthy","database":"down","version":"v1.2.0"}`)
			return
		}
	}))
	defer unhealthy.Close()

	notPOS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html>router login</html>")
	}))
	defer notPOS.Close()

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	deadURL := dead.URL
	dead.Close()

	store := NewConfigStore(filepath.Join(t.TempDir(), "config.json"), "")
	proxy := NewDynamicProxy(nil)
	mw := desktopConfigMiddleware(store, proxy, "v1.2.0", healthy.Client())
	h := mw(proxy.Middleware()(okNext("next")))

	// 1. Initial GET returns serverUrl: null
	rec := doReq(t, h, http.MethodGet, "/_desktop/config", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET config status = %d", rec.Code)
	}
	var cfgResp desktopConfigResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cfgResp); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}
	if !cfgResp.IsDesktop || cfgResp.ServerURL != nil || cfgResp.LockedByEnv || cfgResp.AppVersion != "v1.2.0" {
		t.Fatalf("unexpected initial config: %+v", cfgResp)
	}

	// 2. POST test against healthy POS server succeeds
	rec = doReq(t, h, http.MethodPost, "/_desktop/test", `{"serverUrl":"`+healthy.URL+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST test status = %d", rec.Code)
	}
	var testResp desktopTestResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &testResp)
	if !testResp.OK || testResp.Version != "v1.2.0" || testResp.Database != "up" {
		t.Fatalf("unexpected healthy test response: %+v", testResp)
	}

	// 3. POST test against unhealthy POS server (503) reports DB down cleanly
	rec = doReq(t, h, http.MethodPost, "/_desktop/test", `{"serverUrl":"`+unhealthy.URL+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST test unhealthy status = %d", rec.Code)
	}
	testResp = desktopTestResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &testResp)
	if testResp.OK || testResp.Status != "unhealthy" || testResp.Database != "down" || testResp.Version != "v1.2.0" || testResp.Error == "" {
		t.Fatalf("unexpected unhealthy test response: %+v", testResp)
	}

	// 4. POST test against non-POS HTML fails cleanly
	rec = doReq(t, h, http.MethodPost, "/_desktop/test", `{"serverUrl":"`+notPOS.URL+`"}`)
	testResp = desktopTestResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &testResp)
	if testResp.OK || testResp.Error == "" {
		t.Fatalf("expected non-POS test failure, got %+v", testResp)
	}

	// 5. POST test against unreachable server fails cleanly
	rec = doReq(t, h, http.MethodPost, "/_desktop/test", `{"serverUrl":"`+deadURL+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST test unreachable status = %d", rec.Code)
	}
	testResp = desktopTestResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &testResp)
	if testResp.OK || testResp.Error == "" {
		t.Fatalf("expected unreachable test failure, got %+v", testResp)
	}

	// 6. PUT config with invalid URL returns 400 Bad Request
	rec = doReq(t, h, http.MethodPut, "/_desktop/config", `{"serverUrl":"http://:8080"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid config status = %d, want 400", rec.Code)
	}

	// 7. PUT config saves and activates proxy immediately
	rec = doReq(t, h, http.MethodPut, "/_desktop/config", `{"serverUrl":"`+healthy.URL+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT config status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := doReq(t, h, http.MethodGet, "/api/v1/ping", "").Body.String(); got != "ok /api/v1/ping" {
		t.Fatalf("proxy after PUT = %q, want ok /api/v1/ping", got)
	}

	// 8. PUT config when lockedByEnv is true returns 409 Conflict
	envStore := NewConfigStore(filepath.Join(t.TempDir(), "env-config.json"), healthy.URL)
	envProxy := NewDynamicProxy(nil)
	envH := desktopConfigMiddleware(envStore, envProxy, "v1.2.0", healthy.Client())(okNext("next"))

	rec = doReq(t, envH, http.MethodGet, "/_desktop/config", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET env config status = %d", rec.Code)
	}
	cfgResp = desktopConfigResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfgResp)
	if !cfgResp.LockedByEnv || cfgResp.ServerURL == nil || *cfgResp.ServerURL != healthy.URL {
		t.Fatalf("unexpected env config response: %+v", cfgResp)
	}

	rec = doReq(t, envH, http.MethodPut, "/_desktop/config", `{"serverUrl":"`+healthy.URL+`"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("PUT locked config status = %d, want 409", rec.Code)
	}
}

func TestSPAFallbackExcludesDesktop(t *testing.T) {
	h := spaFallback()(okNext("next"))

	cases := map[string]string{
		"/tables":          "next /",
		"/orders/42":       "next /",
		"/":                "next /",
		"/assets/a.js":     "next /assets/a.js",
		"/favicon.ico":     "next /favicon.ico",
		"/wails/runtime":   "next /wails/runtime",
		"/wails/ipc":       "next /wails/ipc",
		"/_desktop/config": "next /_desktop/config",
	}
	for in, want := range cases {
		if got := doReq(t, h, http.MethodGet, in, "").Body.String(); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
	if got := doReq(t, h, http.MethodPost, "/tables", "").Body.String(); got != "next /tables" {
		t.Errorf("POST /tables: got %q, want it untouched", got)
	}
}

// The server compresses over the LAN, but the Wails asset server hands bytes to
// the webview as they are, so the proxy has to decompress them itself.
func TestDynamicProxyDecompressesForTheWebview(t *testing.T) {
	const plain = "open pos open pos open pos"
	var asked string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Header.Get("Accept-Encoding")
		if !strings.Contains(asked, "gzip") {
			_, _ = io.WriteString(w, plain)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		_, _ = io.WriteString(zw, plain)
		_ = zw.Close()
	}))
	defer up.Close()
	target, _ := url.Parse(up.URL)
	h := NewDynamicProxy(target).Middleware()(okNext("next"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/menu", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if asked != "gzip" {
		t.Errorf("upstream Accept-Encoding = %q, want gzip", asked)
	}
	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("Content-Encoding reaching the webview = %q, want none", enc)
	}
	if got := rec.Body.String(); got != plain {
		t.Errorf("body = %q, want %q", got, plain)
	}
}
