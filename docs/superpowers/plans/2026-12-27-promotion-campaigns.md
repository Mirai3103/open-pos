# Promotion Campaigns Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Managers define Campaigns with percent or fixed Promotions; the POS applies them automatically to items and bills, and every correction, refund and report stays exact.

**Architecture:** A leaf package `internal/discount` holds the pure calculation and the only code that writes discount rows. `sales` and `preparation` call it while holding the Check lock. `internal/promotions` is an ordinary slice for managing definitions. Menu prices stay immutable; discounts are rows allocated to Charge Allocations.

**Tech Stack:** Go, Echo, sqlc, PostgreSQL 18; React, TanStack Router/Query, orval, Tailwind; Bun.

**Spec:** `docs/superpowers/specs/2026-12-27-promotion-campaigns-design.md`. Read it before any task.

## Global Constraints

- Whole-VND `int64` everywhere, with overflow checks. No floats for money.
- Percent discounts round up to the next 1.000đ: per unit for `ITEM`, once on the total for `BILL`. Cap, unit price and Net limit the result after rounding. Fixed amounts are not rounded.
- One `ITEM` Promotion per line, then one `BILL` Promotion per Check. Largest discount wins; ties go to earliest `created_at`, then lowest id.
- Dates and windows are evaluated at fixed UTC+7. Windows include the start and exclude the end; end may be 24:00; no window crosses midnight. Dates include both ends.
- `charge = menu-price allocations − discount allocations − live adjustments`, in every phase and every invariant check.
- `committed_items` prices are never changed. Comp is never used as a discount. The client never calculates discounts (ADR-053).
- Lock order is unchanged: Check(s), Session, Shift for Check commands; Session, Draft, Checks for Submit. Promotion definitions are read without locking.
- Core packages must not import `internal/inventory`. `sales` and `preparation` must not import `internal/promotions`; both may import `internal/discount`.
- Migration number is `000034`: the receipt branch already uses `000033`.
- UI copy is Vietnamese; code, API and docs are English.
- Generated files come only from `task codegen` (repo root). Never edit them by hand.
- One commit per task on this branch, plain messages with no attribution trailer. Do not push or open a PR.
- Integration tests need `task db:up` and `TEST_DATABASE_URL=postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable`. Go commands run from `apps/server`; web commands from `apps/web`.

## Review Focus

1. **Cancelling an item drops the bill below its minimum, so the charge rises.** 150.000 with 50.000 off is 100.000; cancelling 10.000 leaves 140.000. This must succeed, not trip an invariant. (Task 6)
2. **The estimate changes before Commit** because a window closed. The cashier must see and collect the committed balance, never the estimate. (Task 10)
3. **The server runs in UTC near a local date change.** 2027-01-05 18:30 UTC is Wednesday 01:30 in the cafe. (Task 1)
4. **Units of an unevenly discounted line are corrected one at a time after payment.** A 10.000 discount over 3 units must release 3.333, 3.333, 3.334. (Task 6)
5. **A targeted item changes category after it was committed.** An open Check keeps judging it by its category at commit. (Task 4)

## File Structure

| Path | Responsibility |
|---|---|
| `apps/server/internal/discount/{engine,schedule,round}.go` | Pure calculation, no database |
| `apps/server/internal/discount/{load,recalculate,release}.go` | Read definitions; write Check discounts and releases |
| `apps/server/internal/promotions/` | Campaign and Promotion management slice |
| `apps/server/sql/queries/{discount,promotions}.sql` | Queries for each |
| `apps/server/internal/sales/{discounts,draft_estimate}.go` | Projection of discounts; draft estimate |
| `apps/server/internal/reports/promotions.go` | Campaign report |
| `apps/web/src/features/promotions/{api,components,lib}` | Management page |
| `apps/web/src/features/pos/components/discount-lines.tsx` | Shared discount display |

---

### Task 1: Pure discount engine

**Files:**
- Create: `apps/server/internal/discount/engine.go`, `schedule.go`, `round.go`
- Test: `apps/server/internal/discount/engine_test.go`, `schedule_test.go`

**Interfaces (produces):**

```go
type Scope string // ScopeItem = "ITEM", ScopeBill = "BILL"
type Kind string  // KindPercent = "PERCENT", KindFixed = "FIXED"

type Window struct{ Weekday, StartMinute, EndMinute int } // ISO weekday 1..7; end 1..1440
type Date struct{ Year int; Month time.Month; Day int }

type Promotion struct {
    ID, CampaignID uuid.UUID
    CampaignName, Name string
    Scope Scope
    Kind Kind
    Value int64            // percent 1..100, or VND
    MaxDiscountVND *int64  // BILL percent only
    MinBillVND, MaxBillVND *int64
    WholeMenu bool
    CategoryIDs, MenuItemIDs map[uuid.UUID]struct{}
    From Date              // effective: Campaign dates narrowed by Promotion dates
    To *Date
    Windows []Window
    CreatedAt time.Time
}
type Line struct {
    AllocationID, MenuItemID uuid.UUID
    CategoryID uuid.NullUUID
    UnitPriceVND int64
    Quantity int32        // charged units that may be discounted
    CompedQuantity int32  // counts toward Subtotal only
    EligibleAt time.Time
}
type Share struct{ AllocationID uuid.UUID; AmountVND int64 }
type Applied struct{ Promotion Promotion; AmountVND int64; Shares []Share }
type Result struct{ SubtotalVND, DiscountVND int64; Applied []Applied }

func (p Promotion) ActiveAt(at time.Time) bool
func Evaluate(lines []Line, promotions []Promotion, billAt time.Time) (Result, error)
func EvaluateItems(lines []Line, promotions []Promotion, subtotalVND int64) ([]Applied, error)
func SplitUnitShare(remainingVND int64, remainingUnits int32) int64
```

`Applied` lists `ITEM` entries grouped by Promotion, then at most one `BILL` entry. Lines with zero discount are omitted.

- [ ] **Step 1: Write failing tests**

```go
func TestEvaluate_SpecExample(t *testing.T) {
    // coffee 2x50_000 with ITEM 20%, cake 1x100_000, BILL 10% for 150_000..500_000
    require.Equal(t, int64(200_000), got.SubtotalVND)
    require.Equal(t, int64(38_000), got.DiscountVND)
    require.Equal(t, []Share{{coffee, 20_000}}, got.Applied[0].Shares)
    require.Equal(t, []Share{{coffee, 8_000}, {cake, 10_000}}, got.Applied[1].Shares)
}
func TestPercentRoundsUpPerUnit(t *testing.T)   // 29_000 at 15%, qty 2 => 10_000
func TestPercentNeverExceedsPrice(t *testing.T) // 500 at 50% => 500
func TestBillPercentCapAfterRounding(t *testing.T) // 333_000 at 10%, cap 33_500 => 33_500
func TestFixedItemAppliesPerUnitAndClamps(t *testing.T) // 15_000 off 10_000 x3 => 30_000
func TestBestPromotionWinsThenOldestThenLowestID(t *testing.T)
func TestBillBoundsAreInclusiveOnSubtotal(t *testing.T) // 150_000 and 500_000 match; 149_999 and 500_001 do not
func TestItemPromotionHonoursBillBounds(t *testing.T)
func TestCompedUnitsCountTowardSubtotalOnly(t *testing.T)
func TestLargestRemainderSharesSumExactly(t *testing.T) // nets 10_000 x3, 10_000 off => 3_334, 3_333, 3_333
func TestCategoryItemAndWholeMenuTargets(t *testing.T)
func TestEvaluateRejectsOverflow(t *testing.T)
func TestEmptyLinesGiveZeroResult(t *testing.T)

func TestActiveAt(t *testing.T) {
    // window Wednesday 660..900; Campaign 2027-01-01..2027-01-31
    // 2027-01-06 10:59 +07 false; 11:00 true; 14:59 true; 15:00 false
    // 2027-01-07 12:00 +07 false
    // window Wednesday 0..120: 2027-01-05T18:30:00Z true   (Review Focus 3)
    // window end 1440: 23:59 true
    // no windows: 2027-01-31T16:59:59Z true, 2027-01-31T17:00:00Z false
}
```

- [ ] **Step 2:** Run `go test ./internal/discount`. Expected: build failure, undefined types.
- [ ] **Step 3: Implement.** Percent amount is `ceil(base × percent / 100_000) × 1_000`, computed with integers. Largest-remainder ties go to line order. Callers pass lines in `(created_at, id)` order. `SplitUnitShare` returns `remaining / units`, or all of `remaining` for the last unit.
- [ ] **Step 4:** Run `go test -race ./internal/discount`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(discount): add pure promotion engine`.

---

### Task 2: Schema and Check discount persistence

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000034_add_promotion_campaigns.sql`, `apps/server/sql/queries/discount.sql`, `apps/server/internal/discount/load.go`, `recalculate.go`, `release.go`
- Test: `apps/server/internal/discount/discount_integration_test.go`, `testmain_integration_test.go`

**Schema:**

| Object | Columns and rules |
|---|---|
| `promotion_campaigns` | id uuidv7, name 1–80 trimmed, starts_on date, ends_on date null ≥ starts_on, enabled, archived_at null, created_at, updated_at |
| `promotions` | id, campaign_id FK, name 1–80, enabled, scope, kind, value (1–100 for PERCENT, >0 for FIXED), max_discount_vnd null (>0, BILL PERCENT only), whole_menu (false for BILL), min_bill_vnd / max_bill_vnd null (≥0, min ≤ max), starts_on / ends_on null, archived_at null, created_at, updated_at |
| `promotion_target_categories`, `promotion_target_items` | (promotion_id, category or item id) primary key |
| `promotion_windows` | promotion_id, weekday 1–7, start_minute 0–1439, end_minute 1–1440, end > start |
| `check_discounts` | id, check_id FK, promotion_id FK, campaign_id FK, campaign_name, promotion_name, scope, kind, value, max_discount_vnd, created_at |
| `check_discount_allocations` | id, check_discount_id FK cascade, charge_allocation_id FK, amount_vnd > 0, unique pair |
| `discount_releases` | (charge_adjustment_id, check_discount_allocation_id) primary key, amount_vnd > 0 |
| `checks` | `discount_evaluated_at` not null, backfilled from created_at; `discounts_locked_at` null, backfilled for Checks with a Payment or not OPEN |
| `committed_items` | `menu_category_id` null FK, backfilled from the menu item; `promotion_eligible_at` not null, backfilled from committed_at |
| `charge_adjustments` | replace `charge_adjustment_amount_positive` with `amount_vnd >= 0` |

Views:
- `effective_check_discounts(check_discount_id, check_id, charge_allocation_id, committed_item_id, amount_vnd)`: allocation amount minus releases whose adjustment kind is `CANCELLATION` or `WITHDRAWAL`. Comp releases stay counted.
- `preparation_unit_discounts(preparation_unit_id, amount_vnd)`: for `STANDARD` units, mapped to allocations with the same cumulative range as `ResolveCompSource`. A corrected unit gets the sum of its adjustment's releases. The remaining units, by `unit_number`, get `floor(remaining / n)` of each discount allocation, and the remainder goes one VND each to the last `remaining mod n` of them, matching successive `PlanUnit` calls.

**Interfaces (produces):**

```go
var ErrLocked = errors.New("check discounts are locked")

func LoadPromotions(ctx context.Context, q *sqlc.Queries) ([]Promotion, error) // enabled, unarchived, both levels
func CheckLines(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) ([]Line, error)
// Recalculate replaces all discounts of an unlocked Check, stores and returns its charge.
func Recalculate(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (chargeVND int64, err error)
// AddToLocked gives ITEM discounts to new allocations of a locked Check, stores and returns its charge.
func AddToLocked(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, allocationIDs []uuid.UUID) (chargeVND int64, err error)
func Lock(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, at time.Time) error // no-op if locked
func IsLocked(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (bool, error)
func SumForCheck(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (int64, error)

type Release struct{ CheckDiscountAllocationID uuid.UUID; AmountVND int64 }
type Correction struct{ NetVND int64; Releases []Release }
// These price a correction. Unlocked: menu price and no releases. Locked: net price and releases.
func PlanUnit(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID) (Correction, error)
func PlanAllocation(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID) (Correction, error)
func RecordReleases(ctx context.Context, q *sqlc.Queries, adjustmentID uuid.UUID, releases []Release) error
```

All functions require the caller to hold the Check lock. `CheckLines` sets `Quantity` to allocation quantity minus corrected units (zero after withdrawal) and `CompedQuantity` to the number of Comps. Zero releases are not stored. `PlanUnit` counts every `CANCELLATION` and `COMP` adjustment, live or post-sale, as a corrected unit. Within a batch, record each unit before planning the next.

- [ ] **Step 1: Write failing integration tests** seeding rows by SQL: `TestLoadPromotions_SkipsDisabledAndArchivedAtBothLevels`, `TestLoadPromotions_NarrowsDatesToCampaign`, `TestRecalculate_StoresSpecExample` (charge 162_000, shares 20_000 / 8_000 / 10_000), `TestRecalculate_ReplacesEarlierDiscounts`, `TestRecalculate_LockedReturnsErrLocked`, `TestAddToLocked_LeavesExistingRowsUntouched`, `TestPlanUnit_LockedReleasesSumToAllocation`, `TestPlanUnit_UnlockedUsesMenuPrice`, `TestUnitDiscountView_SumsToAllocations` (one line split over two Checks), `TestEffectiveDiscountView_KeepsCompReleases`.
- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/discount`. Expected: FAIL.
- [ ] **Step 3:** Write the migration and queries, run `task server:sqlc` from the root, implement the functions.
- [ ] **Step 4:** Repeat Step 2's command and `go test ./internal/platform/database`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(discount): persist check discounts and releases`.

---

### Task 3: Campaign management API

**Files:**
- Create: `apps/server/internal/promotions/{promotions,validate,commands,reads,http,routes}.go`, `apps/server/sql/queries/promotions.sql`
- Modify: `apps/server/internal/auth/domain.go` (manager capability), `apps/server/internal/audit/areas.go`, `apps/server/cmd/api/main.go`
- Test: `apps/server/internal/promotions/validate_test.go`, `promotions_integration_test.go`

Follow `internal/store` for runner, policy, error mapping and Swagger comments.

**Interfaces (produces), all requiring `promotions.administer`:**

| Route | Body → data |
|---|---|
| `GET /promotions/campaigns?include_archived=false` | → `[]CampaignResponse`, newest first, promotions nested in creation order |
| `POST /promotions/campaigns`, `PUT /promotions/campaigns/:campaign_id` | `CampaignInput` → `CampaignResponse` |
| `POST /promotions/campaigns/:campaign_id/archive` | `{request_id}` → `CampaignResponse` |
| `POST /promotions/campaigns/:campaign_id/promotions`, `PUT /promotions/:promotion_id` | `PromotionInput` → `CampaignResponse` |
| `POST /promotions/:promotion_id/archive` | `{request_id}` → `CampaignResponse` |

- `CampaignInput`: `request_id, name, starts_on, ends_on?, enabled`. Dates are `YYYY-MM-DD`.
- `PromotionInput`: `request_id, name, enabled, scope, kind, value, max_discount_vnd?, whole_menu, category_ids, menu_item_ids, min_bill_vnd?, max_bill_vnd?, starts_on?, ends_on?, windows: [{weekday, start_minute, end_minute}]`.
- Responses echo these fields plus `id`, `archived_at?`, `created_at`; Campaigns add `status`: `UPCOMING | RUNNING | ENDED | DISABLED | ARCHIVED`, derived at UTC+7. Archived wins, then disabled, then dates.
- Error codes: `CAMPAIGN_NOT_FOUND`, `PROMOTION_NOT_FOUND` (404); `CAMPAIGN_ARCHIVED`, `PROMOTION_ARCHIVED` (409); `PROMOTION_NAME_INVALID`, `PROMOTION_VALUE_INVALID`, `PROMOTION_TARGET_REQUIRED`, `PROMOTION_TARGET_UNKNOWN`, `PROMOTION_BILL_RANGE_INVALID`, `PROMOTION_DATES_INVALID`, `PROMOTION_DATES_OUTSIDE_CAMPAIGN`, `PROMOTION_WINDOW_INVALID` (400).
- Audit types, in a new area `promotions`: `PROMOTION_CAMPAIGN_CREATED`, `_UPDATED`, `_ARCHIVED`, `PROMOTION_CREATED`, `_UPDATED`, `_ARCHIVED`, `promotions.authorization_denied`. Updates record before and after; unchanged updates write no event.

- [ ] **Step 1: Write failing tests.** Unit: one table case per 400 code, including overlapping windows on one weekday (`PROMOTION_WINDOW_INVALID`) and a cap on a non-`BILL PERCENT` Promotion (`PROMOTION_VALUE_INVALID`). Integration: `TestCreateCampaignWithPromotionsRoundTrips`, `TestShrinkingCampaignPastPromotionDatesIsRejected`, `TestUpdateReplacesTargetsAndWindows`, `TestArchiveHidesFromDefaultList`, `TestArchivedCannotBeEdited`, `TestReplayCreatesOneCampaign`, `TestCashierIsDeniedAndAudited`.
- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/promotions`. Expected: FAIL.
- [ ] **Step 3:** Implement and wire the slice next to `storeSlices`. Add the audit area to its label map in `apps/web/src/features/history` as "Khuyến mãi".
- [ ] **Step 4:** Run Step 2's command, `go test ./internal/audit ./internal/auth`, then `task codegen` from the root. Expected: PASS and generated client contains `CampaignResponse`.
- [ ] **Step 5:** Commit `feat(promotions): add campaign management API`.

---

### Task 4: Apply discounts at Commit, lock at Payment

**Files:**
- Create: `apps/server/internal/sales/discounts.go`
- Modify in `apps/server/internal/sales/`: `commit.go`, `financials.go`, `payments.go`, `projection.go`, `completed_sale_reads.go`, `completed_sale_list.go`, `guest_round.go`, `transfer_reference.go`, `dto.go`
- Modify: `apps/server/sql/queries/{sales,preparation}.sql`, `apps/server/internal/preparation/cancel_charges.go`, `apps/server/internal/guestorder/staff_actions.go`, `apps/server/cmd/api/main.go`
- Test: `apps/server/internal/sales/discount_commit_integration_test.go`, `financials_test.go`; `apps/server/internal/guestorder` acceptance integration test

**Interfaces:**
- Consumes: `discount.Recalculate`, `AddToLocked`, `Lock`, `IsLocked`, `SumForCheck`.
- Produces:

```go
// CheckFinancialInputs gains DiscountVND. Discount plus adjustments above base is an invariant error.
type CheckDiscountShareResponse struct {
    ChargeAllocationID uuid.UUID `json:"charge_allocation_id"`
    AmountVND          int64     `json:"amount_vnd"`
}
type CheckDiscountResponse struct {
    ID            uuid.UUID `json:"id"`
    PromotionID   uuid.UUID `json:"promotion_id"`
    CampaignName  string    `json:"campaign_name"`
    PromotionName string    `json:"promotion_name"`
    Scope         string    `json:"scope"`
    AmountVND     int64     `json:"amount_vnd"`
    Allocations   []CheckDiscountShareResponse `json:"allocations"`
}
// CheckResponse and CompletedSaleCheckResponse gain:
//   DiscountVND int64 `json:"discount_vnd"`; Discounts []CheckDiscountResponse `json:"discounts"` (never null)

func commitOrderDraftCore(ctx context.Context, q *sqlc.Queries, actor Actor, sessionID uuid.UUID,
    eligibleAt *time.Time) (commitAudit, error) // nil means commit time
func settleIfCovered(ctx context.Context, q *sqlc.Queries, actor Actor, checkID uuid.UUID,
    chargeVND int64, at time.Time) (settled bool, err error)

// test helper, reused by Tasks 5–8
type promoSeed struct{ Scope, Kind string; Value int64; WholeMenu bool; ItemIDs, CategoryIDs []uuid.UUID
    MinBill, MaxBill, Cap *int64; Windows []discount.Window }
func (e *salesEnv) seedPromotion(t *testing.T, p promoSeed) uuid.UUID
```

- `AcceptGuestRoundInput` and `guestorder.AcceptRoundInput` gain `SubmittedAt time.Time`, set from the guest request's `created_at`.
- `committed_items` store the category id and eligible time. A Check created by Commit gets the same time as `discount_evaluated_at`.
- Unlocked Check: `Recalculate`. Locked OPEN Check: `AddToLocked`. Then `settleIfCovered`, which locks, settles with actor and Session Shift, and writes `CHECK_SETTLED`.
- `recordPayment` calls `Lock` when inserting the Payment. It never recalculates. Every settlement path locks.
- Update every charge equation: `assertChargeMatchesAllocations`, `checkFacts.check`, `GetPreparationCheckFinancials` with `cancelCheckEquation`, and `ListCompletedSaleSummaries`.
- `commitAudit` gains `discount_vnd` and `check_charge_vnd`.

- [ ] **Step 1: Write failing tests:** `TestCommit_AppliesItemAndBillDiscounts`, `TestCommit_SecondRoundRecalculatesAndReachesThreshold`, `TestCommit_ItemUsesOwnTimeBillUsesOpeningTime`, `TestPayment_LocksDiscounts`, `TestCommit_AfterPartialPaymentKeepsBillDiscount`, `TestPayment_IgnoresPromotionEditedAfterCommit`, `TestCommit_EditedPromotionTakesEffectNextRound`, `TestVoidedFirstPaymentStaysLocked`, `TestCommit_FreeBillSettlesAndCanBeSubmitted`, `TestCommit_CategoryChangeAfterCommitKeepsDiscount` (Review Focus 5), `TestConcurrentCommitAndPaymentKeepEquation`, `TestCompletedSaleCarriesDiscounts`, `TestCompletedSaleListShowsDiscountedCharge`, and in guestorder `TestAcceptRound_UsesGuestSubmissionTime` (submitted 14:55, accepted 15:02 keeps an 11:00–15:00 discount).
- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/sales ./internal/guestorder -run 'Discount|Commit_|Payment_|Completed|AcceptRound|VoidedFirst|ConcurrentCommit'`. Expected: new tests FAIL.
- [ ] **Step 3:** Implement as above.
- [ ] **Step 4:** Run `go test -count=1 -race -tags=integration ./internal/sales ./internal/guestorder ./internal/preparation`. Expected: PASS, existing tests included.
- [ ] **Step 5:** Commit `feat(sales): apply promotions at commit and lock them at payment`.

---

### Task 5: Split, Check merge and Session merge

**Files:**
- Modify: `apps/server/internal/sales/check_restructuring.go`, `session_merge.go`, `apps/server/sql/queries/{sales,discount}.sql`
- Test: `apps/server/internal/sales/discount_restructuring_integration_test.go`

**Interfaces:**
- Consumes: Task 4's `settleIfCovered`, `seedPromotion`.
- Produces: `discount.Clear(ctx, q, checkID) error` (unlocked only) and `discount.MoveLocked(ctx, q, fromCheckID, toCheckID uuid.UUID, at time.Time) error` (repoints rows and locks the target).

Rules: clear discounts before rewriting allocations, then recalculate every Check that stays OPEN and settle any at zero. A split's new Check copies the source's `discount_evaluated_at`; merges take the earliest. In a Session merge, if any folded Check or the target is locked, call `MoveLocked` for each folded Check, add stored charges, and recalculate nothing.

- [ ] **Step 1: Write failing tests:** `TestSplit_RecalculatesBothChecks` (both fall below the minimum), `TestSplit_NewCheckKeepsOpeningTime`, `TestSplit_PartialQuantityOfDiscountedLine`, `TestMergeChecks_UsesEarliestTimeAndRecalculates`, `TestSessionMerge_UnlockedRecalculates`, `TestSessionMerge_LockedCheckMovesDiscountsUnchanged`, `TestSessionMerge_UnlockedIntoLockedKeepsBothDiscounts`. Each asserts charges and `sum(discounts) == base − charge`.
- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/sales -run 'TestSplit_|TestMergeChecks_|TestSessionMerge_'`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go test -count=1 -race -tags=integration ./internal/sales`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(sales): carry discounts through split and merge`.

---

### Task 6: Cancellation, Comp, withdrawal and Refund

**Files:**
- Modify: `apps/server/internal/preparation/{cancel,cancel_charges,cancel_resolve}.go`, `apps/server/internal/sales/{comp,checkout_recovery,round_withdrawal}.go`
- Test: `apps/server/internal/preparation/discount_cancel_integration_test.go`, `apps/server/internal/sales/discount_corrections_integration_test.go`

**Interfaces:** Consumes `discount.PlanUnit`, `PlanAllocation`, `RecordReleases`, `Recalculate`, `IsLocked`. No new exports.

Rules: each path plans the correction, inserts the adjustment with `NetVND`, and records its releases. Unlocked Checks then take their new charge from `Recalculate`; locked Checks subtract `NetVND`. Settle an OPEN Check whose balance reaches zero. Audit `amount_vnd` is the adjustment amount and charge-before/after are the stored charges. The unlocked charge may rise, so remove "removed ≤ stored" checks on that branch only. A zero-net correction is valid. Post-sale Comp uses `PlanUnit` and does not change the Check.

- [ ] **Step 1: Write failing tests**

```go
func TestCancel_AfterPaymentRefundsNetPrice(t *testing.T)
// spec example paid 162_000; cancel cake => adjustment 90_000, charge 72_000, pending refund 90_000
func TestCancel_LosingThresholdCanRaiseCharge(t *testing.T) // 100_000 => 140_000 (Review Focus 1)
func TestCancel_AfterPaymentUnevenUnitsReleaseExactly(t *testing.T)
// 3 units, 10_000 off => releases 3_333, 3_333, 3_334; final charge 0 (Review Focus 4)
func TestCancel_BatchOfSameLineReleasesExactly(t *testing.T)
func TestComp_BeforePaymentKeepsThreshold(t *testing.T)
func TestComp_AfterPaymentUsesNet(t *testing.T)
func TestComp_PostSaleUsesNetAndCapsRefund(t *testing.T)
func TestComp_FreeUnitRecordsZeroAdjustment(t *testing.T)
func TestWithdrawal_PaidRoundRefundsNet(t *testing.T)
func TestWithdrawal_UnpaidRoundRecalculates(t *testing.T)
func TestRefund_CannotExceedNetAdjustment(t *testing.T)
```

- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/preparation ./internal/sales -run 'TestCancel_|TestComp_|TestWithdrawal_|TestRefund_'`. Expected: new tests FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go test -count=1 -race -tags=integration ./internal/preparation ./internal/sales ./internal/shift`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(sales): correct and refund discounted charges at net price`.

---

### Task 7: Draft estimate and guest bill

**Files:**
- Create: `apps/server/internal/sales/draft_estimate.go`
- Modify: `apps/server/internal/sales/{dto,projection}.go`, `apps/server/internal/guestorder/{dto,guest_reads}.go`, `apps/server/sql/queries/guestorder.sql`
- Test: `apps/server/internal/sales/draft_estimate_integration_test.go`, guestorder reads integration test

**Interfaces (produces):**

```go
type DraftEstimateDiscount struct {
    PromotionName string `json:"promotion_name"`
    Scope         string `json:"scope"`
    AmountVND     int64  `json:"amount_vnd"`
}
type DraftEstimateResponse struct {
    DraftSubtotalVND int64 `json:"draft_subtotal_vnd"`
    Discounts        []DraftEstimateDiscount `json:"discounts"` // whole resulting Check
    CheckChargeVND   int64 `json:"check_charge_vnd"`            // Check after Commit
    AddedChargeVND   int64 `json:"added_charge_vnd"`            // may be negative
}
// OrderDraftResponse gains Estimate *DraftEstimateResponse `json:"estimate"`
```

`Estimate` is set only for a non-empty EDITABLE draft in the single-Session projection; it is null in the Session list. It reads and never writes. New lines use the current time; a new Check uses the current time as its opening time. For a locked Check use `EvaluateItems` on the new lines and include existing discounts.

`GuestTableTotalsResponse` gains `discount_vnd`; each guest active session gains `discounts: [{promotion_name, amount_vnd}]`, from `effective_check_discounts` of its live Checks. Pending totals stay at menu price.

- [ ] **Step 1: Write failing tests:** `TestEstimate_EqualsCommit` (estimate then Commit in the same window gives the same charge), `TestEstimate_JoinsExistingCheckAndReachesThreshold`, `TestEstimate_LockedCheckKeepsBillDiscount`, `TestEstimate_IncompleteDraftItemUsesKnownPrice` (sized item without a size contributes 0), `TestEstimate_NullForEmptyDraftAndList`, `TestGuestStatus_ShowsDiscountedTotalAndLines`, `TestGuestStatus_PendingStaysAtMenuPrice`.
- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/sales ./internal/guestorder -run 'TestEstimate_|TestGuestStatus_'`. Expected: FAIL.
- [ ] **Step 3:** Implement; run `task codegen` from the root.
- [ ] **Step 4:** Run both packages in full with `-race`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(sales): estimate promotions on drafts and guest bills`.

---

### Task 8: Reports

**Files:**
- Create: `apps/server/internal/reports/promotions.go`
- Modify: `apps/server/sql/queries/{reports,inventory}.sql`, `apps/server/internal/reports/{dto,overview,products,shifts,export,http,slices}.go`, `apps/server/internal/inventory/{report,report_export}.go`
- Test: `apps/server/internal/reports/promotions_integration_test.go`, `reports_integration_test.go`, `export_test.go`; `apps/server/internal/inventory/report_test.go`

**Interfaces (produces):**
- `discount_vnd` next to every `comp_vnd` (overview totals, previous period, daily, categories, items, sizes, handover sales summary). `net = gross − discount − comp` there and in the service-mode and hourly figures, which expose only net. `deductions_vnd` stays Comp plus cancelled.
- `GET /reports/promotions?from&to&tz_offset_minutes` (`reports.view`) → `{from, to, total_discount_vnd, bill_count, campaigns: [{campaign_id, campaign_name, bill_count, discount_vnd, promotions: [{promotion_id, promotion_name, bill_count, discount_vnd}]}]}`, ordered by `discount_vnd` descending then name. Names are the current ones.
- Excel section `promotions`, sheet "Khuyến mãi", included in the default export; "Giảm giá" columns beside Comp.

Sources: `effective_check_discounts` joined through Checks to `completed_sales.completed_at`. Bill count is distinct Checks with a positive amount. Inventory revenue is `unit_price_vnd − preparation_unit_discounts.amount_vnd − comp`. Cancelled and wasted loss figures do not change.

- [ ] **Step 1: Write failing tests:** `TestOverview_NetEqualsCompletedCheckCharges` (mix of item discount, bill discount, cancelled, comped and withdrawn units; net equals the sum of Completed Sale Check charges), `TestOverview_BreakdownsSumToTotals`, `TestPromotionReport_CountsBillOncePerCampaign`, `TestPromotionReport_ExcludesCancelledUnits`, `TestPromotionReport_EmptyPeriodReturnsEmptyArray`, `TestHandover_IncludesDiscount`, `TestExport_HasPromotionSheet`, `TestGrossProfit_UsesDiscountedRevenue`.
- [ ] **Step 2:** Run `go test -count=1 -tags=integration ./internal/reports ./internal/inventory`. Expected: new tests FAIL.
- [ ] **Step 3:** Implement; update the accounting comment at the top of `reports.sql`; run `task codegen` from the root.
- [ ] **Step 4:** Repeat Step 2's command. Expected: PASS.
- [ ] **Step 5:** Commit `feat(reports): report promotion discounts`.

---

### Task 9: Management page

**Files:**
- Create: `apps/web/src/routes/_app/manage/promotions.tsx`; `apps/web/src/features/promotions/api/use-promotions.ts`; `components/{promotions-view,campaign-card,campaign-form-modal,promotion-form-modal,target-picker,window-editor,archive-dialog}.tsx`; `lib/{promotion-form,promotion-summary,errors}.ts`
- Modify: `apps/web/src/features/manage/lib/tabs.ts`
- Test: `lib/promotion-form.test.ts`, `lib/promotion-summary.test.ts`, `components/promotion-form-modal.test.tsx`, `components/promotions-view.test.tsx`, existing `tabs.test.ts`

**Interfaces (produces):**

```ts
export interface PromotionFormState { name: string; enabled: boolean; scope: "ITEM" | "BILL"; kind: "PERCENT" | "FIXED";
  value: string; maxDiscount: string; wholeMenu: boolean; categoryIds: string[]; menuItemIds: string[];
  minBill: string; maxBill: string; startsOn: string; endsOn: string;
  windows: { weekdays: number[]; start: string; end: string }[] }
export function toPromotionInput(form: PromotionFormState): { ok: true; input: PromotionBody } | { ok: false; errors: Partial<Record<keyof PromotionFormState, string>> };
export function fromPromotion(p: PromotionsPromotionResponse): PromotionFormState;
export function promotionSummary(p: PromotionsPromotionResponse): string;
```

`PromotionBody` is the generated input type without `request_id`. Add tab `/manage/promotions`, label "Khuyến mãi", group "Thực đơn", capability `promotions.administer`. Follow catalog modals for form patterns and touch-target sizes, and existing hooks for idempotent `request_id` retries.

Copy: "+ Tạo chương trình", "+ Thêm khuyến mãi", "Giảm trên giá món", "Giảm trên toàn bill", "Phần trăm", "Số tiền cố định", "Giảm tối đa", "Áp dụng cho toàn menu", "Tổng bill từ", "đến", "Ngày áp dụng", "Khung giờ hằng tuần", "Để trống là áp dụng cả ngày", "Lưu trữ". Statuses: Sắp chạy, Đang chạy, Đã kết thúc, Đang tắt, Đã lưu trữ. Empty state: "Chưa có chương trình khuyến mãi".

- [ ] **Step 1: Write failing tests**

```ts
expect(promotionSummary(happyHour)).toBe("Món · T4 11:00–15:00");
expect(promotionSummary(bigBill)).toBe("Bill · 150.000–500.000, tối đa 50.000");
// toPromotionInput: weekdays [3, 5] 11:00–15:00 => two windows {660, 900}; "24:00" => 1440
// 15:00–11:00 => errors.windows "Giờ kết thúc phải sau giờ bắt đầu"
// ITEM with no target => errors.categoryIds; percent 0 and 101 => errors.value
// switching ITEM to BILL drops targets; switching to FIXED drops maxDiscount
// fromPromotion(toPromotionInput(x)) round-trips
```

Component tests: only relevant fields show per scope and kind; server error code displays its Vietnamese message; toggling Bật sends the full existing definition; archive asks for confirmation; empty and load-error states render.

- [ ] **Step 2:** Run `bun run test src/features/promotions src/features/manage`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run Step 2's command, `bun run lint` and `bun run build`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(web): manage promotion campaigns`.

---

### Task 10: Selling, payment, history and guest screens

**Files:**
- Create: `apps/web/src/features/pos/components/discount-lines.tsx`, `apps/web/src/features/pos/lib/discounts.ts`
- Modify: `apps/web/src/features/pos/components/{draft-panel,dine-in-panel,check-panel,payment-dialog,pos-payment-dialog,completed-sale-dialog}.tsx`, `apps/web/src/features/pos/api/{use-checkout,use-dine-in}.ts`, `apps/web/src/features/history/components/sale-detail-sheet.tsx`, `apps/web/src/features/history/lib/audit-details.ts`, `apps/guest/src/lib/api.ts`, `apps/guest/src/components/table-orders-view.tsx`, `apps/guest/src/components/cart-view.tsx`
- Test: neighbouring `*.test.tsx`, `lib/discounts.test.ts`, guest view tests

**Interfaces (produces):**

```ts
export function itemDiscounts(check: SalesCheckResponse | null, allocationId: string): { name: string; amountVnd: number }[]; // ITEM only
export function billDiscounts(check: SalesCheckResponse | null): { name: string; amountVnd: number }[];                         // BILL only
```

- Item discounts appear under their line; bill discounts between "Tạm tính" (`base_charge_vnd`) and "Phải trả". Amounts show as `-20.000đ` using the shared formatter. Hide the block when there are no discounts, so undiscounted bills look as they do today.
- Draft panel: "Tạm tính" is `estimate.draft_subtotal_vnd`, then estimated discounts, then "Dự kiến phải trả" from `added_charge_vnd`. When the Check already has charges, also show "Bill sau khi thêm món" from `check_charge_vnd`. While an edit is pending, keep the last estimate dimmed.
- After Commit, use only `balance_vnd`. If it differs from the estimate, update the payment dialog total and quick-cash amounts, and require confirmation again before recording cash.
- A bill settled at zero skips payment and goes straight to submission.
- Guest cart and pending rounds: "Giá trước khuyến mãi". Confirmed totals show discount lines.

- [ ] **Step 1: Write failing tests:** spec example renders 20.000, 18.000 and 162.000 in check panel, completed-sale dialog and sale detail; undiscounted panels are unchanged; draft uses the server estimate; `use-checkout` "estimate 80.000, committed 100.000: shows 100.000 and does not post the old cash amount" (Review Focus 2); zero-balance Commit submits without a payment call; QR uses the discounted balance; guest confirmed and pending copy.
- [ ] **Step 2:** Run `bun run test src/features/pos src/features/history`, and `task guest:test` from the root. Expected: new tests FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run Step 2's commands plus `bun run lint`, `bun run build`, and `task guest:lint`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(web): show promotions while selling and on guest bills`.

---

### Task 11: Report screens and printing

**Files:**
- Create: `apps/web/src/routes/_app/manage/reports/promotions.tsx`, `apps/web/src/features/reports/components/promotions-report-view.tsx`
- Modify: `apps/web/src/features/manage/lib/tabs.ts`, `apps/web/src/features/reports/api/use-reports.ts`, `components/{overview-view,products-view,shift-detail-drawer}.tsx`, `apps/web/src/lib/printing/builders/{business-report,shift-handover}.ts`
- Test: `promotions-report-view.test.tsx`, existing report view and builder tests

Add tab `/manage/reports/promotions`, label "Khuyến mãi", group "Báo cáo", capability `reports.view`. The view reuses the reports toolbar and period, showing total discounted, bill count, and Campaign rows with nested Promotions, plus Excel and A4 print. Add "Giảm giá" beside "Miễn tính tiền (Comp)" on the listed screens and prints.

- [ ] **Step 1: Write failing tests:** Campaign and Promotion rows with counts and amounts; empty state "Không có bill nào được giảm giá trong kỳ này"; overview, A4 and handover contain "Giảm giá" with the API amount.
- [ ] **Step 2:** Run `bun run test src/features/reports src/lib/printing`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run Step 2's command, `bun run lint` and `bun run build`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(web): add promotion report`.

---

### Task 12: Domain docs and whole-system check

**Files:**
- Modify: `CONTEXT.md`, `docs/domain-rationale/02-define-menu-and-modifier-rules.md`, `spec/decisions.md`, `scripts/dev-seed.ts`

- [ ] **Step 1:** In `CONTEXT.md`, define Campaign, Promotion and Check Discount, and revise the Loyalty Benefit, Menu Price and Comp entries so a Check Discount is distinct from each. In rationale 02, mark the discount exclusion as superseded, linking the spec.
- [ ] **Step 2:** Add the next free ADR number on this branch (091 today): allocated discounts, moments, lock at first Payment, net corrections, round-up rule, `internal/discount` as the shared leaf, and rejected alternatives.
- [ ] **Step 3:** Seed Campaign "Mừng khai trương" with a Wednesday 11:00–15:00 `ITEM` 20% on the coffee category and a `BILL` 10% for 150.000–500.000 capped at 50.000.
- [ ] **Step 4:** Run `task check` and `task server:test-integration` from the root. Expected: PASS. Run `task codegen`, then `git status --short`. Expected: no generated changes.
- [ ] **Step 5:** Start the app with seed data. Verify in a browser: create a Promotion; sell, pay and refund the spec example; confirm the report; open the guest bill. Record results in the task report.
- [ ] **Step 6:** Commit `docs: record promotion campaign decisions`.

---

### Task 13: Receipt discount lines (blocked)

**Do not start until the owner says `feat/customer-bills-and-receipt-printing` is merged into `master`.** Tasks 1–12 do not depend on it.

**Files:**
- Modify: `apps/web/src/lib/printing/builders/customer-bill.ts` and its test (from that branch)

- [ ] **Step 1:** Fetch and merge `origin/master`. If ADR numbers collide, renumber ours. Regenerate conflicting generated files with `task codegen`.
- [ ] **Step 2:** Read the merged builder's input type. Add failing tests using the spec example: item discount under its line, then "Tạm tính" 200.000, "Bill lớn -10%" -18.000, "Phải trả" 162.000; an undiscounted bill prints exactly as before.
- [ ] **Step 3:** Implement with Task 10's `itemDiscounts` and `billDiscounts`, moving them to `apps/web/src/lib/` if needed to avoid a `lib` → `features` import.
- [ ] **Step 4:** Run `task check` and `task server:test-integration`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(printing): print promotion discounts on receipts`.
