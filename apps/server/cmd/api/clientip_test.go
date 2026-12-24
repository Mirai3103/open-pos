package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestConfigureClientIP(t *testing.T) {
	loopback := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("::1/128")}
	chain := append([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}, loopback...)

	for name, tc := range map[string]struct {
		proxies   []netip.Prefix
		remote    string
		forwarded string
		want      string
	}{
		"no proxy configured ignores the header": {nil, "127.0.0.1:5000", "203.0.113.7", "127.0.0.1"},
		"trusted proxy names the client":         {loopback, "127.0.0.1:5000", "203.0.113.7", "203.0.113.7"},
		"trusted IPv6 proxy":                     {loopback, "[::1]:5000", "203.0.113.7", "203.0.113.7"},
		"a client cannot prepend an address":     {loopback, "127.0.0.1:5000", "198.51.100.1, 203.0.113.7", "203.0.113.7"},
		"two trusted hops":                       {chain, "127.0.0.1:5000", "203.0.113.7, 10.1.2.3", "203.0.113.7"},
		"a LAN phone is not a proxy":             {loopback, "192.168.1.20:5000", "203.0.113.7", "192.168.1.20"},
		"a LAN phone behind the proxy":           {loopback, "127.0.0.1:5000", "192.168.1.20", "192.168.1.20"},
		"trusted proxy without the header":       {loopback, "127.0.0.1:5000", "", "127.0.0.1"},
	} {
		t.Run(name, func(t *testing.T) {
			e := echo.New()
			configureClientIP(e, tc.proxies)
			var got string
			e.GET("/", func(c echo.Context) error {
				got = c.RealIP()
				return c.NoContent(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.forwarded != "" {
				req.Header.Set(echo.HeaderXForwardedFor, tc.forwarded)
			}

			e.ServeHTTP(httptest.NewRecorder(), req)

			assert.Equal(t, tc.want, got)
		})
	}
}
