package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func okNext(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body+" "+r.URL.Path)
	})
}

func get(t *testing.T, h http.Handler, method, target string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Body.String()
}

func TestServerProxyForwardsServerPaths(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream "+r.URL.Path+"?"+r.URL.RawQuery)
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	h := serverProxy(target)(okNext("next"))

	cases := map[string]string{
		"/api/v1/menu?x=1": "upstream /api/v1/menu?x=1",
		"/media/a.png":     "upstream /media/a.png?",
		"/health":          "upstream /health?",
		"/swagger/index":   "upstream /swagger/index?",
	}
	for in, want := range cases {
		if got := get(t, h, http.MethodGet, in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestServerProxyLeavesOtherPathsToNext(t *testing.T) {
	target, _ := url.Parse("http://127.0.0.1:1") // never dialled
	h := serverProxy(target)(okNext("next"))

	for _, in := range []string{"/", "/tables", "/assets/a.js", "/apiary", "/healthz"} {
		if got := get(t, h, http.MethodGet, in); got != "next "+in {
			t.Errorf("%s: got %q, want it passed to next", in, got)
		}
	}
}

func TestSPAFallback(t *testing.T) {
	h := spaFallback()(okNext("next"))

	cases := map[string]string{
		"/tables":        "next /",
		"/orders/42":     "next /",
		"/":              "next /",
		"/assets/a.js":   "next /assets/a.js",
		"/favicon.ico":   "next /favicon.ico",
		"/wails/runtime": "next /wails/runtime",
		"/wails/ipc":     "next /wails/ipc",
	}
	for in, want := range cases {
		if got := get(t, h, http.MethodGet, in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
	if got := get(t, h, http.MethodPost, "/tables"); got != "next /tables" {
		t.Errorf("POST /tables: got %q, want it untouched", got)
	}
}
