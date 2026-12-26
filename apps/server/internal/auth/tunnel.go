package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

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
	tunnelSignInMaxCode     = 24 // as SignInRequest validates
	tunnelSignInMaxKeys     = 10_000
)

func viaTunnel(c echo.Context) bool {
	return c.Request().Header.Get(TunnelHeader) == "1"
}

type pinLimiters []*RateLimiter

func (l pinLimiters) allow(key string) error {
	for _, limiter := range l {
		if !limiter.Allow(key) {
			return fmt.Errorf("%w: quá nhiều lần thử, vui lòng thử lại sau", response.ErrTooManyRequests)
		}
	}
	return nil
}

type pinLimitersKey struct{}

// WithPINLimiters makes every CheckPIN under ctx count against limiters.
func WithPINLimiters(ctx context.Context, limiters ...*RateLimiter) context.Context {
	return context.WithValue(ctx, pinLimitersKey{}, pinLimiters(limiters))
}

// limitTunnelPINs applies limiters to the PIN checks of a tunnel request. LAN
// requests are left alone.
func limitTunnelPINs(c echo.Context, limiters []*RateLimiter) {
	if viaTunnel(c) {
		c.SetRequest(c.Request().WithContext(WithPINLimiters(c.Request().Context(), limiters...)))
	}
}

// CheckPIN verifies a PIN outside sign-in: Manager approval, Manager
// re-authentication and session unlock. Every such check must use it, so that
// guesses from the Internet share the sign-in limits of the same login code.
func CheckPIN(ctx context.Context, loginCode, pinHash, pin string) (bool, error) {
	limiters, _ := ctx.Value(pinLimitersKey{}).(pinLimiters)
	key := signInRateLimitKey(loginCode)
	if err := limiters.allow(key); err != nil {
		return false, err
	}
	if !VerifyPin(pinHash, pin) {
		return false, nil
	}
	for _, limiter := range limiters {
		limiter.Reset(key)
	}
	return true, nil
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
			if err := (pinLimiters{s.TunnelSignInLimiter, s.TunnelSignInDailyLimiter}).allow(key); err != nil {
				return response.Error(c, err)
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
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.LoginCode) == "" || utf8.RuneCountInString(req.LoginCode) > tunnelSignInMaxCode {
		return "", invalid
	}
	return signInRateLimitKey(req.LoginCode), nil
}
