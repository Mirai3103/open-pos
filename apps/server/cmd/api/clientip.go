package main

import (
	"net"
	"net/netip"

	"github.com/labstack/echo/v4"
)

// configureClientIP decides which address the rate limits see as the client.
// Behind a reverse proxy every connection comes from the proxy, so the whole
// cafe would share one quota; X-Forwarded-For is believed only when it arrives
// through one of the configured proxies.
func configureClientIP(e *echo.Echo, proxies []netip.Prefix) {
	if len(proxies) == 0 {
		e.IPExtractor = echo.ExtractIPDirect()
		return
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
	e.IPExtractor = echo.ExtractIPFromXFFHeader(options...)
}
