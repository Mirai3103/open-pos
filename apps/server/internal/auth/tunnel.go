package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

// TunnelHeader marks requests that reached the server through the launcher's
// Internet gateway. The gateway always overwrites any client-supplied value.
const TunnelHeader = "X-Open-POS-Tunnel"

const (
	tunnelSignInMaxAttempts = 5
	tunnelSignInWindow      = 15 * time.Minute
	tunnelSignInDailyMax    = 20
	tunnelSignInDailyWindow = 24 * time.Hour
	tunnelSignInMaxBody     = 4 << 10
)

func viaTunnel(c echo.Context) bool {
	return c.Request().Header.Get(TunnelHeader) == "1"
}

// limitSignIn applies the LAN limiter to LAN requests and the stricter pair of
// tunnel limiters to requests that came through the Internet gateway.
func (s *Slices) limitSignIn() echo.MiddlewareFunc {
	lan := s.Middleware.RateLimit(s.SignInLimiter, signInRequestRateLimitKey)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		lanNext := lan(next)
		return func(c echo.Context) error {
			if !viaTunnel(c) {
				return lanNext(c)
			}
			key, err := tunnelSignInKey(c)
			if err != nil {
				return response.Error(c, err)
			}
			if !s.TunnelSignInLimiter.Allow(key) || !s.TunnelSignInDailyLimiter.Allow(key) {
				return response.Error(c, fmt.Errorf("%w: quá nhiều lần thử, vui lòng thử lại sau", response.ErrTooManyRequests))
			}
			return next(c)
		}
	}
}

// tunnelSignInKey returns the per-login-code limiter key. Echo also binds XML,
// so any body whose login code cannot be read here is refused: otherwise the
// PIN attempt would escape the per-code count.
func tunnelSignInKey(c echo.Context) (string, error) {
	invalid := fmt.Errorf("%w: invalid payload", response.ErrInvalid)
	request := c.Request()
	mediaType, _, err := mime.ParseMediaType(request.Header.Get(echo.HeaderContentType))
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return "", invalid
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Response(), request.Body, tunnelSignInMaxBody))
	if err != nil {
		return "", invalid
	}
	_ = request.Body.Close()
	request.Body = io.NopCloser(bytes.NewReader(body))

	var req SignInRequest
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.LoginCode) == "" {
		return "", invalid
	}
	return signInRateLimitKey(req.LoginCode), nil
}
