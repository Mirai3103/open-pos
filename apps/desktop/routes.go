package main

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// serverPrefixes are the URL prefixes the SPA calls on the Open POS server.
// They mirror the proxy table in apps/web/vite.config.ts and the routes the
// server's own SPA handler refuses to serve.
var serverPrefixes = []string{"/api", "/swagger", "/media", "/health"}

func isServerPath(p string) bool {
	for _, prefix := range serverPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

// serverProxy forwards API, media and health requests to the Open POS server.
//
// The SPA uses same-origin relative URLs ("/api/v1"), so proxying keeps the
// desktop build identical to the one the server embeds, and avoids CORS.
func serverProxy(target *url.URL) application.Middleware {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = target.Host
		},
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isServerPath(path.Clean("/" + r.URL.Path)) {
				proxy.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// spaFallback serves index.html for client-side routes (no file extension), so
// a reload or deep link on e.g. /tables does not 404. Requests for files
// (assets, runtime) and Wails' own /wails/ routes pass through untouched.
func spaFallback() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := path.Clean("/" + r.URL.Path)
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				path.Ext(p) == "" && !strings.HasPrefix(p, "/wails") {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
			next.ServeHTTP(w, r)
		})
	}
}
