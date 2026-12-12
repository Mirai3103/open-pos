//go:build integration

package sales_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// staleAuthQueries is what the auth middleware sees when the staff member's
// authority was still valid a moment ago but is gone by the time the command
// pipeline reloads it inside the transaction. It lets a request through the
// middleware gates that the real database state would stop, so the Sales
// handler's own error mapping is what answers.
type staleAuthQueries struct {
	*sqlc.Queries
	// grantRole is added to the roles the middleware derives capabilities
	// from; the database keeps the staff member's real roles.
	grantRole string
	// ignoreRevocation hides a revoked session from the middleware.
	ignoreRevocation bool
}

func (s staleAuthQueries) GetStaffRoles(ctx context.Context, id uuid.UUID) ([]string, error) {
	roles, err := s.Queries.GetStaffRoles(ctx, id)
	if err != nil || s.grantRole == "" {
		return roles, err
	}
	return append(roles, s.grantRole), nil
}

func (s staleAuthQueries) GetSessionByTokenHash(ctx context.Context, hash string) (sqlc.GetSessionByTokenHashRow, error) {
	row, err := s.Queries.GetSessionByTokenHash(ctx, hash)
	if err == nil && s.ignoreRevocation {
		row.RevokedAt = sql.NullTime{}
	}
	return row, err
}

func newStaleAuthServer(t *testing.T, stale func(*sqlc.Queries) staleAuthQueries) (*echo.Echo, *sqlc.Queries) {
	t.Helper()
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)

	e := echo.New()
	e.Validator = httpvalidator.New()
	v1 := e.Group("/api/v1")
	auth.NewSlices(db, q).RegisterRoutes(v1)
	sales.NewSlices(db, q).RegisterRoutes(v1, auth.NewMiddleware(stale(q)))
	return e, q
}

// TestSalesForbiddenKeepsNotAuthorized pins the Sales denial collapse at the
// HTTP boundary: when the command pipeline denies a Sales command, the client
// gets NOT_AUTHORIZED ("not authorized") with 403 for a missing capability and
// 401 for a session that is no longer valid, never the shared FORBIDDEN or
// UNAUTHORIZED rows.
func TestSalesForbiddenKeepsNotAuthorized(t *testing.T) {
	const takeaway = "/api/v1/sales/service-sessions/takeaway"
	body, err := json.Marshal(map[string]any{"request_id": uuid.New()})
	require.NoError(t, err)

	t.Run("barista without sales.operate is 403 NOT_AUTHORIZED", func(t *testing.T) {
		e, q := newStaleAuthServer(t, func(q *sqlc.Queries) staleAuthQueries {
			return staleAuthQueries{Queries: q, grantRole: auth.RoleCashier}
		})
		token := signIn(t, e, q, []string{auth.RoleBarista}, "1357")

		rec := doRequest(t, e, http.MethodPost, takeaway, token, body)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		var env envelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		require.NotNil(t, env.Error)
		assert.Equal(t, "NOT_AUTHORIZED", env.Error.Code)
		assert.Equal(t, "not authorized", env.Error.Message)
	})

	t.Run("revoked session is 401 NOT_AUTHORIZED", func(t *testing.T) {
		e, q := newStaleAuthServer(t, func(q *sqlc.Queries) staleAuthQueries {
			return staleAuthQueries{Queries: q, ignoreRevocation: true}
		})
		token := signIn(t, e, q, []string{auth.RoleCashier}, "2468")
		sess, err := q.GetSessionByTokenHash(context.Background(), auth.HashToken(token))
		require.NoError(t, err)
		require.NoError(t, q.RevokeSession(context.Background(), sess.SessionID))

		rec := doRequest(t, e, http.MethodPost, takeaway, token, body)
		require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		var env envelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		require.NotNil(t, env.Error)
		assert.Equal(t, "NOT_AUTHORIZED", env.Error.Code)
		assert.Equal(t, "not authorized", env.Error.Message)
	})
}
