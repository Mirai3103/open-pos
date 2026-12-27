# Report period pipeline: authorize before parsing, in one place

Issue: #66. Baseline: `a58cb9f` (all line numbers refer to it). Record: ADR-097 (draft in section 9), strengthening ADR-048. Paths are relative to `apps/server` unless they start with `spec/` or `docs/`.

## 1. Problem and goal

An unauthorized caller with a malformed report period must be denied and audited, never told what was malformed. Today every handler repeats that ordering by hand: parse, and on failure open an extra read transaction just to check access.

After this change:

- A report read takes the period **unparsed**. One function, `period.ExecuteRead`, authorizes, then parses, then runs the body. Handlers have no parse result to check, so they cannot get the order wrong.
- `command.ExecuteRead` audits a security denial returned by the read body, so no slice rebuilds denial auditing.
- One parser and one validator serve `internal/reports` and `internal/inventory`.

HTTP responses stay the same except for the cases listed in section 6. There are no SQL, API schema, Swagger, or web changes.

**Out of scope:** the history windows in `audit`, `shift` and `sales` (section 2.3); auditing denials made by the `RequireCapability` middleware; how Inventory computes stock (#60).

## 2. Inventory of today's code

### 2.1 Pre-check calls (15)

Each opens a second read transaction, only when the input is malformed.

| # | Call | Endpoint | Guards |
|---|---|---|---|
| 1 | `reports/http.go:70` `CheckAccess` | `/reports/overview` | period |
| 2 | `reports/http.go:104` `CheckAccess` | `/reports/products` | period |
| 3 | `reports/http.go:138` `CheckAccess` | `/reports/shifts` | period |
| 4 | `reports/http.go:172` `CheckHandoverAccess` | `/reports/shifts/:shiftId/handover` | shift UUID |
| 5 | `reports/http.go:206` `CheckAccess` | `/reports/operations` | period |
| 6 | `reports/http.go:240` `CheckAccess` | `/reports/promotions` | period |
| 7 | `reports/http.go:275` `CheckAccess` | `/reports/export.xlsx` | period |
| 8 | `reports/http.go:282` `CheckAccess` | `/reports/export.xlsx` | `section` |
| 9 | `inventory/http.go:301` `CheckReportAccess` | `/inventory/reports/gross-profit` | from, to |
| 10 | `inventory/http.go:309` `CheckReportAccess` | `/inventory/reports/gross-profit` | offset |
| 11 | `inventory/http_reports.go:67` `CheckReportAccess` | `/inventory/reports/stock-movement` | period |
| 12 | `inventory/http_reports.go:101` `CheckReportAccess` | `/inventory/reports/purchasing` | period |
| 13 | `inventory/http_reports.go:135` `CheckReportAccess` | `/inventory/reports/shrinkage` | period |
| 14 | `inventory/http_reports.go:170` `CheckReportAccess` | `/inventory/reports/export.xlsx` | period |
| 15 | `inventory/http_reports.go:177` `CheckReportAccess` | `/inventory/reports/export.xlsx` | `section` |

Definitions: `reports/executor.go:74` and `:83`, `inventory/executor.go:75`. Pre-checks 4, 8 and 15 guard something other than a period, so those values move inside the read too.

### 2.2 Parsers and validators

Parsers (string to time):

| Parser | Used by | `tz_offset_minutes` |
|---|---|---|
| `parsePeriodQuery`, `reports/http.go:27` | 6 report handlers | optional integer |
| `reportPeriodFromQuery`, `inventory/http_reports.go:24` | 4 report handlers | optional integer |
| inline, `inventory/http.go:298-313` | gross profit | optional integer |
| `periodFromQuery`, `inventory/http_stock.go:14` | receipts, batch productions, stock card | **not read**; the stock card adds its own inline parse (`:256-260`), the two lists ignore the parameter |

All four accept the same `from` and `to` (`time.RFC3339`, fractional seconds allowed, date-only rejected), return the same two messages, and check the instants before the offset. The first value wins when a parameter is repeated.

Validators (both run on a parsed period):

| Rule, in order | `reports.ValidatePeriod` (`period.go:31`) | `inventory.validatePeriod` (`report.go:204`) |
|---|---|---|
| zero instant (`0001-01-01T00:00:00Z`) | `from and to are required` | no rule |
| `from` before `to` | `from must be before to` | same |
| at most 366 days | `period must not exceed 366 days` | `at most 366 days` |
| offset in [-720, 840] | `tz_offset_minutes must be between -720 and 840` | `tz_offset_minutes out of range` |

`ValidateReportPeriodQuery`, `ValidateGrossProfitQuery` and `validateListQuery` only wrap the Inventory one. Both slices prefix `invalid report period: ` and answer 400 `INVALID_PERIOD`.

Where validation runs: the 11 report reads validate inside the authorized read. `StockCard`, `ListReceipts` and `ListProductions` (`stockreads.go:317,375,390`) validate **before** opening it.

Other rejected input: an unknown `section` is 400 `INVALID_INPUT` in reports and 400 `INVALID_SECTION` in inventory; a malformed `shiftId` is 400 `INVALID_INPUT`. These differences stay.

### 2.3 Similar windows that stay as they are

`audit/http.go` (`occurred_from`/`occurred_to`), `shift/http.go` (`closed_from`/`closed_to`) and `sales/http.go` (`completed_from`/`completed_to`) have other parameter names, a 31-day cap, optional or empty windows, and a 400 built from `response.ErrInvalid` rather than `INVALID_PERIOD`. They are history pages, not report periods. Their routes sit behind `RequireCapability`, so an unauthorized caller gets a 403 before parsing. That 403 writes no audit row today, and this issue does not change it.

## 3. The period module

New package `internal/platform/period`. It imports `platform/command` and the standard library, and knows nothing of Echo.

```go
const MaxDays = 366
var ErrInvalid = errors.New("invalid report period")

// Raw is a period as the request carried it, not yet parsed.
type Raw struct{ From, To, TZOffsetMinutes string }
func FromValues(v url.Values) Raw        // cannot fail
func (r Raw) Parse() (Period, error)     // parse, then Validate

// Period is [From, To) with the client's UTC offset in minutes.
type Period struct { From, To time.Time; TZOffsetMinutes int }
func (p Period) Validate() error
func (p Period) Location() *time.Location
func (p Period) Previous() Period
func (p Period) PreviousComparable(now time.Time) (Period, bool)
func (p Period) DayKeys() []string
func (p Period) IncludesNow(now time.Time) bool

// The only production caller of Raw.Parse.
func ExecuteRead[T any](ctx context.Context, r *command.Runner, actor command.Actor,
	spec command.ReadSpec, raw Raw,
	fn func(command.ReadContext, Period) (T, error)) (T, error)
```

- **Order:** authority reload, `spec.Required`, `raw.Parse()`, `fn`. All of it happens in one snapshot and one transaction.
- **Checks and wording** are those of `reports.ValidatePeriod`, the stricter and more specific validator.
- **The calendar helpers** move unchanged from `reports/period.go`, because Go allows no methods on an alias of another package's type.
- **Aliases** follow the existing `Actor = command.Actor` convention: `reports.PeriodQuery` and `inventory.ReportPeriodQuery` alias `period.Period`; both `ErrInvalidPeriod` variables alias `period.ErrInvalid`. Loaders, Excel writers and error mappers keep their code. `inventory.GrossProfitQuery`, `StockCardQuery` and `ListQuery` are deleted.

## 4. Parsing moves inside the read

Each slice gets one private wrapper, `executePeriodRead`, which names its capability and forwards to `period.ExecuteRead`. Read methods take `period.Raw`; handlers pass `period.FromValues(c.QueryParams())`.

| Read | Change |
|---|---|
| `reports`: Overview, Products, Shifts, Operations, Promotions | `period.Raw` in, wrapper with `reports.view` |
| `reports.ExportXLSX`, `inventory.ExportXLSX` | also take the raw `section` string; the body parses it after the period |
| `reports.ShiftHandover` | takes the raw shift ID; the body checks the two capabilities, then parses the UUID with today's message, then loads the row |
| `inventory`: GrossProfit, StockMovement, Purchasing, Shrinkage | `period.Raw` in, wrapper with `inventory.view_costs` |
| `inventory`: StockCard, ListReceipts, ListProductions | `period.Raw` in, wrapper with `inventory.administer`, denial operation stays empty |

The two lists must keep ignoring `tz_offset_minutes`, so their handlers blank it before the read. The stock card handler still parses `ingredient_id` first: `RequireCapability` has already refused unauthorized callers there.

**Overlap with #60.** `report_stock_movement.go` changes only in the import block and the `StockMovement` wrapper. `stockreads.go` changes only in the import block, three signatures with their guards, one lint comment, and the deletion of `validateListQuery`. The closures name the parsed period `query`, so every body line stays identical. No loader or stock calculation is touched.

## 5. `command.ExecuteRead` audits body denials

```go
result, err := fn(ReadContext{Queries: q, Actor: actor, Capabilities: caps})
if err != nil {
	if r.policy.IsSecurityDenial(err) {
		return deny(authority, err)
	}
	return zero, err
}
```

`deny` is the existing closure: it rolls the read back, writes one audit row in a separate transaction when `Policy.AuditReadDenials` is set, and returns the original error. The three denial sources (reload, `Required`, body) are exclusive returns, so one call writes at most one row.

A security denial is `command.ErrUnauthorized`, `command.ErrForbidden`, `command.ErrInvalidManagerPIN`, or one of the policy's `SecurityDenials`, bare or wrapped. No slice sets `SecurityDenials`. `response.ErrForbidden` and `response.ErrUnauthorized` are different values and do **not** count.

The contract for bodies: return the denial and do not audit it.

### 5.1 Every caller

Production code calls `command.ExecuteRead` at 16 sites. For each, two questions: can a body return a security denial, and does anything else audit it? The search covered every use of the sentinels and every `InsertAuditEvent` call outside tests.

| Call site | Reads behind it | Audits read denials | Body can deny | Effect |
|---|---|---|---|---|
| `audit/executor.go:65` | ListAuditEvents, ListAuditActors | yes | no | none |
| `catalog/executor.go:93` | management menu, modifier groups, sellable menu, stations, availability menu | no | no | none |
| `guestorder/runner.go:55` | GetTableQR, ListTableQRCodes, staff inbox | no | no | none |
| `inventory/executor.go:67` | units, ingredients, ingredient, recipe, menu costing, stock, stock card, receipts, productions, batch options, 5 reports, `CheckReportAccess` | yes | no | none |
| `platform/features/commands.go:97` | ListFeatures | no | no | none |
| `preparation/executor.go:117` | active queue | yes | no | none |
| `promotions/reads.go:61` | campaign list | yes | no | none |
| `reports/executor.go:100` | 5 reports, export, `CheckAccess` | yes | no | none |
| `reports/executor.go:119` | `ShiftHandover`, `CheckHandoverAccess` | yes | **yes** | **would be audited twice** |
| `sales/completed_sale_list.go:85` | completed sales list | yes | no | none |
| `sales/executor.go:80` | session, active sessions, completed sale (2) | yes | no | none |
| `shift/executor.go:75` | current shift, closed shifts, closed shift | yes | no | none |
| `staff/reads.go:19` | staff list | no | no | none |
| `staff/reads.go:62` | staff me | no | no | none |
| `store/reads.go:90` | store profile | no | no | none |
| `tables/executor.go:60` | table overview | no | no | none |

- **Audited twice:** only `reports/executor.go:119`, whose wrapper audits body denials itself. The pipeline change and the removal of that wrapper's audit must therefore land in the **same commit**.
- **Newly audited:** none today. A future body denial is audited automatically in the slices that audit read denials.
- **Nested reads:** no read body starts another pipeline call. One that did could audit once per level, so ADR-097 forbids it.
- **Mutations:** `ExecuteMutation` is unchanged. A denial returned by a mutation body is still not audited; that is a separate decision.

### 5.2 Removing the special case

`auditReadBodyDenial` and the `enteredBody` flag go. `ShiftHandover` then calls `command.ExecuteRead` directly with `ReadSpec{Operation: OpShiftHandover}`, and `ExecuteReadContext`, `CheckHandoverAccess`, `CheckAccess` and the unused `ExecuteRead` wrapper are deleted.

The audit row is identical: same event type and operation, same `reason`, and the actor and session named (Reports uses `AttributeActorAlways`, and the reload has confirmed the session by the time a body runs). The log line keeps its text, `reports authorization denied`.

## 6. HTTP behaviour

Status, code, message and denial rows are unchanged for all 15 pre-checked cases and for valid requests. The exceptions:

1. **Two Inventory messages** (still 400 `INVALID_PERIOD`), on the five reports, the stock card and, for the first, the two lists:
   - `at most 366 days` becomes `period must not exceed 366 days`
   - `tz_offset_minutes out of range` becomes `tz_offset_minutes must be between -720 and 840`

   The web app translates `INVALID_PERIOD` by code on all these screens, so staff see no difference.
2. **Exports with two faults:** a well-formed but out-of-bounds period *and* an unknown `section` now reports the period (`INVALID_PERIOD`) instead of the section (`INVALID_INPUT` / `INVALID_SECTION`). Still 400. With an unparseable period, the period already won.
3. **The literal instant `0001-01-01T00:00:00Z`** on Inventory endpoints is now always 400 `INVALID_PERIOD` with `from and to are required`. Before, it was accepted if the span was at most 366 days.
4. **Authority lost between the middleware and the read**, on the stock card and the two lists with a bad period: now 401 or 403 with a denial row, as already happens with a good period. Before, it was a 400.

Exceptions 1 to 3 are the price of having one validator. Keeping the old wording would need per-slice messages for text no user sees.

## 7. Tests

**Pipeline** (`internal/platform/command/pipeline_integration_test.go`):

- `TestReadBodyDenialIsAuditedOnce`: a bare denial, a wrapped denial and a slice `SecurityDenials` value each write exactly one row naming actor, session and reason; the error comes back unchanged and no partial data leaks; a policy without `AuditReadDenials` and an ordinary error write none; a reload denial never reaches the body and writes one row.
- `TestPeriodReadAuthorizesBeforeParsing`: no session or no capability, combined with a malformed, out-of-bounds or valid period, gives the denial and one row; an authorized caller gets `period.ErrInvalid` and no row; the body runs only for authorized and valid.

**Period unit tests:** every rejected form with its exact message, precedence between faults, and the calendar tests moved from Reports.

**HTTP contract** (added first, green on today's code): every endpoint with every kind of malformed input, checking code and message for a Manager, and 403 with exactly one denial row for a Barista. It also covers the malformed `section` and shift UUID.

## 8. Alternatives rejected

- **Parse in the handler and pass the error into the read:** still leaves the ordering to each handler.
- **A `Validate` hook on `command.ReadSpec`:** puts report concepts in the pipeline that every slice uses, when a generic wrapper needs no pipeline change.
- **Checking capability in middleware:** ADR-048 forbids it as the only enforcement point, and those denials are not audited.
- **Sharing with the 31-day history windows:** different names, limits, optionality and codes; the shared part would be one `time.Parse` call.

## 9. ADR-097 draft

Append to `spec/decisions.md` after a `---` separator. Numbers 093 to 096 are left for branches in flight; ADR-092 is the latest on `master`.

> ## ADR-097: Report reads authorize before they parse, and the read pipeline audits every denial
>
> * **Decision Date:** 2026-12-27
> * **Status:** Accepted. Strengthens ADR-048; replaces the `ExecuteReadContext` mechanism named in ADR-086.
> * **Context:** A malformed report period from an unauthorized caller must be denied and audited, not answered with a 400. Fifteen handler branches in `internal/reports` and `internal/inventory` each enforced that order with an extra read transaction, over four copies of the period parser and two validators. `command.ExecuteRead` did not audit a denial returned by a read body, so Reports rebuilt denial auditing for the shift handover.
> * **Decision:**
> * A report read receives its period unparsed (`period.Raw`) and runs through `period.ExecuteRead` in `internal/platform/period`, which reloads authority, verifies the capability, parses and validates the period, and only then runs the body, all in one snapshot. Handlers never parse a period.
> * Other report input that can be malformed (export section, shift ID) is passed raw and parsed in the body after authorization.
> * `internal/platform/period` owns the only report period parser and validator: RFC 3339 `[from, to)`, at most 366 days, and an optional `tz_offset_minutes` in [-720, 840]. Slices alias its error and map it to `400 INVALID_PERIOD`.
> * `command.ExecuteRead` treats a security denial returned by the body like one from the authority reload or the required capability: under `AuditReadDenials` it writes exactly one denial event. A body returns the denial, never audits it, and never starts another pipeline read.
> * **Rejected:** Keeping a pre-check per handler (each new endpoint must remember it); authorizing reports in HTTP middleware (ADR-048, and those denials are not audited); a validation hook on `ReadSpec` (report concepts in every slice's pipeline); folding in the 31-day audit, shift and sales history windows (different names, limits and error codes).
> * **Consequences:** A malformed request costs one transaction instead of two. A period fault is reported before an unknown export section. Inventory's two differently worded period messages take the shared wording; codes and statuses are unchanged. A new read that decides ownership inside its body is audited without extra code. Routes behind `RequireCapability` still refuse with an unaudited 403 before any read begins.

## 10. Risks

- **#60 edits the same two Inventory files.** The overlap is limited to signatures and imports; whichever branch lands second resolves it by keeping its own body lines.
- **Merge order of ADRs.** Other branches also append to `spec/decisions.md`; conflicts there are resolved by keeping both records.
- **A future handler could call `Raw.Parse` directly.** Its doc comment forbids it, and the plan ends with a search for such calls.
