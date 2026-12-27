//go:build integration

package reports_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReportsMalformedInputContract pins, for every reports endpoint, what a
// malformed request answers: an unauthorized caller is denied and audited
// exactly once, and only an authorized caller learns what was malformed.
func TestReportsMalformedInputContract(t *testing.T) {
	f := newReportsAuthFixture(t)

	const (
		from = "2026-12-01T00:00:00Z"
		to   = "2026-12-02T00:00:00Z"
	)
	period := func(from, to, tz string) string {
		v := url.Values{"from": {from}, "to": {to}}
		if tz != "" {
			v.Set("tz_offset_minutes", tz)
		}
		return v.Encode()
	}
	type badQuery struct{ query, code, message string }
	badPeriods := []badQuery{
		{"", "INVALID_PERIOD", "invalid report period: from and to must be RFC 3339"},
		{period("nope", to, ""), "INVALID_PERIOD", "invalid report period: from and to must be RFC 3339"},
		{period(from, to, "abc"), "INVALID_PERIOD", "invalid report period: tz_offset_minutes must be an integer"},
		{period(to, from, ""), "INVALID_PERIOD", "invalid report period: from must be before to"},
		{period("2025-01-01T00:00:00Z", to, ""), "INVALID_PERIOD", "invalid report period: period must not exceed 366 days"},
		{period(from, to, "841"), "INVALID_PERIOD", "invalid report period: tz_offset_minutes must be between -720 and 840"},
	}

	type request struct {
		path, operation string
		badQuery
	}
	var requests []request
	for path, operation := range map[string]string{
		"overview": "reports.overview", "products": "reports.products", "shifts": "reports.shifts",
		"operations": "reports.operations", "promotions": "reports.promotions", "export.xlsx": "reports.export_xlsx",
	} {
		for _, bad := range badPeriods {
			requests = append(requests, request{path + "?" + bad.query, operation, bad})
		}
	}
	requests = append(requests,
		request{"export.xlsx?" + period(from, to, "") + "&section=nope", "reports.export_xlsx", badQuery{
			code: "INVALID_INPUT", message: `invalid input data: unsupported export section "nope"`}},
		request{"shifts/not-a-uuid/handover", "reports.shift_handover", badQuery{
			code: "INVALID_INPUT", message: "invalid input data: invalid shiftId UUID: not-a-uuid"}},
		request{"shifts/not-a-uuid/detail", "reports.shift_detail", badQuery{
			code: "INVALID_INPUT", message: "invalid input data: invalid shiftId UUID: not-a-uuid"}},
	)

	for _, r := range requests {
		t.Run(r.path, func(t *testing.T) {
			allowed := f.get("/api/v1/reports/"+r.path, f.manager.token)
			require.Equal(t, http.StatusBadRequest, allowed.Code, allowed.Body.String())
			env := decodeEnvelope(t, allowed)
			assert.Equal(t, r.code, env.Error.Code)
			assert.Equal(t, r.message, env.Error.Message)

			before := f.auditDenialCount(t, f.barista.actor.StaffID)
			denied := f.get("/api/v1/reports/"+r.path, f.barista.token)
			require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
			assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, denied).Error.Code)
			assert.Equal(t, before+1, f.auditDenialCount(t, f.barista.actor.StaffID), "exactly one denial row")

			var operation, reason string
			require.NoError(t, f.db.QueryRow(`
				SELECT details->>'operation', details->>'reason' FROM audit_events
				WHERE event_type = 'reports.authorization_denied' AND actor_id = $1
				ORDER BY occurred_at DESC, id DESC LIMIT 1`, f.barista.actor.StaffID).Scan(&operation, &reason))
			assert.Equal(t, r.operation, operation)
			assert.True(t, strings.HasPrefix(reason, "forbidden"), reason)
		})
	}
}
