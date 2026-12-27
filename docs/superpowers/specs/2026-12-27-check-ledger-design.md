# One Check ledger for every charge change — design

Status: proposed, awaiting coordinator agreement. Date: 2026-12-27. Source: GitHub issue #64.

Line and function references are to commit `a58cb9f`. Go paths are relative to `apps/server/internal/`.

## 1. Why

What a Check owes is one rule:

```
charge           = menu-price allocations − discount allocations − live adjustments
effective receipt = payments − voids − completed live refunds
balance          = max(charge − effective receipt, 0)
```

Today that rule, and what follows from it (settle at zero, reopen after a Void, lock the discounts, write the audit), is written out separately in most commands that touch it. Section 3 lists four Go copies of the equation, five settlement writes, four `CHECK_SETTLED` shapes and three "recalculate or subtract" branches. The copies have already drifted apart: Withdraw Round skips the check every other command makes and silently repairs a wrong charge (3.6).

A new charge-changing command must currently get all of this right by copying it. After this work it states its intent, such as "cancel this unit", and one module does the rest.

### Goals

- One Go implementation of the Check equation, one settlement write, one `CHECK_SETTLED` shape, one place that decides between recalculating and keeping discounts.
- Commands state intent. Preparation still owns the Cancellation.
- Lock orders unchanged.
- No change in behaviour that users see, except the items listed in section 8.

### Non-goals

- Reports SQL, the guest bill summary (`guestorder/guest_reads.go`) and `sales/draft_estimate.go`. They read money and write none.
- Completed Sale snapshots and post-sale refund capacity.
- The database schema. There is no migration.
- The three obligations terms of `GetShiftReconciliationTotals` (issue #67).

## 2. Shape of the solution

```
sales ─────────┐
               ├──▶ checkledger ──▶ discount ──▶ sqlc
preparation ───┘                        ▲
promotions, sales/draft_estimate ───────┘   (calculation only)
```

`internal/checkledger` is a new leaf that takes over the writing half of `internal/discount`. `discount` keeps the pure calculation and its two loaders (`LoadPromotions`, `CheckLines`).

It is a separate package rather than more exports on `discount` because it covers payments, settlement and audit, and because `promotions` and the draft estimate need only the calculation.

## 3. Inventory

### 3.1 Check equation copies

| # | Where | Used by | Difference |
|---|---|---|---|
| 1 | `sales/financials.go` `ComputeCheckFinancials` | `projection.go` `checkFacts.check`, `payments.go` `checkBalance`, `refund.go` `loadCheckPendingRefundVND` | Bounds-checked. The last two pass the stored charge as the base. |
| 2 | `sales/payments.go` `assertChargeMatchesAllocations` | `checkBalance`, `assertChargesMatchAllocations`, `commit.go` `commitOrderDraftCore`, `comp.go` `assertLiveCompAdmissible`, `refund.go` `loadCheckPendingRefundVND` | Three queries. Logs the Check id. |
| 3 | `discount/recalculate.go` `storeCharge` | `Recalculate`, `AddToLocked` | Derives and writes. No bounds check: only the database constraint catches a negative. |
| 4 | `preparation/cancel_charges.go` `cancelCheckEquation`, `cancellationEffectiveReceived`, `cancellationNewCharge`, with SQL `GetPreparationCheckFinancials` | Cancel/Change Units | Does not log, and a mismatch error does not name the Check. |

### 3.2 Settlement and charge writes

| Write | Where | Commands |
|---|---|---|
| `SettleCheck` | `payments.go` `settleCheckByPayment` | Pay Cash, Pay Manual QR |
| `SettleCheck` | `discounts.go` `settleIfCovered` | Commit, Accept Guest Round, Split, Merge Checks, Merge Service Sessions |
| `SettleCheck` | `comp.go` `applyLiveCompCharge` | Comp Waste |
| `SettleCheck` | `checkout_recovery.go` `settleWithdrawnCheck` | Cancel Awaiting Submission, Withdraw Round |
| `SettleAdjustedCheck` (same effect) | `preparation/cancel_charges.go` `applyCancelCheckConsequences` | Cancel/Change Units |
| `ReopenCheckAfterPaymentVoid` | `payment_void.go` `reopenCheckAfterPaymentVoid` | Void Payment |
| `SetCheckCharge` | `discount/recalculate.go` `storeCharge`; `session_merge.go` `foldOpenChecks` | Every recalculation; Session merge of locked Checks |
| `UpdateAdjustedCheckCharge` (same SQL) | `comp.go`, `checkout_recovery.go`, `preparation/cancel_charges.go` | Comp, both withdrawals, Cancellation |

### 3.3 `CHECK_SETTLED` payloads

| Written by | Keys |
|---|---|
| Payment | `check_id`, `payment_id`, `sales_shift_id` |
| Commit, Split, Merge Checks, Session merge | `check_id`, `sales_shift_id` |
| Comp | `check_id`, `sales_shift_id`, `charge_before_vnd`, `charge_after_vnd`, `charge_adjustment_id` |
| Withdrawals, Cancellation | `check_id`, `sales_shift_id`, `charge_before_vnd`, `charge_after_vnd` |

### 3.4 Recalculate or subtract

| Where | Unlocked discounts | Locked discounts |
|---|---|---|
| `comp.go` `compedCheckCharge` | `discount.Recalculate` | stored charge − net price |
| `checkout_recovery.go` `lowerWithdrawnCheckCharge` | `discount.Recalculate`, once per Check | stored charge − sum removed |
| `preparation/cancel_charges.go` `correctCancelledUnits` | `discount.Recalculate`, per unit | stored charge − net price, per unit |
| `discounts.go` `discountCommittedLines` | `discount.Recalculate` | `discount.AddToLocked` |
| `session_merge.go` `foldOpenChecks` | `Clear`, then `Recalculate` | `MoveLocked`, then a sum of stored charges |

### 3.5 Lock sequences

| Sequence | Where | Notes |
|---|---|---|
| Check → Session → Shift | `payments.go` `lockCheckForMutation` | Reports Check, Session, Shift problems in that order |
| same, → Payment | `payment_void.go` `lockVoidTarget` | No open Shift is `ErrPaymentVoidShiftClosed` |
| same | `refund.go` `lockRefundScope` | Session may be ACTIVE or CLOSED |
| same, → Refund | `refund.go` `lockRefundForConfirmation` | Missing Check is a defect; Session state ignored |
| same, → Waste, unit | `comp.go` `lockCompSource` | Missing Check or Session is a defect |
| Checks by id → Session → Shift | `check_restructuring.go` `lockChecks` | Split, Merge Checks |
| Checks by id → Session → Shift → units by id | `preparation/cancel.go` `lockCancellationScope` | Zero Checks when only Remakes are cancelled |
| Shift → Session → draft → Checks | `checkout_recovery.go` `lockAwaitingSubmission`, `lockAbandonableSession`; `round_withdrawal.go` `lockUnsentRound` | The inverse order ADR-031 accepts |
| Shift → both Sessions by id → drafts → Checks | `session_merge.go` `lockSessionMerge` | ADR-071 |
| Session and draft → items → Check → Shift | `commit.go` `commitOrderDraftCore` | Shift only when the Check settles at zero |

### 3.6 Where the copies behave differently

| Difference | Verdict |
|---|---|
| **Withdraw Round never verifies the stored charge first.** `lockUnsentRound` does not load the Session, unlike `lockAwaitingSubmission`. On an unlocked Check, `Recalculate` then overwrites a wrong charge. Reproduced with a throwaway test: a Check drifted by +1.000đ returned 200 and was silently rewritten. | **Latent bug.** Every other command refuses with a logged 500. Fixed here. |
| Cancellation's mismatch is not logged and omits the Check id, though its own comment calls it a defect. | **Latent bug**, diagnostics only. Fixed here. |
| Sales checks that a Void's amount equals its Payment's; Preparation's SQL just ignores voided Payments. | **Latent gap.** No command writes a partial Void. The ledger applies the stricter rule. |
| `storeCharge` has no bounds check. | **Latent gap**, caught by a database constraint. Fixed here. |
| `settleIfCovered` does not test that the Check is OPEN. | Harmless: its callers guarantee it. The ledger tests it. |
| Comp and Cancellation write an unlocked charge twice. | Harmless redundancy. Removed. |
| Commit locks the Shift only when the Check is free. | **Deliberate.** An order may be committed with no open Shift unless it settles. Kept. |
| Cancellation reports charge before and after per unit, in request order, and settles once at the end. | **Deliberate.** Kept. |
| Withdrawal recalculates once per Check, Cancellation once per unit. | Same final result: the adjustments are at menu price while unlocked, and only the last recalculation remains. The ledger recalculates per correction. |
| Withdrawals write no `CHECK_CHARGE_ADJUSTED`. | **Deliberate.** `ROUND_WITHDRAWN` and `AWAITING_SUBMISSION_CANCELLED` carry the adjustment ids. Kept. |
| Session merge of locked Checks never tries to settle. | Unreachable: the merge refuses open Checks with valid Payments, and an OPEN Check always has a balance. The ledger is asked either way. |
| Payment, Commit, Split and Merge Checks stamp Go's clock; the rest stamp the database clock. | Not a money rule. Kept: the caller passes the time. |

## 4. Interface

This compiled, passed its tests against PostgreSQL and was lint-clean as a prototype. The plan contains the full source. The callers have not been migrated in a prototype.

```go
package checkledger

const (
	StateOpen, StateSettled                          = "OPEN", "SETTLED"
	KindCancellation, KindComp, KindWithdrawal       = "CANCELLATION", "COMP", "WITHDRAWAL"
	ScopeLiveCheck, ScopePostSale                    = "LIVE_CHECK", "POST_SALE"
	EventSettled                                     = "CHECK_SETTLED"
)

var (
	ErrInvariant        error // stored facts are impossible, or disagree with the stored charge: a 500
	ErrDiscountsLocked  error // a locked Check cannot be rearranged
	ErrAlreadyCorrected error // the unit already carries this kind of adjustment
)

// The equation. Pure; the projection uses it too.
type Terms struct{ BaseChargeVND, DiscountVND, LiveAdjustmentVND,
	OriginalPaymentVND, VoidedPaymentVND, CompletedRefundVND int64 }
type Financials struct{ DiscountVND, ChargeVND, ValidPaymentVND,
	EffectiveReceivedVND, BalanceVND, PendingRefundVND int64 }
func Compute(Terms) (Financials, error)
func (Financials) Covered() bool

// Who acts, in which open Shift, and when.
type Evidence struct{ StaffID, AccessSessionID, ShiftID uuid.UUID; At time.Time }

// One locked Check, for the length of one command.
func Open(ctx, q, checkID) (*Check, error)
func (*Check) ID() uuid.UUID
func (*Check) Financials() Financials
func (*Check) DiscountsLocked() bool
func (*Check) Covered() bool          // SettleIfCovered would settle it

// Charges added.
func (*Check) AddLines(ctx, allocationIDs) error

// Charges removed.
type WastedUnit struct{ UnitID, WasteID, AllocationID uuid.UUID }
type Adjustment struct{ ID uuid.UUID; AmountVND, ChargeBeforeVND, ChargeAfterVND int64 }
func (*Check) CancelUnit(ctx, unitID, allocationID, Evidence) (Adjustment, error)
func (*Check) CompUnit(ctx, WastedUnit, Evidence) (Adjustment, error)
func (*Check) Withdraw(ctx, allocationID, Evidence) (Adjustment, error)
func CompSoldUnit(ctx, q, saleID, WastedUnit, Evidence) (Adjustment, error)

// Money received or voided. The caller inserts the row first.
func (*Check) PaymentRecorded(ctx, paymentID, at) error
func (*Check) PaymentVoided(ctx) (reopened bool, err error)

// Allocations moved between Checks. The caller moves them.
func (*Check) Unprice(ctx) error
func (*Check) TakeDiscounts(ctx, from *Check, at) error
func (*Check) Reprice(ctx) error

// The consequence.
func (*Check) SettleIfCovered(ctx, Evidence) error
```

### 4.1 Invariants

1. **The caller holds the Check's row lock**, taken by an earlier statement. Under READ COMMITTED the ledger's reads then see everything committed before the lock was granted.
2. **`Open` verifies the stored charge** against the facts. It logs a mismatch with the Check id and returns `ErrInvariant`. It also refuses a Check that is neither OPEN nor SETTLED. No command can build on a drifted charge.
3. **The charge is always derived, never stepped.** After every change the ledger re-reads the facts in one statement (`GetCheckLedger`), applies `Compute`, and stores the result. The "subtract when locked" branch disappears. The result is the same: the adjustment just inserted is one of the terms.
4. **Discounts are replaced only while unlocked.** Once locked, their rows never change; a correction records its share in `discount_releases`.
5. **`PaymentRecorded` locks discounts and never recalculates them.** A Void never unlocks them.
6. **Settlement happens only in `SettleIfCovered`**, only for an OPEN Check with no balance, and always with its audit. The caller chooses when, once, after its last change. A batch therefore never settles halfway.
7. **A correction must match its Check.** An allocation of another Check is `ErrInvariant`.
8. `SettleIfCovered` refuses a Check that was unpriced and not repriced.

### 4.2 What callers may no longer do

- Write `checks.charge_vnd`, the four settlement columns, `discounts_locked_at`, `check_discounts`, `check_discount_allocations`, `charge_adjustments` or `discount_releases`.
- Write a `CHECK_SETTLED` event.
- Decide whether to recalculate or subtract, or read the lock to do so.
- Compute a balance from stored amounts.

A test enforces the writes by failing on any call to the owning queries outside the package, and on any slice import inside it.

Four Check writes stay in Sales because they are structure, not pricing: inserting a Check (charge 0), `MarkCheckMerged` (which zeroes the absorbed charge), marking a Check ABANDONED, and `TakeEarliestDiscountEvaluatedAt`. Moving allocations and repointing live adjustments during a merge stays there too.

### 4.3 What each command does

| Command | Through the ledger | Stays in the slice |
|---|---|---|
| Pay Cash, Pay Manual QR | `Open`, compare the balance, insert Payment, `PaymentRecorded`, `SettleIfCovered` | Payment row, payment audit |
| Void Payment | `Open`, insert Void, `PaymentVoided` | Void row, both Void audits |
| Record, Confirm Refund | `Open(...).Financials().PendingRefundVND` | Everything else |
| Comp Waste, live | `Open`, `CompUnit`, `SettleIfCovered` | Sales Comp fact, `CHECK_CHARGE_ADJUSTED`, `SALES_COMP_RECORDED` |
| Comp Waste, closed sale | `CompSoldUnit` | same |
| Cancel Awaiting Submission, Withdraw Round | `Open` each Check, `Withdraw` each allocation, `SettleIfCovered` each Check | Draft state, recovery audit |
| Cancel/Change Units | `Open` each Check, `CancelUnit` in request order, `SettleIfCovered` each Check | **The Cancellation:** command, unit state, transition, fact, alert, all its audits |
| Commit, Accept Guest Round | `Open`, `AddLines`; if `Covered`, lock the Shift, `SettleIfCovered` | Draft, snapshots, allocations |
| Split, Merge Checks | `Open`, `Unprice`, move, `Reprice`, `SettleIfCovered` | Refusals, allocation plan, MERGED state |
| Merge Service Sessions | The same; if any Check is locked, `TakeDiscounts` instead of `Unprice` | Sessions, tables, orders |

### 4.4 Errors

- `sales.ErrChargeInvariantViolated` and `preparation.ErrChargeInvariantViolated` become aliases of `checkledger.ErrInvariant`, as `ErrRequestConflict` already aliases `command.ErrRequestConflict`. All stay unmapped, so they remain 500.
- The open-tabs list leaves out a Session that fails with `ErrChargeInvariantViolated` but fails whole on `ErrFinancialInvariantViolated`. The projection therefore wraps a `Compute` failure as `ErrFinancialInvariantViolated` without exposing `ErrInvariant`, which keeps both behaviours.
- `ErrAlreadyCorrected` maps to `ErrWasteAlreadyComped` in Sales and `ErrChargeAdjustmentConflict` in Preparation, as the database constraint does today.

### 4.5 Cost

One `GetCheckLedger` statement replaces three to five reads. Two paths do more work: each cancelled unit on a locked Check now costs a read and a charge write, and a withdrawal on an unlocked Check recalculates per allocation instead of once. Both are bounded by one draft or one batch, and Cancellation already recalculated per unit when unlocked.

## 5. Lock order

The ledger takes no lock, so it cannot change an order. This is the main reason it asks for a locked Check instead of locking one: a ledger that locked would put Check first in commands where ADR-031 requires it last.

| Command | Order, unchanged |
|---|---|
| Payment | Check → Session → Shift |
| Void Payment | Check → Session → Shift → Payment |
| Record Refund | Check → Session → Shift → Payments, Charge Adjustments |
| Confirm Refund | Check → Session → Shift → Refund |
| Comp Waste | Check → Session → Shift → Waste, unit |
| Split, Merge Checks | Checks by id → Session → Shift |
| Cancel/Change Units | Checks by id → Session → Shift → units by id |
| Cancel Awaiting Submission, Withdraw Round | Shift → Session → draft → Checks |
| Merge Service Sessions | Shift → Sessions by id → drafts → Checks |
| Commit | Session, draft → items → Check → Shift, only if it settles |
| Accept Guest Round | Shift → Session, draft → Check |

`Evidence.ShiftID` must name a Shift the caller has locked. `SettleIfCovered` refuses an empty one, so a forgotten Shift lock fails instead of storing incomplete evidence.

The five single-Check sequences in Sales share one unexported helper, `lockCheckSessionShift`. It returns the locked rows and each caller keeps its own preconditions and errors. It stays in Sales because the ledger knows nothing of Sessions. Preparation keeps `lockCancellationScope`: it locks several Checks, then units, and must work with no Check at all.

One detail changes for Comp. It now locks the Session of the *locked* Check rather than the one resolved before the lock. They differ only if a Session merge commits in between, and `revalidateCompSource` refuses that case as before.

## 6. One `CHECK_SETTLED` shape

```json
{
  "check_id": "…",
  "sales_shift_id": "…",
  "charge_before_vnd": 162000,
  "charge_after_vnd": 90000,
  "payment_id": "…",
  "charge_adjustment_ids": ["…"]
}
```

- `charge_before_vnd` is the stored charge when the command opened the Check; `charge_after_vnd` is the charge it settled at. For a Payment they are equal.
- `payment_id` is present only when a Payment settled the Check, `charge_adjustment_ids` only when corrections did. Neither means a Commit or a restructuring.

Readers checked:

| Reader | Needs | Result |
|---|---|---|
| `audit_event_service_session` trigger function (migration 000025) | `check_id`, to link the event to its Session | Kept |
| `internal/audit` list | Nothing: returns `details` as stored | Works |
| Web history, `apps/web/src/features/history/lib/audit-details.ts` | Nothing: renders every key generically | Works; needs labels for three keys |
| Reports and Shift SQL | Do not read this event | Unaffected |
| Tests | `charge_before_vnd`, `charge_after_vnd` for Cancellation and Comp | Same names and values |

The shape is the union of the four, with one rename: Comp's `charge_adjustment_id` becomes the list form, because a Cancellation or withdrawal can settle a Check with several. Events already stored keep their old keys and still render.

Order within each command is unchanged: Cancellation writes settlements before its unit audits; Comp writes `CHECK_CHARGE_ADJUSTED`, `CHECK_SETTLED`, `SALES_COMP_RECORDED`.

## 7. Draft ADR-093

The implementer appends this to `spec/decisions.md`, and adds "Amended by ADR-093" to the Status line of ADR-040.

> ## ADR-093: One Check ledger leaf owns every write to what a Check owes
>
> * **Decision Date:** 2026-12-27
> * **Status:** Accepted
> * **Context:** The Check equation, the settlement write, the `CHECK_SETTLED` audit, and the choice between recalculating and keeping discounts were repeated across Sales and Preparation. ADR-040 let Preparation write the live Charge Adjustment and Check charge itself, which required its own copy of the equation because slices do not import each other (ADR-024). The copies drifted: Withdraw Round rewrote a drifted charge without reporting it, while every other command refused. ADR-092 had already shown that a leaf both slices import can own shared money writes.
> * **Decision:**
> * `internal/checkledger` is a leaf that imports only `internal/discount` and the sqlc adapter. It is the only code that writes a live Check's charge, discounts, discount lock, Charge Adjustments, discount releases and settlement, and the only writer of `CHECK_SETTLED`. It holds the only Go implementation of the Check equation. Sales still inserts Checks and marks them MERGED or ABANDONED.
> * This amends ADR-040. Preparation still owns the Cancellation: the command, state transition, fact, alert and their audits. It no longer writes the Charge Adjustment or Check charge itself; it asks the ledger to cancel a unit, in the same transaction. ADR-040's refusal of an event or orchestration package stands, because the ledger starts no transaction, takes no lock and calls no slice.
> * This narrows ADR-092. `internal/discount` keeps the calculation and its loaders; the code that writes discount rows and releases moves to the ledger. The rules for evaluating, locking and releasing discounts do not change.
> * Commands state intent (add lines, cancel, comp or withdraw, payment recorded or voided, rearrange) and call `SettleIfCovered` once, after their last change. The stored charge is always derived again from its facts, never stepped.
> * `Open` verifies the stored charge before any change. A mismatch is a defect: it is logged with the Check id and fails the command.
> * The caller locks the Check first and passes the open Shift it holds. The lock orders of ADR-030, ADR-031, ADR-066 and ADR-071 are therefore unchanged.
> * `CHECK_SETTLED` has one shape: `check_id`, `sales_shift_id`, `charge_before_vnd`, `charge_after_vnd`, and when they apply `payment_id` and `charge_adjustment_ids`.
> * **Rejected:**
>   * *Growing `internal/discount` in place:* its importers include `promotions` and the draft estimate, which need the calculation and must not see payments or settlement.
>   * *A ledger that takes the locks:* it would put Check first in commands that must lock it last.
>   * *Settling automatically after each change:* a batch Cancellation would settle halfway, and Commit would need a Shift it does not require.
>   * *One generic "remove charge" call with a kind field:* it allows combinations that mean nothing, such as a withdrawal with a Waste.
> * **Consequences:** A new charge-changing command cannot settle without evidence and an audit, or skip the drift check. Withdraw Round now refuses a drifted Check. A test fails if another package calls the owning queries. Each cancelled unit on a locked Check costs one more read and write.

## 8. Changes users could notice

Everything else must behave identically.

1. **History, expanded details of "Tất toán hóa đơn".** Settlements by Payment, Commit, Split and merges gain the charge before and after. Cancellations and withdrawals gain adjustment ids. Comp's adjustment id becomes a one-item list. New labels: "Tiền hóa đơn trước", "Tiền hóa đơn sau", "Mã điều chỉnh". The first two also replace "Charge before" and "Charge after" on events that already carry them.
2. **Withdraw Round on a Check whose stored charge is wrong** fails with a 500 instead of quietly correcting it. This needs corrupt data.
3. **Split or Merge Checks on a Check that is both wrong and discount-locked** without a Payment row returns 500 instead of 409 `CHECK_HAS_PAYMENT`. This also needs corrupt data.

No question for the cafe owner came up: no money rule changes.

## 9. Tests

**Equation, no database.** The existing `ComputeCheckFinancials` table tests move to `checkledger`. They cover the cases of Preparation's `TestCancelChargeArithmetic`, which is deleted.

**Ledger, PostgreSQL.** Each case drives the module's interface and then reads the stored rows.

| Case | Unlocked | Locked |
|---|---|---|
| Add lines | Every line is judged again | Only the new line; earlier rows unchanged |
| Cancel, Comp, Withdraw | Menu price adjusted, rest discounted again, no releases | Net price adjusted, releases recorded, rows unchanged |
| Charge can rise when a bill falls below a minimum | Yes | Not applicable |
| Three units sharing 10.000đ | Not applicable | Releases 3.333, 3.333, 3.334 |
| Rearrange | Both Checks priced again | `Unprice` refuses; `TakeDiscounts` moves rows unchanged |

Also: `Open` refuses drift, a MERGED Check and a partial Void; the same unit twice; an allocation of another Check; settlement evidence and exact audit payload by Payment and by correction; no settlement while 1đ is owed; a free Check needs a Shift; a Void reopens and keeps the lock.

**Slices.** Existing Sales and Preparation tests pin behaviour and should pass unedited, except where they call a removed function. One regression test is new: Withdraw Round refuses a drifted Check and leaves its charge alone. The concurrency tests (`TestCorrectionRaces`, `TestCancelRaces`, `TestConcurrentPayments*`, `TestSessionMergeAgainstConcurrent*` and the rest) guard the lock orders.

**Ownership.** One test scans the source for owning queries called outside the package and slice imports inside it.
