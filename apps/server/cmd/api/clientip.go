package main

import (
	"net"
	"net/http"
	"net/netip"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/labstack/echo/v4"
)

// configureClientIP decides which address the rate limits see as the client.
// Behind a reverse proxy every connection comes from the proxy, so the whole
// cafe would share one quota; X-Forwarded-For is believed only when it arrives
// through one of the configured proxies, or from the Launcher's Internet gateway.
func configureClientIP(e *echo.Echo, proxies []netip.Prefix) {
	configured := configuredClientIP(proxies)
	gateway := echo.ExtractIPFromXFFHeader(
		echo.TrustLoopback(true), echo.TrustLinkLocal(false), echo.TrustPrivateNet(false))
	e.IPExtractor = func(req *http.Request) string {
		if fromGateway(req) {
			return gateway(req)
		}
		return configured(req)
	}
}

// fromGateway reports a request marked by the Launcher's gateway, which always
// connects over loopback. The marker means nothing from any other address.
func fromGateway(req *http.Request) bool {
	if req.Header.Get(auth.TunnelHeader) != "1" {
		return false
	}
	peer, err := netip.ParseAddrPort(req.RemoteAddr)
	return err == nil && peer.Addr().Unmap().IsLoopback()
}

func configuredClientIP(proxies []netip.Prefix) echo.IPExtractor {
	if len(proxies) == 0 {
		return echo.ExtractIPDirect()
	}
	// Echo trusts loopback, link-local and private addresses by default, which
	// would let any phone on the LAN pose as a proxy.
	options := []echo.TrustOption{
		echo.TrustLoopback(false), echo.TrustLinkLocal(false), echo.TrustPrivateNet(false),
	}
	for _, proxy := range proxies {
		options = append(options, echo.TrustIPRange(&net.IPNet{
			IP:   proxy.Addr().AsSlice(),
			Mask: net.CIDRMask(proxy.Bits(), proxy.Addr().BitLen()),
		}))
	}
	return echo.ExtractIPFromXFFHeader(options...)
}
