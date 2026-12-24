package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"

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

type proxyState struct {
	target *url.URL
	proxy  *httputil.ReverseProxy
}

// DynamicProxy forwards server paths to an atomically swappable upstream URL.
type DynamicProxy struct {
	state atomic.Pointer[proxyState]
}

// NewDynamicProxy creates a DynamicProxy initialized with an optional target URL.
func NewDynamicProxy(initial *url.URL) *DynamicProxy {
	p := &DynamicProxy{}
	if initial != nil {
		p.SetTarget(initial)
	}
	return p
}

// SetTarget atomically replaces the upstream server URL used for subsequent requests.
func (p *DynamicProxy) SetTarget(target *url.URL) {
	if target == nil {
		p.state.Store(nil)
		return
	}
	cloned := *target
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&cloned)
			r.Out.Host = cloned.Host
			// The Wails asset server never decodes a response body, so the webview's
			// choice of encoding must not reach the server. Without the header the
			// Transport asks for gzip itself and decompresses: only the LAN hop is
			// compressed, whatever the platform webview sends.
			r.Out.Header.Del("Accept-Encoding")
		},
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ResponseHeaderTimeout: 15 * time.Second,
			IdleConnTimeout:       60 * time.Second,
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "server_unreachable"})
		},
	}
	p.state.Store(&proxyState{target: &cloned, proxy: rp})
}

// Target returns a copy of the currently configured upstream URL, or nil if unconfigured.
func (p *DynamicProxy) Target() *url.URL {
	st := p.state.Load()
	if st == nil || st.target == nil {
		return nil
	}
	cloned := *st.target
	return &cloned
}

// Middleware forwards API, media, swagger, and health requests to the current target,
// or responds with 503 server_not_configured when no server URL has been set.
func (p *DynamicProxy) Middleware() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isServerPath(path.Clean("/" + r.URL.Path)) {
				st := p.state.Load()
				if st == nil {
					writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "server_not_configured"})
					return
				}
				st.proxy.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type desktopConfigResponse struct {
	IsDesktop   bool    `json:"isDesktop"`
	ServerURL   *string `json:"serverUrl"`
	LockedByEnv bool    `json:"lockedByEnv"`
	AppVersion  string  `json:"appVersion"`
}

type desktopURLRequest struct {
	ServerURL string `json:"serverUrl"`
}

type desktopTestResponse struct {
	OK       bool   `json:"ok"`
	Status   string `json:"status,omitempty"`
	Database string `json:"database,omitempty"`
	Version  string `json:"version,omitempty"`
	Error    string `json:"error,omitempty"`
}

func desktopConfigMiddleware(store *ConfigStore, proxy *DynamicProxy, version string, httpClient *http.Client) application.Middleware {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := path.Clean("/" + r.URL.Path)
			switch p {
			case "/_desktop/config":
				handleDesktopConfig(w, r, store, proxy, version)
				return
			case "/_desktop/test":
				handleDesktopTest(w, r, httpClient)
				return
			}
			if p == "/_desktop" || strings.HasPrefix(p, "/_desktop/") {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func handleDesktopConfig(w http.ResponseWriter, r *http.Request, store *ConfigStore, proxy *DynamicProxy, version string) {
	switch r.Method {
	case http.MethodGet:
		st, err := store.Load()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, toConfigResponse(st, version))
	case http.MethodPut:
		var body desktopURLRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dữ liệu không hợp lệ"})
			return
		}
		parsed, _, err := NormalizeServerURL(body.ServerURL)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		st, err := store.SaveServerURL(body.ServerURL)
		if err != nil {
			if errors.Is(err, ErrLockedByEnv) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		proxy.SetTarget(parsed)
		writeJSON(w, http.StatusOK, toConfigResponse(st, version))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
	}
}

func handleDesktopTest(w http.ResponseWriter, r *http.Request, client *http.Client) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
		return
	}
	var body desktopURLRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Dữ liệu yêu cầu không hợp lệ."})
		return
	}
	_, normalized, err := NormalizeServerURL(body.ServerURL)
	if err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized+"/health", nil)
	if err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Không thể tạo yêu cầu kiểm tra."})
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Không thể kết nối tới địa chỉ này. Kiểm tra lại IP, cổng và mạng LAN."})
		return
	}
	defer func() { _ = resp.Body.Close() }()

	var health struct {
		Status   string `json:"status"`
		Database string `json:"database"`
		Version  string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil || (health.Status != "healthy" && health.Status != "unhealthy") {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Địa chỉ này không phản hồi như máy chủ Open POS."})
		return
	}
	if resp.StatusCode != http.StatusOK || health.Status != "healthy" {
		writeJSON(w, http.StatusOK, desktopTestResponse{
			OK:       false,
			Status:   health.Status,
			Database: health.Database,
			Version:  health.Version,
			Error:    "Máy chủ Open POS phản hồi nhưng đang mất kết nối cơ sở dữ liệu.",
		})
		return
	}
	writeJSON(w, http.StatusOK, desktopTestResponse{
		OK:       true,
		Status:   health.Status,
		Database: health.Database,
		Version:  health.Version,
	})
}

func toConfigResponse(st ConfigState, version string) desktopConfigResponse {
	var u *string
	if st.ServerURL != "" {
		v := st.ServerURL
		u = &v
	}
	return desktopConfigResponse{
		IsDesktop:   true,
		ServerURL:   u,
		LockedByEnv: st.LockedByEnv,
		AppVersion:  version,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// spaFallback serves index.html for client-side routes (no file extension), so
// a reload or deep link on e.g. /tables does not 404. Requests for files
// (assets, runtime), Wails' own /wails/ routes, and /_desktop/ endpoints pass through untouched.
func spaFallback() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := path.Clean("/" + r.URL.Path)
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				path.Ext(p) == "" &&
				!strings.HasPrefix(p, "/wails") &&
				p != "/_desktop" &&
				!strings.HasPrefix(p, "/_desktop/") {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
			next.ServeHTTP(w, r)
		})
	}
}
