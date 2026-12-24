package main

import (
	"log/slog"
	"net/http"
	"regexp"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// guestTokenPath matches the table token in a guest page or API path. The token
// is the only credential of a guest, so it must not reach the logs. Matching is
// looser than the router (case, repeated slashes) because mistyped URLs that
// miss a route are logged too.
var guestTokenPath = regexp.MustCompile(`(?i)(/guest/+t/+)[^/?#&\s"]+`)

func redactGuestToken(s string) string {
	return guestTokenPath.ReplaceAllString(s, "${1}:token")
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
