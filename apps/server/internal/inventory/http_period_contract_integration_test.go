//go:build integration

package inventory_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInventoryMalformedPeriodContract pins what a malformed period answers on
// every Inventory endpoint that takes one. Report routes deny inside the read,
// which audits exactly once; the ledger routes are denied earlier by
// RequireCapability, which writes no audit row.
func TestInventoryMalformedPeriodContract(t *testing.T) {
	e := newServer(t)
	manager := signIn(t, e, auth.RoleManager)
	barista := signIn(t, e, auth.RoleBarista)
	setFeature(t, e, manager, true)
	defer setFeature(t, e, manager, false)

	const (
		from = "2026-12-01T00:00:00Z"
		to   = "2026-12-02T00:00:00Z"
	)
	period := func(from, to, tz string) string {
		v := url.Values{"from": {from}, "to": {to}}
		if tz != "" {
			v.Set("tz_offset_minutes", tz)
		}
		return "?" + v.Encode()
	}
	const (
		notRFC3339 = "invalid report period: from and to must be RFC 3339"
		notInteger = "invalid report period: tz_offset_minutes must be an integer"
		reversed   = "invalid report period: from must be before to"
		tooLong    = "invalid report period: period must not exceed 366 days"
		badOffset  = "invalid report period: tz_offset_minutes must be between -720 and 840"
	)
	badPeriods := []struct {
		query, message string
		tz             bool
	}{
		{query: "", message: notRFC3339},
		{query: period("nope", to, ""), message: notRFC3339},
		{query: period(to, from, ""), message: reversed},
		{query: period("2025-01-01T00:00:00Z", to, ""), message: tooLong},
		{query: period(from, to, "abc"), message: notInteger, tz: true},
		{query: period(from, to, "841"), message: badOffset, tz: true},
	}

	get := func(path, token string) (*httptest.ResponseRecorder, string, string) {
		rec := do(t, e, http.MethodGet, apiInv+path, token, nil)
		var env struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		if rec.Code != http.StatusOK {
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
		}
		return rec, env.Error.Code, env.Error.Message
	}
	denials := func(operation string) int {
		var n int
		require.NoError(t, invTestDB.QueryRow(`
			SELECT count(*) FROM audit_events
			WHERE event_type = 'inventory.authorization_denied' AND details->>'operation' = $1`,
			operation).Scan(&n))
		return n
	}

	stockCard := "/ingredients/" + uuid.NewString() + "/stock-card"
	for _, ep := range []struct {
		path, operation string
		audited, tz     bool
	}{
		{"/reports/gross-profit", "inventory.report.gross_profit", true, true},
		{"/reports/stock-movement", "inventory.report.stock_movement", true, true},
		{"/reports/purchasing", "inventory.report.purchasing", true, true},
		{"/reports/shrinkage", "inventory.report.shrinkage", true, true},
		{"/reports/export.xlsx", "inventory.report.export_xlsx", true, true},
		{stockCard, "", false, true},
		{"/receipts", "", false, false},
		{"/batch-productions", "", false, false},
	} {
		for _, bad := range badPeriods {
			t.Run(ep.path+bad.query, func(t *testing.T) {
				rec, code, message := get(ep.path+bad.query, manager)
				if bad.tz && !ep.tz {
					assert.Equal(t, http.StatusOK, rec.Code, "the lists ignore tz_offset_minutes")
					return
				}
				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
				assert.Equal(t, "INVALID_PERIOD", code)
				assert.Equal(t, bad.message, message)

				before := denials(ep.operation)
				rec, code, _ = get(ep.path+bad.query, barista)
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
				assert.Equal(t, "FORBIDDEN", code)
				want := before
				if ep.audited {
					want++
				}
				assert.Equal(t, want, denials(ep.operation))
			})
		}
	}

	t.Run("export section", func(t *testing.T) {
		path := "/reports/export.xlsx" + period(from, to, "") + "&section=nope"
		rec, code, message := get(path, manager)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "INVALID_SECTION", code)
		assert.Equal(t, `invalid report section: unsupported export section "nope"`, message)

		before := denials("inventory.report.export_xlsx")
		rec, _, _ = get(path, barista)
		require.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, before+1, denials("inventory.report.export_xlsx"))
	})

	t.Run("a bad ingredient id is reported before a bad period", func(t *testing.T) {
		rec, code, _ := get("/ingredients/nope/stock-card", manager)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "INVALID_INPUT", code)
	})
}
