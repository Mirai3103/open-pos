// Package tunnel publishes the local POS server to the Internet through
// Cloudflare Tunnel, behind a gateway that limits which paths are reachable.
package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	// tunnelHeader must match auth.TunnelHeader in apps/server.
	tunnelHeader      = "X-Open-POS-Tunnel"
	serverDownMessage = "Quán tạm thời chưa kết nối được. Vui lòng thử lại sau."
)

// ErrGatewayPortBusy reports that another program already uses the gateway port.
var ErrGatewayPortBusy = errors.New("cổng truy cập Internet đang bị chương trình khác sử dụng")

// GatewayOptions are read on every request, so changes apply immediately.
type GatewayOptions struct {
	ServerPort  func() int
	ExposeStaff func() bool
}

// NewGatewayHandler proxies permitted paths to the local POS server.
func NewGatewayHandler(opts GatewayOptions) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(opts.ServerPort()))})
			// Forward exactly the decoded path the policy approved.
			pr.Out.URL.RawPath = ""
			pr.Out.Host = pr.In.Host

			ip := visitorIP(pr.In)
			h := pr.Out.Header
			h.Del("Forwarded")
			h.Del("X-Forwarded-Host")
			h.Set("X-Forwarded-For", ip)
			h.Set("X-Real-IP", ip)
			h.Set("X-Forwarded-Proto", "https")
			h.Set(tunnelHeader, "1")
		},
		// Dial directly: an HTTP_PROXY on the machine must not see POS traffic.
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 32,
			IdleConnTimeout:     30 * time.Second,
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if !errors.Is(err, context.Canceled) {
				slog.Debug("cổng Internet không gọi được server", "error", err)
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, serverDownMessage)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !pathAllowed(r.URL, opts.ExposeStaff()) {
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func pathAllowed(u *url.URL, exposeStaff bool) bool {
	p := u.Path
	escaped := strings.ToLower(u.EscapedPath())
	if !strings.HasPrefix(p, "/") || strings.Contains(p, `\`) ||
		strings.Contains(p, "//") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return false
	}
	if trimmed := strings.TrimSuffix(p, "/"); trimmed != "" && path.Clean(p) != trimmed {
		return false
	}
	if exposeStaff {
		lower := strings.TrimSuffix(strings.ToLower(p), "/")
		return lower != "/api/v1/auth/bootstrap" && lower != "/swagger" && !strings.HasPrefix(lower, "/swagger/")
	}
	return p == "/guest" || strings.HasPrefix(p, "/guest/") ||
		strings.HasPrefix(p, "/api/v1/guest/") || strings.HasPrefix(p, "/media/")
}

// visitorIP trusts CF-Connecting-IP because only cloudflared, which overwrites
// it, is expected to reach this loopback listener.
func visitorIP(r *http.Request) string {
	if ip, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))); err == nil {
		return ip.String()
	}
	return "127.0.0.1"
}

// Gateway is a running loopback listener.
type Gateway struct {
	listener net.Listener
	server   *http.Server
}

// StartGateway listens on 127.0.0.1:port only.
func StartGateway(port int, opts GatewayOptions) (*Gateway, error) {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("%w (cổng %d): %v", ErrGatewayPortBusy, port, err)
	}
	g := &Gateway{listener: l, server: &http.Server{
		Handler:           NewGatewayHandler(opts),
		ReadHeaderTimeout: 10 * time.Second,
	}}
	go func() {
		if err := g.server.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("cổng Internet dừng bất thường", "error", err)
		}
	}()
	return g, nil
}

func (g *Gateway) Addr() string { return g.listener.Addr().String() }

// Close drops open requests at once: turning access off must take effect now.
func (g *Gateway) Close() error {
	err := g.server.Close()
	_ = g.listener.Close()
	return err
}
