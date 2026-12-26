package auth

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/labstack/echo/v4"
)

type Slices struct {
	Middleware    *Middleware
	SignInLimiter *RateLimiter
	UnlockLimiter *RateLimiter

	// Internet sign-ins are counted apart from the LAN so an outsider cannot
	// lock out staff working in the shop.
	TunnelSignInLimiter      *RateLimiter
	TunnelSignInDailyLimiter *RateLimiter
	Bootstrap                *BootstrapManagerHandler
	SignIn                   *SignInHandler
	Unlock                   *UnlockSessionHandler
	GetSession               *GetSessionHandler
	Lock                     *LockSessionHandler
	SignOut                  *SignOutHandler
	DeclareWorkspace         *DeclareWorkspaceHandler
	RecordActivity           *RecordActivityHandler
	ListIdentities           *ListIdentitiesHandler

	stopCleanup []func()
	closeOnce   sync.Once
}

func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	signInLimiter := NewRateLimiter(5, 15*time.Minute)
	unlockLimiter := NewRateLimiter(3, 5*time.Minute)
	tunnelLimiter := NewRateLimiter(tunnelSignInMaxAttempts, tunnelSignInWindow).WithMaxKeys(tunnelSignInMaxKeys)
	tunnelDailyLimiter := NewRateLimiter(tunnelSignInDailyMax, tunnelSignInDailyWindow).WithMaxKeys(tunnelSignInMaxKeys)
	stopSignInCleanup := signInLimiter.StartCleanup()
	stopUnlockCleanup := unlockLimiter.StartCleanup()

	return &Slices{
		stopCleanup:              []func(){stopSignInCleanup, stopUnlockCleanup, tunnelLimiter.StartCleanup(), tunnelDailyLimiter.StartCleanup()},
		Middleware:               NewMiddleware(queries, tunnelLimiter, tunnelDailyLimiter),
		SignInLimiter:            signInLimiter,
		UnlockLimiter:            unlockLimiter,
		Bootstrap:                NewBootstrapManagerHandler(db, queries),
		SignIn:                   NewSignInHandler(queries, signInLimiter, tunnelLimiter, tunnelDailyLimiter),
		TunnelSignInLimiter:      tunnelLimiter,
		TunnelSignInDailyLimiter: tunnelDailyLimiter,
		Unlock:                   NewUnlockSessionHandler(db, queries, unlockLimiter),
		GetSession:               NewGetSessionHandler(queries),
		Lock:                     NewLockSessionHandler(queries),
		SignOut:                  NewSignOutHandler(queries),
		DeclareWorkspace:         NewDeclareWorkspaceHandler(queries),
		RecordActivity:           NewRecordActivityHandler(queries),
		ListIdentities:           NewListIdentitiesHandler(queries),
	}
}

// Close stops the rate limiters' background cleanup goroutines started by
// NewSlices. It is safe to call more than once.
func (s *Slices) Close() {
	s.closeOnce.Do(func() {
		for _, stop := range s.stopCleanup {
			stop()
		}
	})
}

func (s *Slices) RegisterRoutes(v1 *echo.Group) {
	// Auth routes
	authGroup := v1.Group("/auth")
	authGroup.POST("/bootstrap", s.Bootstrap.HandleHTTP)
	authGroup.GET("/identities", s.ListIdentities.HandleHTTP)
	authGroup.POST("/sign-in", s.SignIn.HandleHTTP, s.limitSignIn())
	authGroup.GET("/session", s.GetSession.HandleHTTP)
	limitPINs := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			limitTunnelPINs(c, s.Middleware.tunnelLimiters)
			return next(c)
		}
	}
	authGroup.POST("/unlock", s.Unlock.HandleHTTP, limitPINs, s.Middleware.RateLimit(s.UnlockLimiter, func(c echo.Context) string {
		return unlockRateLimitKey(extractToken(c))
	}))
	authGroup.POST("/lock", s.Lock.HandleHTTP, s.Middleware.RequireAuth())
	authGroup.POST("/sign-out", s.SignOut.HandleHTTP, s.Middleware.RequireAuth())
	authGroup.POST("/workspace", s.DeclareWorkspace.HandleHTTP, s.Middleware.RequireAuth())
	authGroup.POST("/activity", s.RecordActivity.HandleHTTP, s.Middleware.RequireAuth())

}

func signInRequestRateLimitKey(c echo.Context) string {
	request := c.Request()
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return signInRateLimitKey(c.RealIP())
	}
	_ = request.Body.Close()
	request.Body = io.NopCloser(bytes.NewReader(body))

	var req SignInRequest
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.LoginCode) == "" {
		return signInRateLimitKey(c.RealIP())
	}
	return signInRateLimitKey(req.LoginCode)
}

func signInRateLimitKey(loginCode string) string {
	return "sign-in:" + strings.ToUpper(strings.TrimSpace(loginCode))
}

func unlockRateLimitKey(token string) string {
	return "unlock:" + HashToken(token)
}
