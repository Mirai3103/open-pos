package main

import (
	"encoding/hex"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// guestTokenPath matches the table token in a guest page or API path. The token
// is the only credential of a guest, so it must not reach the logs. Matching is
// looser than the router (case, repeated slashes) because mistyped URLs that
// miss a route are logged too.
var guestTokenPath = regexp.MustCompile(`(?i)(/guest/+t/+)(?:\.{1,2}/+)*[^/?#&\s"]+`)

var percentEncoded = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// redactGuestToken hides the table token. The router serves some URLs that
// spell the guest path with percent-encoding or dot segments, so when the plain
// form of s still shows a token, that redacted plain form is returned instead.
func redactGuestToken(s string) string {
	redacted := maskGuestToken(s)
	decoded := percentDecode(redacted)
	for _, plain := range []string{cleanPath(decoded), decoded} {
		if masked := maskGuestToken(plain); masked != plain {
			return masked
		}
	}
	return redacted
}

func maskGuestToken(s string) string {
	return guestTokenPath.ReplaceAllString(s, "${1}:token")
}

// percentDecode decodes every valid escape and keeps the rest as is. It repeats
// because a URL inside a query value can be encoded more than once.
func percentDecode(s string) string {
	for range 3 {
		decoded := percentEncoded.ReplaceAllStringFunc(s, func(escape string) string {
			b, err := hex.DecodeString(escape[1:])
			if err != nil {
				return escape
			}
			return string(b)
		})
		if decoded == s {
			break
		}
		s = decoded
	}
	return s
}

// cleanPath resolves the dot segments of the path and leaves the query alone.
func cleanPath(uri string) string {
	p, query, found := strings.Cut(uri, "?")
	if p != "" {
		p = path.Clean(p)
	}
	if found {
		p += "?" + query
	}
	return p
}

func configureRequestLogger(e *echo.Echo) {
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus:   true,
		LogURI:      true,
		LogMethod:   true,
		LogLatency:  true,
		LogError:    true,
		HandleError: true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			// Every open terminal long-polls /changes and every guest phone polls
			// its table status; successes are noise.
			if v.Status == http.StatusOK &&
				(c.Path() == "/api/v1/changes" || c.Path() == "/api/v1/guest/t/:token/status") {
				return nil
			}
			if v.Error == nil {
				slog.Info("request",
					"method", v.Method,
					"uri", redactGuestToken(v.URI),
					"status", v.Status,
					"latency", v.Latency.String(),
				)
			} else {
				slog.Error("request error",
					"method", v.Method,
					"uri", redactGuestToken(v.URI),
					"status", v.Status,
					"latency", v.Latency.String(),
					"error", redactGuestToken(v.Error.Error()),
				)
			}
			return nil
		},
	}))
}
