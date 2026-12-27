# Report Period Pipeline Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Report reads authorize before they parse the period, in one function, and `command.ExecuteRead` audits every denial, including one returned by the read body.

**Architecture:** A new package `internal/platform/period` owns the period type, its parser and validator, and `period.ExecuteRead`, which wraps `command.ExecuteRead`. Reads in `internal/reports` and `internal/inventory` take an unparsed `period.Raw`. All pre-check calls disappear.

**Tech Stack:** Go, Echo, sqlc, PostgreSQL; testify; build tag `integration`.

**Spec:** `docs/superpowers/specs/2026-12-27-report-period-pipeline-design.md`. Read it before any task.

Diffs are complete and can be saved to a file and applied with `git apply` from the repository root. The code below was compiled, linted and tested as a prototype on `a58cb9f`, one step at a time, then reverted. If the surrounding code has moved since, keep the intent and adapt the context lines.

## Global Constraints

- Go commands run from `apps/server`; `git` paths are shown from the repository root.
- HTTP status, code and message stay the same except for the exceptions in spec section 6.
- An unauthorized caller with malformed input gets 403 and exactly one denial row, never a 400.
- Keep edits in `stockreads.go` and `report_stock_movement.go` to the lines shown: issue #60 edits the same files.
- No SQL, Swagger annotation, or web change, so no code generation is needed.
- One commit per task, conventional message, no attribution trailer. Every commit must be green alone. Do not push or open a PR unless asked.
- Integration tests need the running Postgres and a private database name. Do not restart the container:

  ```bash
  export TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w66_test?sslmode=disable'
  ```
- The machine is short on RAM: test only the packages named, at most two at a time (`-p 2`). CI runs the full suite.

## Review Focus

1. **Double audit.** The pipeline change and the removal of Reports' own auditing are one commit (Task 2). Splitting them records a cashier's refused handover twice.
2. **The two stock lists ignore `tz_offset_minutes`.** `?tz_offset_minutes=abc` on `/inventory/receipts` must stay 200 (Task 6).
3. **Handover does not disclose existence.** A Cashier still gets 403 for an unknown shift; a malformed UUID gives 400 only to someone holding one of the two capabilities (Task 4).

## File Structure

| Path under `apps/server/internal` | Responsibility |
|---|---|
| `platform/period/period.go` | `Raw`, `Period`, the parser, the validator, calendar helpers |
| `platform/period/read.go` | `period.ExecuteRead`: authorize, parse, run |
| `platform/command/read.go` | audits a denial returned by the body |
| `reports/executor.go`, `inventory/executor.go` | one `executePeriodRead` wrapper each; no pre-checks |
| `reports/period.go` | aliases, plus `Round1` and `SafePct` |

---

### Task 1: Pin today's HTTP contract

These tests pass on unchanged code. They protect every later task.

**Files (create):**
- `apps/server/internal/reports/http_contract_integration_test.go`
- `apps/server/internal/inventory/http_period_contract_integration_test.go`

- [x] **Step 1: Write the Reports contract test**

```go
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
	f := newReportsFixture(t)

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
```

- [x] **Step 2: Write the Inventory contract test**

```go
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
	)
	// An empty message is asserted by code only: Inventory's wording for these
	// two faults is replaced by the shared validator's (spec section 6).
	badPeriods := []struct {
		query, message string
		tz             bool
	}{
		{query: "", message: notRFC3339},
		{query: period("nope", to, ""), message: notRFC3339},
		{query: period(to, from, ""), message: reversed},
		{query: period("2025-01-01T00:00:00Z", to, "")},
		{query: period(from, to, "abc"), message: notInteger, tz: true},
		{query: period(from, to, "841"), tz: true},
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
				if bad.message != "" {
					assert.Equal(t, bad.message, message)
				}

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
```

- [x] **Step 3: Run both; expect PASS without touching production code**

```bash
go test -count=1 -p 2 -tags=integration -run Contract ./internal/reports/ ./internal/inventory/
```

- [x] **Step 4: Commit**

```bash
git add apps/server/internal/reports apps/server/internal/inventory
git commit -m "test(reports): pin the malformed-input contract of every report endpoint"
```

---

### Task 2: Audit body denials in the pipeline

**Files:**
- Modify: `apps/server/internal/platform/command/read.go`, `apps/server/internal/platform/command/policy.go`, `apps/server/internal/reports/executor.go`
- Test: `apps/server/internal/platform/command/pipeline_integration_test.go`

- [x] **Step 1: Add the failing test** before `TestMutationGate`

```go
func TestReadBodyDenialIsAuditedOnce(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name     string
		policy   command.Policy
		denial   error
		wantRows int
	}{
		{"bare forbidden", lenientPolicy, command.ErrForbidden, 1},
		{"wrapped unauthorized", lenientPolicy, fmt.Errorf("%w: not the owner", command.ErrUnauthorized), 1},
		{"slice security denial", lenientPolicy, errProbeWrongPIN, 1},
		{"policy does not audit reads", strictPolicy, command.ErrForbidden, 0},
		{"ordinary error", lenientPolicy, errors.New("boom"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner, q := newRunner(t, tc.policy)
			cashier := newIdentity(t, q, auth.RoleCashier)
			op := newOperation()

			got, err := command.ExecuteRead(ctx, runner, cashier.Actor, command.ReadSpec{Operation: op},
				func(command.ReadContext) (string, error) { return "partial", tc.denial })
			require.Equal(t, tc.denial, err, "the body's own error is returned unchanged")
			assert.Empty(t, got, "a denied read returns no data")

			rows := auditRows(t, op)
			require.Len(t, rows, tc.wantRows)
			if tc.wantRows > 0 {
				assert.Equal(t, auditRow{
					EventType: probeDenialEvent,
					ActorID:   uuid.NullUUID{UUID: cashier.StaffID, Valid: true},
					SessionID: uuid.NullUUID{UUID: cashier.SessionID, Valid: true},
					Reason:    tc.denial.Error(),
				}, rows[0])
			}
		})
	}

	t.Run("a reload denial never reaches the body", func(t *testing.T) {
		runner, q := newRunner(t, lenientPolicy)
		cashier := newIdentity(t, q, auth.RoleCashier)
		op := newOperation()
		_, err := command.ExecuteRead(ctx, runner,
			command.Actor{StaffID: cashier.StaffID, SessionID: uuid.New()}, command.ReadSpec{Operation: op},
			func(command.ReadContext) (int, error) {
				t.Error("read body must not run")
				return 0, command.ErrForbidden
			})
		require.ErrorIs(t, err, command.ErrUnauthorized)
		assert.Len(t, auditRows(t, op), 1)
	})
}
```

- [x] **Step 2: Run it; expect FAIL** in `bare_forbidden`, `wrapped_unauthorized` and `slice_security_denial` (no rows recorded)

```bash
go test -count=1 -tags=integration -run TestReadBodyDenial ./internal/platform/command/
```

- [x] **Step 3: Audit in the pipeline, and in the same commit stop auditing in Reports**

```diff
--- a/apps/server/internal/platform/command/policy.go
+++ b/apps/server/internal/platform/command/policy.go
@@ -36,6 +36,6 @@ type Policy struct {
 	// SecurityDenials lists slice sentinels, beyond ErrUnauthorized,
 	// ErrForbidden and ErrInvalidManagerPIN (all built in), that count as
-	// security denials when a Gate returns them, so their evidence is recorded
-	// and committed.
+	// security denials when a Gate or a read body returns them, so their
+	// evidence is recorded and committed.
 	SecurityDenials []error

--- a/apps/server/internal/platform/command/read.go
+++ b/apps/server/internal/platform/command/read.go
@@ -31,7 +31,10 @@ type ReadContext struct {
 // snapshot.
 //
-// When the Policy audits read denials, the read transaction is ended first
-// and the denial is recorded best-effort in a separate write transaction; the
-// original denial is returned either way.
+// A denial comes from the authority reload, from Required, or from fn itself:
+// fn may return a security denial (Policy.IsSecurityDenial) when the decision
+// needs the rows it reads, and must not audit it. When the Policy audits read
+// denials, the read transaction is ended first and the denial is recorded
+// best-effort, once, in a separate write transaction; the original denial is
+// returned either way.
 func ExecuteRead[T any](ctx context.Context, r *Runner, actor Actor,
 	spec ReadSpec,
@@ -70,4 +73,7 @@ func ExecuteRead[T any](ctx context.Context, r *Runner, actor Actor,
 	result, err := fn(ReadContext{Queries: q, Actor: actor, Capabilities: caps})
 	if err != nil {
+		if r.policy.IsSecurityDenial(err) {
+			return deny(authority, err)
+		}
 		return zero, err
 	}
--- a/apps/server/internal/reports/executor.go
+++ b/apps/server/internal/reports/executor.go
@@ -4,12 +4,7 @@
 	"context"
 	"database/sql"
-	"encoding/json"
-	"errors"
-	"log/slog"
-	"time"

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
-	"github.com/google/uuid"
 )

@@ -105,61 +100,11 @@ func(rc command.ReadContext) (T, error) {
 }

-// ExecuteReadContext runs a Reports read in a read-only repeatable-read
-// transaction with Required set to nil so the caller can perform dual-path
-// authorization (e.g., ShiftHandover) against reloaded capabilities and row
-// ownership. Because command.ExecuteRead only audits denials from authority
-// reload and Required verification, any ErrForbidden or ErrUnauthorized
-// returned by fn itself is audited here in a separate best-effort write
-// transaction without double-auditing reload denials.
+// ExecuteReadContext runs a Reports read with no Required capability, so the
+// body can authorize against the reloaded capabilities and row ownership. The
+// pipeline audits a denial the body returns.
 func ExecuteReadContext[T any](ctx context.Context, r *Runner, actor Actor,
 	operation string,
 	fn func(command.ReadContext) (T, error),
 ) (T, error) {
-	enteredBody := false
-	result, err := command.ExecuteRead(ctx, r, actor,
-		command.ReadSpec{Operation: operation, Required: nil},
-		func(rc command.ReadContext) (T, error) {
-			enteredBody = true
-			return fn(rc)
-		})
-	if enteredBody && (errors.Is(err, ErrForbidden) || errors.Is(err, ErrUnauthorized)) {
-		auditReadBodyDenial(ctx, r, actor, operation, err)
-	}
-	return result, err
-}
-
-func auditReadBodyDenial(ctx context.Context, r *Runner, actor Actor, operation string, denialErr error) {
-	tx, err := r.DB().BeginTx(ctx, nil)
-	if err != nil {
-		slog.Error("begin read denial audit transaction", "operation", operation, "error", err)
-		return
-	}
-	defer tx.Rollback() //nolint:errcheck
-
-	details, _ := json.Marshal(map[string]string{
-		"operation": operation,
-		"reason":    denialErr.Error(),
-	})
-	if _, err := r.Queries().WithTx(tx).InsertAuditEvent(ctx, sqlc.InsertAuditEventParams{
-		EventType:  EventAuthorizationDenied,
-		ActorID:    uuid.NullUUID{UUID: actor.StaffID, Valid: true},
-		SessionID:  uuid.NullUUID{UUID: actor.SessionID, Valid: true},
-		Details:    details,
-		OccurredAt: time.Now(),
-	}); err != nil {
-		slog.Error("insert denial audit event",
-			"operation", operation,
-			"reason", denialErr.Error(),
-			"staff_identity_id", actor.StaffID,
-			"error", err)
-		return
-	}
-	if err := tx.Commit(); err != nil {
-		slog.Error("commit read denial audit transaction", "operation", operation, "error", err)
-		return
-	}
-	slog.Warn("reports authorization denied",
-		"operation", operation,
-		"reason", denialErr.Error(),
-		"staff_identity_id", actor.StaffID)
+	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{Operation: operation}, fn)
 }
```

- [x] **Step 4: Run; expect PASS.** `TestReportsAuthorizationMatrix` proves a refused handover still writes exactly one row.

```bash
go test -count=1 -p 2 -tags=integration ./internal/platform/command/ ./internal/reports/
```

- [x] **Step 5: Commit**

```bash
git add apps/server/internal/platform/command apps/server/internal/reports
git commit -m "refactor(command): audit security denials returned by a read body"
```

---

### Task 3: The period module

**Files:**
- Create: `apps/server/internal/platform/period/period.go`, `apps/server/internal/platform/period/read.go`, `apps/server/internal/platform/period/period_test.go`
- Test: `apps/server/internal/platform/command/pipeline_integration_test.go`

`internal/reports` is not touched yet, so the calendar helpers exist twice until Task 4.

- [x] **Step 1: Write the unit tests.** Start `period_test.go` with:

```go
package period

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)
```

```go
func TestRawParse(t *testing.T) {
	const (
		from = "2026-12-01T00:00:00+07:00"
		to   = "2026-12-02T00:00:00.5+07:00"
	)
	for _, tc := range []struct {
		name string
		raw  Raw
		want string
	}{
		{"missing", Raw{}, "from and to must be RFC 3339"},
		{"date only", Raw{From: "2026-12-01", To: to}, "from and to must be RFC 3339"},
		{"bad to", Raw{From: from, To: "nope"}, "from and to must be RFC 3339"},
		{"instants are checked before the offset", Raw{From: "nope", To: to, TZOffsetMinutes: "x"}, "from and to must be RFC 3339"},
		{"offset not an integer", Raw{From: from, To: to, TZOffsetMinutes: "7.5"}, "tz_offset_minutes must be an integer"},
		{"offset is checked before the order", Raw{From: to, To: from, TZOffsetMinutes: "x"}, "tz_offset_minutes must be an integer"},
		{"zero instant", Raw{From: "0001-01-01T00:00:00Z", To: "0001-01-02T00:00:00Z"}, "from and to are required"},
		{"reversed", Raw{From: to, To: from}, "from must be before to"},
		{"too long", Raw{From: "2025-01-01T00:00:00Z", To: to}, "period must not exceed 366 days"},
		{"offset out of range", Raw{From: from, To: to, TZOffsetMinutes: "-721"}, "tz_offset_minutes must be between -720 and 840"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.raw.Parse()
			require.ErrorIs(t, err, ErrInvalid)
			assert.EqualError(t, err, "invalid report period: "+tc.want)
			assert.Zero(t, got)
		})
	}

	got, err := Raw{From: from, To: to, TZOffsetMinutes: "420"}.Parse()
	require.NoError(t, err)
	assert.True(t, got.From.Equal(time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC)))
	assert.Equal(t, 24*time.Hour+500*time.Millisecond, got.To.Sub(got.From))
	assert.Equal(t, 420, got.TZOffsetMinutes)

	got, err = Raw{From: from, To: to}.Parse()
	require.NoError(t, err)
	assert.Zero(t, got.TZOffsetMinutes, "an absent offset means UTC")
}

func TestFromValues(t *testing.T) {
	v := url.Values{"from": {"a", "ignored"}, "to": {"b"}, "tz_offset_minutes": {"c"}}
	assert.Equal(t, Raw{From: "a", To: "b", TZOffsetMinutes: "c"}, FromValues(v))
	assert.Equal(t, Raw{}, FromValues(nil))
}
```

Then copy these six tests from `internal/reports/period_test.go`: `TestValidatePeriod` (rename to `TestPeriodValidate`), `TestPeriodQueryLocation`, `TestPeriodQueryDayKeys`, `TestPeriodQueryPrevious`, `TestPeriodQueryIncludesNow` and `TestPeriodQueryPreviousComparable`. In the copies replace `PeriodQuery` with `Period`, `MaxReportDays` with `MaxDays`, `ErrInvalidPeriod` with `ErrInvalid`, and `ValidatePeriod(tc.query)` with `tc.query.Validate()`.

- [x] **Step 2: Write the pipeline ordering test** in `pipeline_integration_test.go`, before `TestMutationGate`. Import `internal/platform/period`.

```go
// TestPeriodReadAuthorizesBeforeParsing is the one place the ordering of
// ADR-097 is decided: authority, capability, then the period, then the body.
func TestPeriodReadAuthorizesBeforeParsing(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, lenientPolicy)
	valid := period.Raw{From: "2026-12-01T00:00:00Z", To: "2026-12-02T00:00:00Z", TZOffsetMinutes: "420"}
	malformed := period.Raw{From: "nope", To: "nope"}
	reversed := period.Raw{From: valid.To, To: valid.From}

	read := func(actor command.Actor, op string, raw period.Raw) (ran bool, err error) {
		_, err = period.ExecuteRead(ctx, runner, actor,
			command.ReadSpec{Operation: op, Required: []string{capAdminister}}, raw,
			func(rc command.ReadContext, p period.Period) (int, error) {
				ran = true
				assert.NotNil(t, rc.Queries)
				assert.Equal(t, 24*time.Hour, p.To.Sub(p.From))
				assert.Equal(t, 420, p.TZOffsetMinutes)
				return 1, nil
			})
		return ran, err
	}

	manager := newIdentity(t, q, auth.RoleManager)
	barista := newIdentity(t, q, auth.RoleBarista)
	unknownSession := command.Actor{StaffID: manager.StaffID, SessionID: uuid.New()}

	for _, tc := range []struct {
		name     string
		actor    command.Actor
		raw      period.Raw
		wantErr  error
		wantRows int
	}{
		{"no session, malformed", unknownSession, malformed, command.ErrUnauthorized, 1},
		{"no capability, malformed", barista.Actor, malformed, command.ErrForbidden, 1},
		{"no capability, out of bounds", barista.Actor, reversed, command.ErrForbidden, 1},
		{"no capability, valid", barista.Actor, valid, command.ErrForbidden, 1},
		{"authorized, malformed", manager.Actor, malformed, period.ErrInvalid, 0},
		{"authorized, out of bounds", manager.Actor, reversed, period.ErrInvalid, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := newOperation()
			ran, err := read(tc.actor, op, tc.raw)
			require.ErrorIs(t, err, tc.wantErr)
			assert.False(t, ran, "the body must not run")
			assert.Len(t, auditRows(t, op), tc.wantRows)
		})
	}

	t.Run("authorized, valid", func(t *testing.T) {
		op := newOperation()
		ran, err := read(manager.Actor, op, valid)
		require.NoError(t, err)
		assert.True(t, ran)
		assert.Empty(t, auditRows(t, op))
	})
}
```

- [x] **Step 3: Run; expect a build failure** (`period` does not exist)

```bash
go vet -tags=integration ./internal/platform/period ./internal/platform/command
```

- [x] **Step 4: Write `period.go`**

```go
// Package period is the report period every business report shares: the
// half-open interval [From, To) with the client's UTC offset, its one parser
// and validator, and the authorized read that parses it.
//
// A report takes a Raw period and runs through ExecuteRead, so a malformed
// period from an unauthorized caller is denied and audited like any other
// request, never answered with what was malformed (ADR-097).
package period

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// MaxDays bounds the span of one period.
const MaxDays = 366

const (
	minTZOffsetMinutes = -720
	maxTZOffsetMinutes = 840
)

// ErrInvalid is returned for a period that cannot be parsed or is out of
// bounds. Slices alias it and map it to 400 INVALID_PERIOD.
var ErrInvalid = errors.New("invalid report period")

// Raw is a period as the request carried it, not yet parsed.
type Raw struct {
	From            string
	To              string
	TZOffsetMinutes string
}

// FromValues reads the from, to and tz_offset_minutes query parameters. It
// cannot fail: ExecuteRead reports what is malformed, after authorization.
func FromValues(v url.Values) Raw {
	return Raw{From: v.Get("from"), To: v.Get("to"), TZOffsetMinutes: v.Get("tz_offset_minutes")}
}

// Parse parses and validates the period. An empty offset means UTC. Reports
// reach it through ExecuteRead; calling it before authorization breaks
// ADR-097.
func (r Raw) Parse() (Period, error) {
	from, errFrom := time.Parse(time.RFC3339, r.From)
	to, errTo := time.Parse(time.RFC3339, r.To)
	if errFrom != nil || errTo != nil {
		return Period{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalid)
	}
	offset := 0
	if r.TZOffsetMinutes != "" {
		parsed, err := strconv.Atoi(r.TZOffsetMinutes)
		if err != nil {
			return Period{}, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalid)
		}
		offset = parsed
	}
	p := Period{From: from, To: to, TZOffsetMinutes: offset}
	if err := p.Validate(); err != nil {
		return Period{}, err
	}
	return p, nil
}

// Period is the half-open interval [From, To) and the client's UTC offset in
// minutes, used for local day and hour bucketing.
type Period struct {
	From            time.Time
	To              time.Time
	TZOffsetMinutes int
}

// Validate checks that From is before To, the span is at most MaxDays, and
// TZOffsetMinutes is within [-720, 840].
func (p Period) Validate() error {
	if p.From.IsZero() || p.To.IsZero() {
		return fmt.Errorf("%w: from and to are required", ErrInvalid)
	}
	if !p.From.Before(p.To) {
		return fmt.Errorf("%w: from must be before to", ErrInvalid)
	}
	if p.To.Sub(p.From) > MaxDays*24*time.Hour {
		return fmt.Errorf("%w: period must not exceed %d days", ErrInvalid, MaxDays)
	}
	if p.TZOffsetMinutes < minTZOffsetMinutes || p.TZOffsetMinutes > maxTZOffsetMinutes {
		return fmt.Errorf("%w: tz_offset_minutes must be between %d and %d",
			ErrInvalid, minTZOffsetMinutes, maxTZOffsetMinutes)
	}
	return nil
}

// Location returns a fixed timezone for the client's UTC offset.
func (p Period) Location() *time.Location {
	return time.FixedZone("client", p.TZOffsetMinutes*60)
}

// Previous returns the immediately preceding period of equal duration [From-d, From).
func (p Period) Previous() Period {
	d := p.To.Sub(p.From)
	return Period{
		From:            p.From.Add(-d),
		To:              p.From,
		TZOffsetMinutes: p.TZOffsetMinutes,
	}
}

// PreviousComparable returns the comparison window for Overview deltas. For a
// finished period it returns Previous() with partial=false. When [From, To)
// includes now (e.g. "Hôm nay" or "7 ngày"), it compares against the same
// elapsed duration from the start of the preceding period so partial days do
// not compare unfairly against a full prior day.
func (p Period) PreviousComparable(now time.Time) (prev Period, partial bool) {
	if !p.IncludesNow(now) {
		return p.Previous(), false
	}
	d := p.To.Sub(p.From)
	prevFrom := p.From.Add(-d)
	elapsed := now.Sub(p.From)
	if elapsed < 0 {
		elapsed = 0
	}
	prevTo := prevFrom.Add(elapsed)
	if prevTo.After(p.From) {
		prevTo = p.From
	}
	return Period{
		From:            prevFrom,
		To:              prevTo,
		TZOffsetMinutes: p.TZOffsetMinutes,
	}, true
}

// DayKeys returns every contiguous local calendar date (YYYY-MM-DD) overlapped
// by the half-open interval [From, To) in Location().
func (p Period) DayKeys() []string {
	if !p.From.Before(p.To) {
		return []string{}
	}
	loc := p.Location()
	start := p.From.In(loc)
	last := p.To.Add(-time.Nanosecond).In(loc)

	cur := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
	end := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, loc)

	keys := make([]string, 0, int(end.Sub(cur)/(24*time.Hour))+1)
	for !cur.After(end) {
		keys = append(keys, cur.Format("2006-01-02"))
		cur = cur.AddDate(0, 0, 1)
	}
	return keys
}

// IncludesNow reports whether now falls within the half-open interval [From, To).
func (p Period) IncludesNow(now time.Time) bool {
	return !now.Before(p.From) && now.Before(p.To)
}
```

- [x] **Step 5: Write `read.go`**

```go
package period

import (
	"context"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
)

// ExecuteRead is command.ExecuteRead for a read over a period: raw is parsed
// inside the read, after the authority reload and spec.Required, so an
// unauthorized caller is denied and audited whatever the period holds. fn runs
// only with a valid Period.
func ExecuteRead[T any](ctx context.Context, r *command.Runner, actor command.Actor,
	spec command.ReadSpec, raw Raw,
	fn func(command.ReadContext, Period) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor, spec, func(rc command.ReadContext) (T, error) {
		p, err := raw.Parse()
		if err != nil {
			var zero T
			return zero, err
		}
		return fn(rc, p)
	})
}
```

- [x] **Step 6: Run; expect PASS**

```bash
go test -count=1 -p 2 -tags=integration ./internal/platform/period/ ./internal/platform/command/
```

- [x] **Step 7: Commit**

```bash
git add apps/server/internal/platform
git commit -m "feat(period): add the shared report period and its authorized read"
```

---

### Task 4: Move Reports onto the period module

**Files (modify, under `apps/server/internal/reports/`):** `executor.go`, `period.go`, `overview.go`, `products.go`, `shifts.go`, `operations.go`, `promotions.go`, `export.go`, `http.go`, `period_test.go`, `export_test.go`

- [ ] **Step 1: Reduce `period.go`** to the following header, followed by the existing `Round1` and `SafePct` unchanged

```go
package reports

import (
	"math"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
)

// PeriodQuery is the parsed, validated period a report body receives.
type PeriodQuery = period.Period

// ErrInvalidPeriod is the shared period sentinel, aliased for the HTTP mapping.
var ErrInvalidPeriod = period.ErrInvalid
```

- [ ] **Step 2: Replace the wrappers in `executor.go`.** `CheckAccess`, `CheckHandoverAccess`, `ExecuteRead` and `ExecuteReadContext` are deleted.

```diff
--- a/apps/server/internal/reports/executor.go
+++ b/apps/server/internal/reports/executor.go
@@ -7,4 +7,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 )

@@ -65,46 +66,15 @@ func NewReads(r *Runner) *Reads {
 }

-// CheckAccess verifies requiredCapability inside a read snapshot so malformed
-// query parameters from unauthorized callers are still audited as 403 denials.
-func (r *Reads) CheckAccess(ctx context.Context, actor Actor, operation, requiredCapability string) error {
-	_, err := ExecuteRead(ctx, r.runner, actor, operation, requiredCapability, func(*sqlc.Queries) (struct{}, error) {
-		return struct{}{}, nil
-	})
-	return err
-}
-
-// CheckHandoverAccess verifies that actor holds either reports.view or
-// sales_shift.operate before returning a 400 error on malformed shiftId paths.
-func (r *Reads) CheckHandoverAccess(ctx context.Context, actor Actor) error {
-	_, err := ExecuteReadContext(ctx, r.runner, actor, OpShiftHandover, func(rc command.ReadContext) (struct{}, error) {
-		if !hasCapability(rc.Capabilities, CapReportsView) && !hasCapability(rc.Capabilities, CapSalesShiftOperate) {
-			return struct{}{}, ErrForbidden
-		}
-		return struct{}{}, nil
-	})
-	return err
-}
-
-// ExecuteRead runs a Reports read in a read-only repeatable-read transaction
-// after verifying requiredCapability, so the capability check and every query
-// observe one snapshot (ADR-048). A denial is audited under operation.
-func ExecuteRead[T any](ctx context.Context, r *Runner, actor Actor,
-	operation string, requiredCapability string,
-	fn func(*sqlc.Queries) (T, error),
+// executePeriodRead runs a report requiring reports.view over the requested
+// period. The capability check, the period parse, and every query happen in
+// that order inside one snapshot (ADR-048, ADR-097).
+func executePeriodRead[T any](ctx context.Context, r *Runner, actor Actor,
+	operation string, raw period.Raw,
+	fn func(*sqlc.Queries, PeriodQuery) (T, error),
 ) (T, error) {
-	return command.ExecuteRead(ctx, r, actor,
-		command.ReadSpec{Operation: operation, Required: []string{requiredCapability}},
-		func(rc command.ReadContext) (T, error) {
-			return fn(rc.Queries)
+	return period.ExecuteRead(ctx, r, actor,
+		command.ReadSpec{Operation: operation, Required: []string{CapReportsView}}, raw,
+		func(rc command.ReadContext, q PeriodQuery) (T, error) {
+			return fn(rc.Queries, q)
 		})
 }
-
-// ExecuteReadContext runs a Reports read with no Required capability, so the
-// body can authorize against the reloaded capabilities and row ownership. The
-// pipeline audits a denial the body returns.
-func ExecuteReadContext[T any](ctx context.Context, r *Runner, actor Actor,
-	operation string,
-	fn func(command.ReadContext) (T, error),
-) (T, error) {
-	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{Operation: operation}, fn)
-}
```

- [ ] **Step 3: Change the reads**

```diff
--- a/apps/server/internal/reports/export.go
+++ b/apps/server/internal/reports/export.go
@@ -9,4 +9,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/xlsx"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
@@ -60,14 +61,12 @@ func (r *Reads) ExportXLSX(
 	ctx context.Context,
 	actor Actor,
-	q PeriodQuery,
-	section ExportSection,
+	raw period.Raw,
+	rawSection string,
 	exportedBy string,
 ) (filename string, data []byte, err error) {
 	now := time.Now().UTC()
-	data, err = ExecuteRead(ctx, r.runner, actor, OpExportXLSX, CapReportsView, func(queries *sqlc.Queries) ([]byte, error) {
-		if err := ValidatePeriod(q); err != nil {
-			return nil, err
-		}
-		parsedSection, err := ParseExportSection(string(section))
+	data, err = executePeriodRead(ctx, r.runner, actor, OpExportXLSX, raw, func(queries *sqlc.Queries, q PeriodQuery) ([]byte, error) {
+		filename = exportFilename(q)
+		parsedSection, err := ParseExportSection(rawSection)
 		if err != nil {
 			return nil, err
@@ -141,5 +140,5 @@ func (r *Reads) ExportXLSX(
 		return "", nil, err
 	}
-	return exportFilename(q), data, nil
+	return filename, data, nil
 }

--- a/apps/server/internal/reports/operations.go
+++ b/apps/server/internal/reports/operations.go
@@ -8,4 +8,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 )

@@ -14,9 +15,6 @@
 // Operations returns losses and adjustments by kind/reason, the newest 50
 // incidents, KDS preparation speed metrics, and active staff activity.
-func (r *Reads) Operations(ctx context.Context, actor Actor, q PeriodQuery) (OperationsReportResponse, error) {
-	return ExecuteRead(ctx, r.runner, actor, OpOperations, CapReportsView, func(queries *sqlc.Queries) (OperationsReportResponse, error) {
-		if err := ValidatePeriod(q); err != nil {
-			return OperationsReportResponse{}, err
-		}
+func (r *Reads) Operations(ctx context.Context, actor Actor, raw period.Raw) (OperationsReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, OpOperations, raw, func(queries *sqlc.Queries, q PeriodQuery) (OperationsReportResponse, error) {
 		return loadOperations(ctx, queries, q)
 	})
--- a/apps/server/internal/reports/overview.go
+++ b/apps/server/internal/reports/overview.go
@@ -10,4 +10,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 )

@@ -15,9 +16,6 @@
 // comparison, optional live active session summary, and contiguous daily and
 // hourly series for the requested period.
-func (r *Reads) Overview(ctx context.Context, actor Actor, q PeriodQuery) (OverviewReportResponse, error) {
-	return ExecuteRead(ctx, r.runner, actor, OpOverview, CapReportsView, func(queries *sqlc.Queries) (OverviewReportResponse, error) {
-		if err := ValidatePeriod(q); err != nil {
-			return OverviewReportResponse{}, err
-		}
+func (r *Reads) Overview(ctx context.Context, actor Actor, raw period.Raw) (OverviewReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, OpOverview, raw, func(queries *sqlc.Queries, q PeriodQuery) (OverviewReportResponse, error) {
 		return loadOverview(ctx, queries, q, time.Now().UTC())
 	})
@@ -71,5 +69,5 @@ func loadOverview(ctx context.Context, q *sqlc.Queries, period PeriodQuery, now
 	}

-	// ValidatePeriod bounds TZOffsetMinutes to [-720, 840], so int32 conversion is lossless.
+	// period.Raw.Parse bounds TZOffsetMinutes to [-720, 840], so int32 conversion is lossless.
 	tzOffset := int32(period.TZOffsetMinutes) //nolint:gosec
 	dailyRows, err := q.ReportsGetOverviewDaily(ctx, sqlc.ReportsGetOverviewDailyParams{
--- a/apps/server/internal/reports/products.go
+++ b/apps/server/internal/reports/products.go
@@ -8,4 +8,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -13,9 +14,6 @@
 // Products returns category breakdowns, item and size sales (including active
 // zero-movers), and modifier option selections for the requested period.
-func (r *Reads) Products(ctx context.Context, actor Actor, q PeriodQuery) (ProductsReportResponse, error) {
-	return ExecuteRead(ctx, r.runner, actor, OpProducts, CapReportsView, func(queries *sqlc.Queries) (ProductsReportResponse, error) {
-		if err := ValidatePeriod(q); err != nil {
-			return ProductsReportResponse{}, err
-		}
+func (r *Reads) Products(ctx context.Context, actor Actor, raw period.Raw) (ProductsReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, OpProducts, raw, func(queries *sqlc.Queries, q PeriodQuery) (ProductsReportResponse, error) {
 		return loadProducts(ctx, queries, q)
 	})
--- a/apps/server/internal/reports/promotions.go
+++ b/apps/server/internal/reports/promotions.go
@@ -6,4 +6,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -11,9 +12,6 @@
 // Promotions returns what each Campaign and Promotion discounted on the Sales
 // completed in the requested period.
-func (r *Reads) Promotions(ctx context.Context, actor Actor, q PeriodQuery) (PromotionsReportResponse, error) {
-	return ExecuteRead(ctx, r.runner, actor, OpPromotions, CapReportsView, func(queries *sqlc.Queries) (PromotionsReportResponse, error) {
-		if err := ValidatePeriod(q); err != nil {
-			return PromotionsReportResponse{}, err
-		}
+func (r *Reads) Promotions(ctx context.Context, actor Actor, raw period.Raw) (PromotionsReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, OpPromotions, raw, func(queries *sqlc.Queries, q PeriodQuery) (PromotionsReportResponse, error) {
 		return loadPromotions(ctx, queries, q)
 	})
--- a/apps/server/internal/reports/shifts.go
+++ b/apps/server/internal/reports/shifts.go
@@ -10,4 +10,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
 	"github.com/google/uuid"
@@ -20,9 +21,6 @@
 // Shifts returns immutable closed-shift summaries, period aggregates, and the
 // currently active shift banner (if any) for the requested period.
-func (r *Reads) Shifts(ctx context.Context, actor Actor, q PeriodQuery) (ShiftsReportResponse, error) {
-	return ExecuteRead(ctx, r.runner, actor, OpShifts, CapReportsView, func(queries *sqlc.Queries) (ShiftsReportResponse, error) {
-		if err := ValidatePeriod(q); err != nil {
-			return ShiftsReportResponse{}, err
-		}
+func (r *Reads) Shifts(ctx context.Context, actor Actor, raw period.Raw) (ShiftsReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, OpShifts, raw, func(queries *sqlc.Queries, q PeriodQuery) (ShiftsReportResponse, error) {
 		return loadShifts(ctx, queries, q)
 	})
@@ -139,7 +137,9 @@ func aggregateShiftsSummary(rows []sqlc.ReportsListClosedShiftsRow) ShiftsPeriod
 // (sales_shift.operate) may view only a CLOSING or CLOSED shift they opened,
 // started reconciling, or closed; non-existent shift IDs return ErrForbidden
-// for non-Managers so shift existence is never disclosed.
-func (r *Reads) ShiftHandover(ctx context.Context, actor Actor, shiftID uuid.UUID) (ShiftHandoverResponse, error) {
-	return ExecuteReadContext(ctx, r.runner, actor, OpShiftHandover, func(rc command.ReadContext) (ShiftHandoverResponse, error) {
+// for non-Managers so shift existence is never disclosed. The shift ID arrives
+// unparsed so a malformed one is reported only to a caller holding either
+// capability (ADR-097).
+func (r *Reads) ShiftHandover(ctx context.Context, actor Actor, rawShiftID string) (ShiftHandoverResponse, error) {
+	return command.ExecuteRead(ctx, r.runner, actor, command.ReadSpec{Operation: OpShiftHandover}, func(rc command.ReadContext) (ShiftHandoverResponse, error) {
 		isManager := hasCapability(rc.Capabilities, CapReportsView)
 		canOperateShift := hasCapability(rc.Capabilities, CapSalesShiftOperate)
@@ -147,4 +147,8 @@ func (r *Reads) ShiftHandover(ctx context.Context, actor Actor, shiftID uuid.UUI
 			return ShiftHandoverResponse{}, ErrForbidden
 		}
+		shiftID, err := uuid.Parse(rawShiftID)
+		if err != nil {
+			return ShiftHandoverResponse{}, fmt.Errorf("%w: invalid shiftId UUID: %s", response.ErrInvalid, rawShiftID)
+		}

 		row, err := rc.Queries.ReportsGetShiftForHandover(ctx, shiftID)
```

- [ ] **Step 4: Change the handlers.** `parsePeriodQuery` and all eight pre-checks are deleted.

```diff
--- a/apps/server/internal/reports/http.go
+++ b/apps/server/internal/reports/http.go
@@ -5,6 +5,5 @@
 	"net/http"
-	"strconv"
-	"time"

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
@@ -26,23 +25,2 @@ func sendError(c echo.Context, err error) error { return httpx.SendError(c, err,

-func parsePeriodQuery(c echo.Context) (PeriodQuery, error) {
-	from, errFrom := time.Parse(time.RFC3339, c.QueryParam("from"))
-	to, errTo := time.Parse(time.RFC3339, c.QueryParam("to"))
-	if errFrom != nil || errTo != nil {
-		return PeriodQuery{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalidPeriod)
-	}
-	offset := 0
-	if raw := c.QueryParam("tz_offset_minutes"); raw != "" {
-		parsed, err := strconv.Atoi(raw)
-		if err != nil {
-			return PeriodQuery{}, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalidPeriod)
-		}
-		offset = parsed
-	}
-	return PeriodQuery{
-		From:            from,
-		To:              to,
-		TZOffsetMinutes: offset,
-	}, nil
-}
-
 // handleOverview returns the Core POS overview and revenue report.
@@ -67,10 +45,3 @@ func (s *Slices) handleOverview(c echo.Context) error {
 	}
-	q, err := parsePeriodQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpOverview, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Overview(c.Request().Context(), actor, q)
+	out, err := s.Reads.Overview(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -101,10 +72,3 @@ func (s *Slices) handleProducts(c echo.Context) error {
 	}
-	q, err := parsePeriodQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpProducts, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Products(c.Request().Context(), actor, q)
+	out, err := s.Reads.Products(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -135,10 +99,3 @@ func (s *Slices) handleShifts(c echo.Context) error {
 	}
-	q, err := parsePeriodQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpShifts, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Shifts(c.Request().Context(), actor, q)
+	out, err := s.Reads.Shifts(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -169,10 +126,3 @@ func (s *Slices) handleShiftHandover(c echo.Context) error {
 	}
-	shiftID, err := httpx.UUIDParam(c, "shiftId")
-	if err != nil {
-		if authErr := s.Reads.CheckHandoverAccess(c.Request().Context(), actor); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.ShiftHandover(c.Request().Context(), actor, shiftID)
+	out, err := s.Reads.ShiftHandover(c.Request().Context(), actor, c.Param("shiftId"))
 	if err != nil {
@@ -203,10 +153,3 @@ func (s *Slices) handleOperations(c echo.Context) error {
 	}
-	q, err := parsePeriodQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpOperations, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Operations(c.Request().Context(), actor, q)
+	out, err := s.Reads.Operations(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -237,10 +180,3 @@ func (s *Slices) handlePromotions(c echo.Context) error {
 	}
-	q, err := parsePeriodQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpPromotions, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Promotions(c.Request().Context(), actor, q)
+	out, err := s.Reads.Promotions(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -272,17 +208,4 @@ func (s *Slices) handleExportXLSX(c echo.Context) error {
 	}
-	q, err := parsePeriodQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpExportXLSX, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	section, err := ParseExportSection(c.QueryParam("section"))
-	if err != nil {
-		if authErr := s.Reads.CheckAccess(c.Request().Context(), actor, OpExportXLSX, CapReportsView); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	filename, data, err := s.Reads.ExportXLSX(c.Request().Context(), actor, q, section, "")
+	filename, data, err := s.Reads.ExportXLSX(c.Request().Context(), actor,
+		period.FromValues(c.QueryParams()), c.QueryParam("section"), "")
 	if err != nil {
```

- [ ] **Step 5: Trim the unit tests.** In `period_test.go` keep only `TestRound1` and `TestSafePct` (imports: `math`, `testing`, `assert`, `require`); the rest moved in Task 3. In `export_test.go`:

```diff
--- a/apps/server/internal/reports/export_test.go
+++ b/apps/server/internal/reports/export_test.go
@@ -360,9 +360,5 @@ func TestExportFilename(t *testing.T) {

 func TestExportInputValidation(t *testing.T) {
-	err := ValidatePeriod(PeriodQuery{TZOffsetMinutes: 420})
-	require.Error(t, err)
-	assert.True(t, errors.Is(err, ErrInvalidPeriod))
-
-	_, err = ParseExportSection("invalid")
+	_, err := ParseExportSection("invalid")
 	require.Error(t, err)
 	assert.True(t, errors.Is(err, response.ErrInvalid))
```

- [ ] **Step 6: Run; expect PASS,** the Task 1 contract unchanged

```bash
go vet -tags=integration ./internal/reports ./cmd/...
go test -count=1 -tags=integration ./internal/reports/
```

- [ ] **Step 7: Commit**

```bash
git add apps/server/internal/reports
git commit -m "refactor(reports): parse the period inside the authorized read"
```

---

### Task 5: Move the Inventory reports onto the period module

**Files (modify, under `apps/server/internal/inventory/`):** `errors.go`, `executor.go`, `routes.go`, `report.go`, `report_stock_movement.go`, `report_purchasing.go`, `report_shrinkage.go`, `report_export.go`, `http.go`, `http_reports.go`; tests `env_integration_test.go`, `report_integration_test.go`, `report_inventory_integration_test.go`, `report_export_test.go`, `http_period_contract_integration_test.go`

`validatePeriod` stays for now, delegating to the shared validator, because the ledger reads still use it. Task 6 deletes it.

- [ ] **Step 1: Tighten the contract test to the shared wording.** In `http_period_contract_integration_test.go`:

```diff
--- a/apps/server/internal/inventory/http_period_contract_integration_test.go
+++ b/apps/server/internal/inventory/http_period_contract_integration_test.go
@@ -42,7 +42,7 @@ func TestInventoryMalformedPeriodContract(t *testing.T) {
 		notInteger = "invalid report period: tz_offset_minutes must be an integer"
 		reversed   = "invalid report period: from must be before to"
+		tooLong    = "invalid report period: period must not exceed 366 days"
+		badOffset  = "invalid report period: tz_offset_minutes must be between -720 and 840"
 	)
-	// An empty message is asserted by code only: Inventory's wording for these
-	// two faults is replaced by the shared validator's (spec section 6).
 	badPeriods := []struct {
 		query, message string
@@ -52,7 +52,7 @@ func TestInventoryMalformedPeriodContract(t *testing.T) {
 		{query: period("nope", to, ""), message: notRFC3339},
 		{query: period(to, from, ""), message: reversed},
-		{query: period("2025-01-01T00:00:00Z", to, "")},
+		{query: period("2025-01-01T00:00:00Z", to, ""), message: tooLong},
 		{query: period(from, to, "abc"), message: notInteger, tz: true},
-		{query: period(from, to, "841"), tz: true},
+		{query: period(from, to, "841"), message: badOffset, tz: true},
 	}

@@ -99,7 +99,5 @@ func TestInventoryMalformedPeriodContract(t *testing.T) {
 				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
 				assert.Equal(t, "INVALID_PERIOD", code)
-				if bad.message != "" {
-					assert.Equal(t, bad.message, message)
-				}
+				assert.Equal(t, bad.message, message)

 				before := denials(ep.operation)
```

- [ ] **Step 2: Run it; expect FAIL** on the 366-day and 841-minute cases only (old wording)

```bash
go test -count=1 -tags=integration -run Contract ./internal/inventory/
```

- [ ] **Step 3: Change the sentinel, wrappers and reads**

```diff
--- a/apps/server/internal/inventory/errors.go
+++ b/apps/server/internal/inventory/errors.go
@@ -8,4 +8,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
 	"github.com/jackc/pgx/v5/pgconn"
@@ -28,5 +29,5 @@
 	ErrInvalidQuantity           = errors.New("invalid quantity")
 	ErrInvalidAmount             = errors.New("amount must be a positive whole VND")
-	ErrInvalidPeriod             = errors.New("invalid report period")
+	ErrInvalidPeriod             = period.ErrInvalid
 	ErrInvalidSection            = errors.New("invalid report section")
 	ErrTooManyLines              = errors.New("too many recipe lines")
--- a/apps/server/internal/inventory/executor.go
+++ b/apps/server/internal/inventory/executor.go
@@ -7,4 +7,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -57,24 +58,16 @@ func executeRead[T any](ctx context.Context, r *Runner, actor Actor, required st
 	fn func(ReadContext) (T, error),
 ) (T, error) {
-	return executeReadOp(ctx, r, actor, "", required, fn)
+	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{Required: []string{required}}, fn)
 }

-// executeReadOp runs an Inventory read requiring one capability and records
-// operation on any authorization denial audit row.
-func executeReadOp[T any](ctx context.Context, r *Runner, actor Actor, operation, required string,
-	fn func(ReadContext) (T, error),
+// executePeriodRead runs an Inventory read over the requested period,
+// requiring one capability. The period is parsed after the capability check
+// (ADR-097), and operation is recorded on a denial's audit row.
+func executePeriodRead[T any](ctx context.Context, r *Runner, actor Actor, operation, required string,
+	raw period.Raw, fn func(ReadContext, ReportPeriodQuery) (T, error),
 ) (T, error) {
-	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{
+	return period.ExecuteRead(ctx, r, actor, command.ReadSpec{
 		Operation: operation,
 		Required:  []string{required},
-	}, fn)
-}
-
-// CheckReportAccess verifies CapViewCosts inside a read snapshot so malformed
-// query parameters from unauthorized callers are still audited as 403 denials.
-func (r *Reads) CheckReportAccess(ctx context.Context, actor Actor, operation string) error {
-	_, err := executeReadOp(ctx, r.runner, actor, operation, CapViewCosts, func(ReadContext) (struct{}, error) {
-		return struct{}{}, nil
-	})
-	return err
+	}, raw, fn)
 }
--- a/apps/server/internal/inventory/report.go
+++ b/apps/server/internal/inventory/report.go
@@ -10,22 +10,10 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )

-// MaxReportDays bounds one report's period.
-const MaxReportDays = 366
-
-// ReportPeriodQuery is the report period [From, To) and client UTC offset
-// shared across Inventory report endpoints.
-type ReportPeriodQuery struct {
-	From            time.Time
-	To              time.Time
-	TZOffsetMinutes int
-}
-
-// ValidateReportPeriodQuery checks the period and offset.
-func ValidateReportPeriodQuery(q ReportPeriodQuery) error {
-	return validatePeriod(q.From, q.To, q.TZOffsetMinutes)
-}
+// ReportPeriodQuery is the parsed, validated period an Inventory read receives.
+type ReportPeriodQuery = period.Period

 func round1(v float64) float64 {
@@ -40,12 +28,4 @@ func nonNilIntervals(off []features.Interval) []features.Interval {
 }

-// GrossProfitQuery is the report period [From, To) and the client's UTC
-// offset, used only to bucket days.
-type GrossProfitQuery struct {
-	From            time.Time
-	To              time.Time
-	TZOffsetMinutes int
-}
-
 // GrossProfitFigures are the report's measures (spec §7.2).
 type GrossProfitFigures struct {
@@ -196,28 +176,14 @@ func aggregateGrossProfit(units []reportUnit, loc *time.Location) (GrossProfitFi
 }

-// ValidateGrossProfitQuery checks the period and offset.
-func ValidateGrossProfitQuery(q GrossProfitQuery) error {
-	return validatePeriod(q.From, q.To, q.TZOffsetMinutes)
-}
-
 // validatePeriod checks a report period [from, to) and the client's UTC offset.
 func validatePeriod(from, to time.Time, tzOffsetMinutes int) error {
-	if !from.Before(to) {
-		return fmt.Errorf("%w: from must be before to", ErrInvalidPeriod)
-	}
-	if to.Sub(from) > MaxReportDays*24*time.Hour {
-		return fmt.Errorf("%w: at most %d days", ErrInvalidPeriod, MaxReportDays)
-	}
-	if tzOffsetMinutes < -720 || tzOffsetMinutes > 840 {
-		return fmt.Errorf("%w: tz_offset_minutes out of range", ErrInvalidPeriod)
-	}
-	return nil
+	return period.Period{From: from, To: to, TZOffsetMinutes: tzOffsetMinutes}.Validate()
 }

-func sqlcGrossProfitParams(q GrossProfitQuery) sqlc.InventoryListGrossProfitUnitsParams {
+func sqlcGrossProfitParams(q ReportPeriodQuery) sqlc.InventoryListGrossProfitUnitsParams {
 	return sqlc.InventoryListGrossProfitUnitsParams{FromAt: q.From, ToAt: q.To}
 }

-func loadGrossProfit(ctx context.Context, q *sqlc.Queries, query GrossProfitQuery) (GrossProfitResponse, error) {
+func loadGrossProfit(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuery) (GrossProfitResponse, error) {
 	rows, err := q.InventoryListGrossProfitUnits(ctx, sqlcGrossProfitParams(query))
 	if err != nil {
@@ -252,5 +218,5 @@ func loadGrossProfit(ctx context.Context, q *sqlc.Queries, query GrossProfitQuer
 		units = append(units, u)
 	}
-	loc := time.FixedZone("client", query.TZOffsetMinutes*60)
+	loc := query.Location()
 	totals, items, days := aggregateGrossProfit(units, loc)
 	off, err := features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)
@@ -265,9 +231,6 @@ func loadGrossProfit(ctx context.Context, q *sqlc.Queries, query GrossProfitQuer

 // GrossProfit returns spec §7.2 for the period.
-func (r *Reads) GrossProfit(ctx context.Context, actor Actor, query GrossProfitQuery) (GrossProfitResponse, error) {
-	return executeReadOp(ctx, r.runner, actor, opReportGrossProfit, CapViewCosts, func(rc ReadContext) (GrossProfitResponse, error) {
-		if err := ValidateGrossProfitQuery(query); err != nil {
-			return GrossProfitResponse{}, err
-		}
+func (r *Reads) GrossProfit(ctx context.Context, actor Actor, raw period.Raw) (GrossProfitResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, opReportGrossProfit, CapViewCosts, raw, func(rc ReadContext, query ReportPeriodQuery) (GrossProfitResponse, error) {
 		return loadGrossProfit(ctx, rc.Queries, query)
 	})
--- a/apps/server/internal/inventory/report_export.go
+++ b/apps/server/internal/inventory/report_export.go
@@ -9,4 +9,5 @@

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/xlsx"
 	"github.com/google/uuid"
@@ -56,18 +57,14 @@ func (r *Reads) ExportXLSX(
 	ctx context.Context,
 	actor Actor,
-	query ReportPeriodQuery,
-	section ExportSection,
+	raw period.Raw,
+	rawSection string,
 ) (filename string, data []byte, err error) {
 	now := time.Now().UTC()
-	var parsedSection ExportSection
-	data, err = executeReadOp(ctx, r.runner, actor, opReportExportXLSX, CapViewCosts, func(rc ReadContext) ([]byte, error) {
-		if err := ValidateReportPeriodQuery(query); err != nil {
-			return nil, err
-		}
-		var err error
-		parsedSection, err = ParseExportSection(string(section))
+	data, err = executePeriodRead(ctx, r.runner, actor, opReportExportXLSX, CapViewCosts, raw, func(rc ReadContext, query ReportPeriodQuery) ([]byte, error) {
+		parsedSection, err := ParseExportSection(rawSection)
 		if err != nil {
 			return nil, err
 		}
+		filename = inventoryExportFilename(query, parsedSection)

 		q := rc.Queries
@@ -97,5 +94,5 @@ func (r *Reads) ExportXLSX(
 		}
 		if parsedSection == ExportSectionAll || parsedSection == ExportSectionGrossProfit {
-			gp, err := loadGrossProfit(ctx, q, GrossProfitQuery(query))
+			gp, err := loadGrossProfit(ctx, q, query)
 			if err != nil {
 				return nil, err
@@ -128,5 +125,5 @@ func (r *Reads) ExportXLSX(
 		return "", nil, err
 	}
-	return inventoryExportFilename(query, parsedSection), data, nil
+	return filename, data, nil
 }

@@ -139,5 +136,5 @@ func inventoryExportFilename(q ReportPeriodQuery, section ExportSection) string
 		return prefix + ".xlsx"
 	}
-	loc := periodLocation(q.TZOffsetMinutes)
+	loc := q.Location()
 	startDate := q.From.In(loc).Format("2006-01-02")
 	endDate := q.To.Add(-time.Nanosecond).In(loc).Format("2006-01-02")
@@ -188,8 +185,4 @@ func (cs *countedSheet) freezeHere() {
 }

-func periodLocation(tzOffsetMinutes int) *time.Location {
-	return time.FixedZone("client", tzOffsetMinutes*60)
-}
-
 func formatTZOffset(minutes int) string {
 	sign := "+"
@@ -222,5 +215,5 @@ func addInventorySheetBanner(
 	disabled []features.Interval,
 ) {
-	loc := periodLocation(q.TZOffsetMinutes)
+	loc := q.Location()
 	startDate := q.From.In(loc).Format("2006-01-02")
 	endDate := q.To.Add(-time.Nanosecond).In(loc).Format("2006-01-02")
@@ -588,5 +581,5 @@ func writeShrinkageSheet(
 ) {
 	cs := newCountedSheet(wb, "Hao_Hut_Kiem_Ke")
-	loc := periodLocation(q.TZOffsetMinutes)
+	loc := q.Location()
 	notes := []string{
 		"Lưu ý: Hao hụt pha chế dùng giá vốn thực ghi nhận; hư hỏng/hết hạn/kiểm kê ước tính theo đơn giá hiện tại.",
--- a/apps/server/internal/inventory/report_purchasing.go
+++ b/apps/server/internal/inventory/report_purchasing.go
@@ -9,4 +9,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -164,5 +165,5 @@ func loadPurchasing(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuer
 	}
 	dailyRows, err := q.InventoryReportPurchasingDaily(ctx, sqlc.InventoryReportPurchasingDailyParams{
-		//nolint:gosec // G115: validatePeriod bounds the offset to -720..840 minutes
+		//nolint:gosec // G115: Raw.Parse bounds the offset to -720..840 minutes
 		TzOffsetMinutes: int32(query.TZOffsetMinutes),
 		FromAt:          query.From,
@@ -209,9 +210,6 @@ func loadPurchasing(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuer

 // Purchasing returns ingredient purchasing spend and unit-cost movement over [From, To).
-func (r *Reads) Purchasing(ctx context.Context, actor Actor, query ReportPeriodQuery) (PurchasingReportResponse, error) {
-	return executeReadOp(ctx, r.runner, actor, opReportPurchasing, CapViewCosts, func(rc ReadContext) (PurchasingReportResponse, error) {
-		if err := ValidateReportPeriodQuery(query); err != nil {
-			return PurchasingReportResponse{}, err
-		}
+func (r *Reads) Purchasing(ctx context.Context, actor Actor, raw period.Raw) (PurchasingReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, opReportPurchasing, CapViewCosts, raw, func(rc ReadContext, query ReportPeriodQuery) (PurchasingReportResponse, error) {
 		return loadPurchasing(ctx, rc.Queries, query)
 	})
--- a/apps/server/internal/inventory/report_shrinkage.go
+++ b/apps/server/internal/inventory/report_shrinkage.go
@@ -10,4 +10,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -360,9 +361,6 @@ func loadShrinkage(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuery
 // Shrinkage returns unified brew waste and non-opening stock adjustment loss
 // analytics over [From, To).
-func (r *Reads) Shrinkage(ctx context.Context, actor Actor, query ReportPeriodQuery) (ShrinkageReportResponse, error) {
-	return executeReadOp(ctx, r.runner, actor, opReportShrinkage, CapViewCosts, func(rc ReadContext) (ShrinkageReportResponse, error) {
-		if err := ValidateReportPeriodQuery(query); err != nil {
-			return ShrinkageReportResponse{}, err
-		}
+func (r *Reads) Shrinkage(ctx context.Context, actor Actor, raw period.Raw) (ShrinkageReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, opReportShrinkage, CapViewCosts, raw, func(rc ReadContext, query ReportPeriodQuery) (ShrinkageReportResponse, error) {
 		return loadShrinkage(ctx, rc.Queries, query)
 	})
--- a/apps/server/internal/inventory/report_stock_movement.go
+++ b/apps/server/internal/inventory/report_stock_movement.go
@@ -8,4 +8,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -301,9 +302,6 @@ func loadStockMovement(ctx context.Context, q *sqlc.Queries, query ReportPeriodQ
 // StockMovement returns opening, period movements, closing stock, and
 // current-cost valuation for all ingredients over [From, To).
-func (r *Reads) StockMovement(ctx context.Context, actor Actor, query ReportPeriodQuery) (StockMovementReportResponse, error) {
-	return executeReadOp(ctx, r.runner, actor, opReportStockMovement, CapViewCosts, func(rc ReadContext) (StockMovementReportResponse, error) {
-		if err := ValidateReportPeriodQuery(query); err != nil {
-			return StockMovementReportResponse{}, err
-		}
+func (r *Reads) StockMovement(ctx context.Context, actor Actor, raw period.Raw) (StockMovementReportResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, opReportStockMovement, CapViewCosts, raw, func(rc ReadContext, query ReportPeriodQuery) (StockMovementReportResponse, error) {
 		return loadStockMovement(ctx, rc.Queries, query, time.Now())
 	})
--- a/apps/server/internal/inventory/routes.go
+++ b/apps/server/internal/inventory/routes.go
@@ -30,5 +30,5 @@ func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
 	batches := []echo.MiddlewareFunc{authn.RequireAuth(), gate, authn.RequireCapability(CapRecordBatches)}
 	costs := []echo.MiddlewareFunc{authn.RequireAuth(), gate, authn.RequireCapability(CapViewCosts)}
-	// Report routes verify CapViewCosts inside executeReadOp so every 403 denial
+	// Report routes verify CapViewCosts inside the read so every 403 denial
 	// is audited as inventory.authorization_denied (spec §3.2).
 	reportAuth := []echo.MiddlewareFunc{authn.RequireAuth(), gate}
```

- [ ] **Step 4: Change the handlers.** `reportPeriodFromQuery`, the inline gross-profit parse and all seven pre-checks are deleted.

```diff
--- a/apps/server/internal/inventory/http.go
+++ b/apps/server/internal/inventory/http.go
@@ -4,6 +4,5 @@
 	"fmt"
-	"strconv"
-	"time"

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
@@ -297,20 +296,3 @@ func (s *Slices) handleGrossProfit(c echo.Context) error {
 	}
-	from, errFrom := time.Parse(time.RFC3339, c.QueryParam("from"))
-	to, errTo := time.Parse(time.RFC3339, c.QueryParam("to"))
-	if errFrom != nil || errTo != nil {
-		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportGrossProfit); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalidPeriod))
-	}
-	offset := 0
-	if raw := c.QueryParam("tz_offset_minutes"); raw != "" {
-		if offset, err = strconv.Atoi(raw); err != nil {
-			if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportGrossProfit); authErr != nil {
-				return sendError(c, authErr)
-			}
-			return sendError(c, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalidPeriod))
-		}
-	}
-	out, err := s.Reads.GrossProfit(c.Request().Context(), actor, GrossProfitQuery{From: from, To: to, TZOffsetMinutes: offset})
+	out, err := s.Reads.GrossProfit(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
--- a/apps/server/internal/inventory/http_reports.go
+++ b/apps/server/internal/inventory/http_reports.go
@@ -5,6 +5,5 @@
 	"net/http"
-	"strconv"
-	"time"

 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
@@ -23,23 +22,2 @@

-func reportPeriodFromQuery(c echo.Context) (ReportPeriodQuery, error) {
-	from, errFrom := time.Parse(time.RFC3339, c.QueryParam("from"))
-	to, errTo := time.Parse(time.RFC3339, c.QueryParam("to"))
-	if errFrom != nil || errTo != nil {
-		return ReportPeriodQuery{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalidPeriod)
-	}
-	offset := 0
-	if raw := c.QueryParam("tz_offset_minutes"); raw != "" {
-		parsed, err := strconv.Atoi(raw)
-		if err != nil {
-			return ReportPeriodQuery{}, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalidPeriod)
-		}
-		offset = parsed
-	}
-	return ReportPeriodQuery{
-		From:            from,
-		To:              to,
-		TZOffsetMinutes: offset,
-	}, nil
-}
-
 // handleStockMovementReport returns the stock movement report for [from, to).
@@ -64,10 +42,3 @@ func (s *Slices) handleStockMovementReport(c echo.Context) error {
 	}
-	q, err := reportPeriodFromQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportStockMovement); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.StockMovement(c.Request().Context(), actor, q)
+	out, err := s.Reads.StockMovement(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -98,10 +69,3 @@ func (s *Slices) handlePurchasingReport(c echo.Context) error {
 	}
-	q, err := reportPeriodFromQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportPurchasing); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Purchasing(c.Request().Context(), actor, q)
+	out, err := s.Reads.Purchasing(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -132,10 +96,3 @@ func (s *Slices) handleShrinkageReport(c echo.Context) error {
 	}
-	q, err := reportPeriodFromQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportShrinkage); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	out, err := s.Reads.Shrinkage(c.Request().Context(), actor, q)
+	out, err := s.Reads.Shrinkage(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
 	if err != nil {
@@ -167,17 +124,4 @@ func (s *Slices) handleExportInventoryReportsXLSX(c echo.Context) error {
 	}
-	q, err := reportPeriodFromQuery(c)
-	if err != nil {
-		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportExportXLSX); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	section, err := ParseExportSection(c.QueryParam("section"))
-	if err != nil {
-		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportExportXLSX); authErr != nil {
-			return sendError(c, authErr)
-		}
-		return sendError(c, err)
-	}
-	filename, data, err := s.Reads.ExportXLSX(c.Request().Context(), actor, q, section)
+	filename, data, err := s.Reads.ExportXLSX(c.Request().Context(), actor,
+		period.FromValues(c.QueryParams()), c.QueryParam("section"))
 	if err != nil {
```

- [ ] **Step 5: Update the tests**

```diff
--- a/apps/server/internal/inventory/env_integration_test.go
+++ b/apps/server/internal/inventory/env_integration_test.go
@@ -8,4 +8,6 @@
 	"errors"
+	"strconv"
 	"sync"
 	"testing"
+	"time"

@@ -17,2 +19,3 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
@@ -280 +283,10 @@ func Consumption(t *testing.T, unitID uuid.UUID) (consumptionRow, bool) {
 }
+
+// rawPeriod is [from, to) as a client sends it.
+func rawPeriod(from, to time.Time, tzOffsetMinutes int) period.Raw {
+	return period.Raw{
+		From:            from.Format(time.RFC3339Nano),
+		To:              to.Format(time.RFC3339Nano),
+		TZOffsetMinutes: strconv.Itoa(tzOffsetMinutes),
+	}
+}
--- a/apps/server/internal/inventory/report_export_test.go
+++ b/apps/server/internal/inventory/report_export_test.go
@@ -449,7 +449,3 @@ func TestInventoryExportFilename(t *testing.T) {
 func TestExportInputValidation(t *testing.T) {
-	err := ValidateReportPeriodQuery(ReportPeriodQuery{TZOffsetMinutes: 420})
-	require.Error(t, err)
-	assert.True(t, errors.Is(err, ErrInvalidPeriod))
-
-	_, err = ParseExportSection("bogus")
+	_, err := ParseExportSection("bogus")
 	require.Error(t, err)
--- a/apps/server/internal/inventory/report_integration_test.go
+++ b/apps/server/internal/inventory/report_integration_test.go
@@ -26,3 +26,3 @@ func TestGrossProfitReport(t *testing.T) {
 	got, err := inventory.NewReads(inventory.NewRunner(invTestDB, queries())).GrossProfit(context.Background(), env.Manager,
-		inventory.GrossProfitQuery{From: from, To: time.Now().Add(time.Minute), TZOffsetMinutes: 420})
+		rawPeriod(from, time.Now().Add(time.Minute), 420))
 	require.NoError(t, err)
@@ -47,3 +47,3 @@ func TestGrossProfitRejectsBadPeriod(t *testing.T) {
 	_, err := inventory.NewReads(inventory.NewRunner(invTestDB, queries())).GrossProfit(context.Background(), env.Manager,
-		inventory.GrossProfitQuery{From: now, To: now.Add(-time.Hour)})
+		rawPeriod(now, now.Add(-time.Hour), 0))
 	require.ErrorIs(t, err, inventory.ErrInvalidPeriod)
@@ -74,3 +74,3 @@ func TestGrossProfit_UsesDiscountedRevenue(t *testing.T) {
 	got, err := inventory.NewReads(inventory.NewRunner(invTestDB, queries())).GrossProfit(context.Background(), env.Manager,
-		inventory.GrossProfitQuery{From: from, To: time.Now().Add(time.Minute), TZOffsetMinutes: 420})
+		rawPeriod(from, time.Now().Add(time.Minute), 420))
 	require.NoError(t, err)
--- a/apps/server/internal/inventory/report_inventory_integration_test.go
+++ b/apps/server/internal/inventory/report_inventory_integration_test.go
@@ -145,3 +145,3 @@ func TestInventoryReports_FullLifecycle(t *testing.T) {
 	tzOffset := 420
-	period := inventory.ReportPeriodQuery{From: from, To: to, TZOffsetMinutes: tzOffset}
+	period := rawPeriod(from, to, tzOffset)

@@ -372,3 +372,3 @@ func TestInventoryReports_FullLifecycle(t *testing.T) {

-	allName, allData, err := reads.ExportXLSX(ctx, env.Manager, period, inventory.ExportSectionAll)
+	allName, allData, err := reads.ExportXLSX(ctx, env.Manager, period, string(inventory.ExportSectionAll))
 	require.NoError(t, err)
@@ -393,3 +393,3 @@ func TestInventoryReports_FullLifecycle(t *testing.T) {
 	for _, tc := range sections {
-		name, data, exportErr := reads.ExportXLSX(ctx, env.Manager, period, tc.section)
+		name, data, exportErr := reads.ExportXLSX(ctx, env.Manager, period, string(tc.section))
 		require.NoError(t, exportErr)
@@ -528,5 +528,3 @@ func TestInventoryReports_StockMovementReconciliationDelta(t *testing.T) {
 	to := time.Now().UTC().Truncate(time.Microsecond).Add(time.Second)
-	sm, err := reads.StockMovement(ctx, env.Manager, inventory.ReportPeriodQuery{
-		From: from, To: to, TZOffsetMinutes: 420,
-	})
+	sm, err := reads.StockMovement(ctx, env.Manager, rawPeriod(from, to, 420))
 	require.NoError(t, err)
```

- [ ] **Step 6: Run; expect PASS**

```bash
go vet -tags=integration ./internal/inventory ./cmd/...
go test -count=1 -tags=integration ./internal/inventory/
```

- [ ] **Step 7: Commit**

```bash
git add apps/server/internal/inventory
git commit -m "refactor(inventory): parse the report period inside the authorized read"
```

---

### Task 6: Move the stock card and the stock lists

**Files (modify, under `apps/server/internal/inventory/`):** `stockreads.go`, `http_stock.go`, `dto.go`, `report.go`; tests `stockreads_integration_test.go`, `ledger_pin_integration_test.go`

- [ ] **Step 1: Update the tests.** In both test files:
  - `inventory.StockCardQuery{From: a, To: b, TZOffsetMinutes: z}` becomes `rawPeriod(a, b, z)`
  - `inventory.StockCardQuery{From: a, To: b}` and `inventory.ListQuery{From: a, To: b}` become `rawPeriod(a, b, 0)`

  `rawPeriod` comes from Task 5. At the end of `TestListReceiptsAndProductions`, use this ending (import `internal/platform/period`):

```go
	_, err = newReads().ListReceipts(ctx, f.Barista, period.Raw{From: "nope"})
	require.ErrorIs(t, err, command.ErrForbidden, "denied before the period is parsed")
	_, err = newReads().ListReceipts(ctx, f.Manager, period.Raw{From: q.To, To: q.From})
	require.ErrorIs(t, err, inventory.ErrInvalidPeriod)
```

- [ ] **Step 2: Run `go vet -tags=integration ./internal/inventory`; expect a build failure** (the reads still take the old types)

- [ ] **Step 3: Change the reads and handlers.** The body lines of `stockreads.go` do not change.

```diff
--- a/apps/server/internal/inventory/dto.go
+++ b/apps/server/internal/inventory/dto.go
@@ -285,12 +285,4 @@ type StockResponse struct {
 }

-// StockCardQuery is the stock card period [From, To) and the client's UTC
-// offset, used only to bucket sales days.
-type StockCardQuery struct {
-	From            time.Time
-	To              time.Time
-	TZOffsetMinutes int
-}
-
 // StockCardEntry is one line of a stock card. Quantity is signed; for an
 // ADJUSTMENT_SET it is the counted target. Balance is the running stock after
@@ -320,10 +312,4 @@ type StockCardResponse struct {
 }

-// ListQuery is a period [From, To) for the receipt and production lists.
-type ListQuery struct {
-	From time.Time
-	To   time.Time
-}
-
 // BatchOption is one prepared Ingredient a Barista can produce. It carries no
 // cost or amount. Lines are the inputs of one batch, in Stock Units.
--- a/apps/server/internal/inventory/http_stock.go
+++ b/apps/server/internal/inventory/http_stock.go
@@ -2,21 +2,16 @@

 import (
-	"fmt"
-	"strconv"
-	"time"
-
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/Mirai3103/open-pos/apps/server/internal/response"
 	"github.com/labstack/echo/v4"
 )

-// periodFromQuery parses the required RFC 3339 from and to query parameters.
-func periodFromQuery(c echo.Context) (from, to time.Time, err error) {
-	from, errFrom := time.Parse(time.RFC3339, c.QueryParam("from"))
-	to, errTo := time.Parse(time.RFC3339, c.QueryParam("to"))
-	if errFrom != nil || errTo != nil {
-		return time.Time{}, time.Time{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalidPeriod)
-	}
-	return from, to, nil
+// listPeriodFromQuery reads the from and to parameters. The lists have no local
+// day buckets, so tz_offset_minutes is ignored rather than validated.
+func listPeriodFromQuery(c echo.Context) period.Raw {
+	raw := period.FromValues(c.QueryParams())
+	raw.TZOffsetMinutes = ""
+	return raw
 }

@@ -86,9 +81,5 @@ func (s *Slices) handleListReceipts(c echo.Context) error {
 		return sendError(c, err)
 	}
-	from, to, err := periodFromQuery(c)
-	if err != nil {
-		return sendError(c, err)
-	}
-	out, err := s.Reads.ListReceipts(c.Request().Context(), actor, ListQuery{From: from, To: to})
+	out, err := s.Reads.ListReceipts(c.Request().Context(), actor, listPeriodFromQuery(c))
 	if err != nil {
 		return sendError(c, err)
@@ -162,9 +153,5 @@ func (s *Slices) handleListProductions(c echo.Context) error {
 		return sendError(c, err)
 	}
-	from, to, err := periodFromQuery(c)
-	if err != nil {
-		return sendError(c, err)
-	}
-	out, err := s.Reads.ListProductions(c.Request().Context(), actor, ListQuery{From: from, To: to})
+	out, err := s.Reads.ListProductions(c.Request().Context(), actor, listPeriodFromQuery(c))
 	if err != nil {
 		return sendError(c, err)
@@ -250,15 +237,5 @@ func (s *Slices) handleStockCard(c echo.Context) error {
 		return sendError(c, err)
 	}
-	from, to, err := periodFromQuery(c)
-	if err != nil {
-		return sendError(c, err)
-	}
-	offset := 0
-	if raw := c.QueryParam("tz_offset_minutes"); raw != "" {
-		if offset, err = strconv.Atoi(raw); err != nil {
-			return sendError(c, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalidPeriod))
-		}
-	}
-	out, err := s.Reads.StockCard(c.Request().Context(), actor, id, StockCardQuery{From: from, To: to, TZOffsetMinutes: offset})
+	out, err := s.Reads.StockCard(c.Request().Context(), actor, id, period.FromValues(c.QueryParams()))
 	if err != nil {
 		return sendError(c, err)
--- a/apps/server/internal/inventory/report.go
+++ b/apps/server/internal/inventory/report.go
@@ -176,9 +176,4 @@ func aggregateGrossProfit(units []reportUnit, loc *time.Location) (GrossProfitFi
 }

-// validatePeriod checks a report period [from, to) and the client's UTC offset.
-func validatePeriod(from, to time.Time, tzOffsetMinutes int) error {
-	return period.Period{From: from, To: to, TZOffsetMinutes: tzOffsetMinutes}.Validate()
-}
-
 func sqlcGrossProfitParams(q ReportPeriodQuery) sqlc.InventoryListGrossProfitUnitsParams {
 	return sqlc.InventoryListGrossProfitUnitsParams{FromAt: q.From, ToAt: q.To}
--- a/apps/server/internal/inventory/stockreads.go
+++ b/apps/server/internal/inventory/stockreads.go
@@ -12,4 +12,5 @@
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
 	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
+	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
 	"github.com/google/uuid"
 )
@@ -315,9 +316,6 @@ func buildStockCard(opening StockLevel, ledger []sqlc.InventoryListStockEntriesR
 // Stock at To from LoadStock, so it stays right when a sales day straddles a
 // baseline and the running balance cannot say so exactly.
-func (r *Reads) StockCard(ctx context.Context, actor Actor, id uuid.UUID, query StockCardQuery) (StockCardResponse, error) {
-	if err := validatePeriod(query.From, query.To, query.TZOffsetMinutes); err != nil {
-		return StockCardResponse{}, err
-	}
-	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) (StockCardResponse, error) {
+func (r *Reads) StockCard(ctx context.Context, actor Actor, id uuid.UUID, raw period.Raw) (StockCardResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, "", CapAdminister, raw, func(rc ReadContext, query ReportPeriodQuery) (StockCardResponse, error) {
 		q := rc.Queries
 		row, err := q.InventoryGetIngredient(ctx, id)
@@ -348,5 +346,5 @@ func (r *Reads) StockCard(ctx context.Context, actor Actor, id uuid.UUID, query
 		_, sets, first, _ := cardCuts(opening[id], ledger)
 		params := sqlc.InventoryListDailyConsumptionParams{
-			//nolint:gosec // G115: validatePeriod bounds the offset to -720..840 minutes
+			//nolint:gosec // G115: Raw.Parse bounds the offset to -720..840 minutes
 			IngredientID: id, FromAt: query.From, ToAt: query.To, TzOffsetMinutes: int32(query.TZOffsetMinutes),
 			SetBoundaries: sets,
@@ -367,15 +365,8 @@ func (r *Reads) StockCard(ctx context.Context, actor Actor, id uuid.UUID, query
 }

-func validateListQuery(query ListQuery) error {
-	return validatePeriod(query.From, query.To, 0)
-}
-
 // ListReceipts returns Stock Receipts by occurred_at, newest first, with
 // amounts only for a reader holding view_costs.
-func (r *Reads) ListReceipts(ctx context.Context, actor Actor, query ListQuery) ([]ReceiptResponse, error) {
-	if err := validateListQuery(query); err != nil {
-		return nil, err
-	}
-	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) ([]ReceiptResponse, error) {
+func (r *Reads) ListReceipts(ctx context.Context, actor Actor, raw period.Raw) ([]ReceiptResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, "", CapAdminister, raw, func(rc ReadContext, query ReportPeriodQuery) ([]ReceiptResponse, error) {
 		q := rc.Queries
 		rows, err := q.InventoryListReceipts(ctx, sqlc.InventoryListReceiptsParams{FromAt: query.From, ToAt: query.To})
@@ -388,9 +379,6 @@ func (r *Reads) ListReceipts(ctx context.Context, actor Actor, query ListQuery)

 // ListProductions returns Batch Productions by recorded_at, newest first.
-func (r *Reads) ListProductions(ctx context.Context, actor Actor, query ListQuery) ([]ProductionResponse, error) {
-	if err := validateListQuery(query); err != nil {
-		return nil, err
-	}
-	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) ([]ProductionResponse, error) {
+func (r *Reads) ListProductions(ctx context.Context, actor Actor, raw period.Raw) ([]ProductionResponse, error) {
+	return executePeriodRead(ctx, r.runner, actor, "", CapAdminister, raw, func(rc ReadContext, query ReportPeriodQuery) ([]ProductionResponse, error) {
 		q := rc.Queries
 		rows, err := q.InventoryListProductions(ctx, sqlc.InventoryListProductionsParams{FromAt: query.From, ToAt: query.To})
```

- [ ] **Step 4: Run; expect PASS.** The contract test proves the lists still ignore `tz_offset_minutes`.

```bash
go vet -tags=integration ./internal/inventory ./cmd/...
go test -count=1 -tags=integration ./internal/inventory/
```

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/inventory
git commit -m "refactor(inventory): parse the stock card and list periods inside the read"
```

---

### Task 7: ADR-097 and the closing checks

**Files:** Modify `spec/decisions.md`

- [ ] **Step 1: Append ADR-097.** Add a `---` separator and the text in spec section 9, without the `> ` quote markers. First run `grep -n "^## ADR-09" spec/decisions.md`; if 097 is taken, ask the coordinator for a number and also update the `ADR-097` comments in the code.

- [ ] **Step 2: Search for leftovers, from `apps/server`; expect no output from either command**

```bash
git grep -nE "CheckAccess|CheckReportAccess|CheckHandoverAccess|alidatePeriod|ValidateReportPeriodQuery|ValidateGrossProfitQuery|MaxReportDays|auditReadBodyDenial|ExecuteReadContext|executeReadOp|periodFromQuery|reportPeriodFromQuery|parsePeriodQuery" -- internal
git grep -nE "\.Parse\(\)" -- internal/reports internal/inventory
```

- [ ] **Step 3: Vet, lint and test the affected packages; expect PASS and `0 issues`**

```bash
go vet -p 2 ./...
golangci-lint run -j 2 ./internal/reports/... ./internal/inventory/... ./internal/platform/...
go test -count=1 -p 2 -tags=integration ./internal/platform/... ./internal/reports/ ./internal/inventory/
```

- [ ] **Step 4: Commit**

```bash
git add spec/decisions.md
git commit -m "docs(adr): record ADR-097 on authorizing report reads before parsing"
```

## Done When

| Issue #66 checklist | Shown by |
|---|---|
| Pre-checks are gone | Task 7 step 2 |
| One parser and validator | `internal/platform/period`; Task 7 step 2 |
| Ordering and auditing tested at the pipeline | `TestPeriodReadAuthorizesBeforeParsing`, `TestReadBodyDenialIsAuditedOnce` |
| The special case in `reports/executor.go` is gone | Tasks 2 and 4 |
| HTTP responses unchanged | the two contract tests from Task 1 |
