# Architecture Decision Records (ADR) - POS Cafe Backend

This document records architectural and technical design decisions made during the migration from TypeScript to Golang.

---

## ADR-001: Multi-Role Model for Staff (`staff_operational_roles`)

* **Decision Date:** 2026-09-09
* **Status:** Accepted
* **Context:** The legacy system allowed an employee to hold multiple roles simultaneously (e.g., `MANAGER` concurrently acting as `CASHIER`, or `CASHIER` concurrently acting as `BARISTA`).
* **Decision:** Retain the multi-role model using the relation table `staff_operational_roles(staff_identity_id, role)`.
* **Consequences:** 100% backward-compatible with the React frontend and existing POS business authorization logic.

---

## ADR-002: PIN Hashing Algorithm with `bcrypt`

* **Decision Date:** 2026-09-09
* **Status:** Accepted
* **Context:** The legacy system used `argon2id` from a Node.js library. An optimal solution was required for the Go backend.
* **Decision:** Use the standard `golang.org/x/crypto/bcrypt` package with default/standard cost to hash and verify staff PINs (4–8 digits).
* **Consequences:** Optimizes performance and memory footprint on low-spec POS hardware (Celeron processors, 2–4GB RAM).

---

## ADR-003: Hybrid Token Authentication Mechanism (Bearer Header + Cookie)

* **Decision Date:** 2026-09-09
* **Status:** Accepted
* **Context:** Must flexibly accommodate Web SPA clients, Desktop Terminals, and embedded hardware applications.
* **Decision:** Support a hybrid mechanism:
* Upon successful login/unlock, the API returns `token` in the JSON response body and simultaneously sets an HTTP-only cookie.
* The `RequireAuth` middleware prioritizes reading the token from the `Authorization: Bearer <token>` header, falling back to the `staff_session_token` cookie if absent.


* **Consequences:** Maximum flexibility across all client types; straightforward testing via Postman/curl and Swagger UI.

---

## ADR-004: Explicit Column Size Constraints (`VARCHAR(n)`)

* **Decision Date:** 2026-09-09
* **Status:** Accepted
* **Context:** Although PostgreSQL stores `TEXT` and `VARCHAR` with equivalent RAM/disk efficiency, leaving column lengths unbounded at the database layer exposes the system to data bloat if clients submit oversized payloads.
* **Decision:** Enforce explicit length constraints across tables:
* `display_name`: `VARCHAR(120)`
* `login_code`: `VARCHAR(24)`
* `pin_hash`: `VARCHAR(72)` (fits bcrypt's 60-character output comfortably)
* `token_hash`: `VARCHAR(64)` (SHA-256 hex string)
* `role`, `state`, `active_workspace`: `VARCHAR(20)`


* **Consequences:** Reinforces data integrity directly at the database tier.

---

## ADR-005: Consolidation of Idempotency Tables into a Single Table (`idempotency_keys`)

* **Decision Date:** 2026-09-09
* **Status:** Accepted
* **Context:** The legacy TypeScript codebase provisioned a dedicated table per use case (`staff_identity_creation_requests`, `staff_identity_enabled_state_requests`, `staff_identity_role_replacement_requests`, `staff_identity_pin_reset_requests`), leading to the schema bloat anti-pattern and wasted resources.
* **Decision:**
* Replace all four legacy tables with a **single unified table** following standard Stripe / IETF patterns:
```sql
CREATE TABLE idempotency_keys (
    key UUID NOT NULL,                       -- request_id from frontend
    actor_id UUID,                           -- acting staff identity ID
    action VARCHAR(50) NOT NULL,             -- 'staff.create', 'staff.set_enabled', etc.
    request_hash VARCHAR(64) NOT NULL,       -- SHA-256 payload hash for mutation detection
    response_code INT NOT NULL,              -- HTTP status code (200, 201...)
    response_body JSONB NOT NULL,            -- Cached JSON payload to replay on retries
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (actor_id, key)
);

```


* Reuse this table across all future slices such as `shift`, `sales`, and `payments` without adding extra tables.


* **Consequences:**
* Highly concise database schema that eliminates redundant boilerplate.
* Enables instant response replaying during network instability or terminal double-clicks.
* Simplifies cleanup automation via a scheduled cron job (purging records older than 24 hours).

---

## ADR-006: Provision sớm schema Sales cho Phase 3 (`service_sessions`, `table_assignments`)
- **Ngày quyết định:** 2026-09-12
- **Trạng thái:** Accepted
- **Bối cảnh:** Theo `CONTEXT.md`, một Bàn "may be associated with one or more active Service Sessions". Read `overview` canonical của Tables phải trả về các Service Session đang chiếm bàn, tức là phụ thuộc vào `table_assignments` và `service_sessions` — hai bảng thuộc quyền sở hữu nghiệp vụ của `internal/sales` (Phase 5). Nếu chờ Phase 5, Phase 3 sẽ ship một contract API thiếu field và phải breaking change về sau.
- **Quyết định:**
  - Migration `000006` của Phase 3 tạo luôn `service_sessions` và `table_assignments`, kèm `COMMENT ON TABLE` ghi rõ quyền sở hữu thuộc `internal/sales` (Phase 5).
  - `service_sessions` lược bỏ **duy nhất** cột `sales_shift_id` vì `sales_shifts` là bảng của Phase 4. Phase 5 bổ sung bằng `ALTER TABLE service_sessions ADD COLUMN sales_shift_id UUID NOT NULL REFERENCES sales_shifts(id)`.
  - `internal/tables` **không** import `internal/sales`. Nó đọc occupancy qua query sqlc của riêng nó (`ListCurrentTableOccupants`), đúng nguyên tắc "dùng queries hoặc interface, đừng import struct" của `docs/history/MIGRATE_PLAN.md` §4.1.
  - Phase 3 chỉ **đọc** hai bảng này, không ghi qua API. Test integration seed trực tiếp bằng SQL.
- **Hệ quả:**
  - Contract công khai của Tables hoàn chỉnh và ổn định ngay từ Phase 3; frontend không phải chịu breaking change khi Phase 5 lên.
  - Đổi lại, Phase 5 phải thực hiện đúng một thao tác `ALTER TABLE` bổ sung thay vì `CREATE TABLE`.

---

## ADR-007: Reaffirming the Shared `idempotency_keys` Table

* **Decision Date:** 2026-09-12
* **Status:** Accepted
* **Context:** ADR-005 mandated that all slices share a single `idempotency_keys` table. However, Phase 2 (Catalog) created a dedicated `catalog_mutation_requests` table, contradicting this decision and reintroducing the exact schema bloat anti-pattern that ADR-005 aimed to eliminate.
* **Decision:**
* Starting from Phase 3 onwards, all slices must write idempotency records to the shared `idempotency_keys` table, using fully qualified action names for the `action` column (e.g., `tables.create_table`, `tables.rename_table`, `tables.set_table_availability`).
* `catalog_mutation_requests` is acknowledged as a **historical exception**, not a precedent. Catalog will not be retrofitted during Phase 3; any cleanup will be handled as a separate task.
* Each slice continues to own its respective executor. Sharing the **database table** does not imply sharing the **helper logic**: `internal/tables` must not import idempotency helpers from `internal/auth`.


* **Consequences:**
* Prevents schema bloat by avoiding a new table for every slice.
* Preserves vertical slice boundaries at the code layer while consolidating the storage layer.

---

## ADR-008: Partial Expected Cash in Phase 4

* **Decision Date:** 2026-09-13
* **Status:** Accepted
* **Context:** The canonical Expected Cash formula is Opening Float plus Cash Payments and Pay Ins, less Cash Refunds and Pay Outs. The Cash Payment and Cash Refund terms read the `payments` table, which references `checks`, which in turn references `service_sessions` and order drafts — the whole chain is owned by Phase 5. Provisioning it in Phase 4 would replicate the most intricate constraint set in the system a phase early, for a figure Phase 4 cannot yet produce anyway.
* **Decision:**
* Phase 4 computes `expected_cash_vnd` as Opening Float plus Pay Ins less Pay Outs, on read, never stored.
* The API field ships in its final name and shape from Phase 4, so the response contract does not change when the formula completes.
* Phase 5 adds the Cash Payment and Cash Refund terms to the single `SumCashMovements`-adjacent computation in `internal/shift/current.go`.
* The Swagger description and the design spec both state that the figure is incomplete until Phase 5.
* **Consequences:**
* The public Shift API contract is complete and stable from Phase 4 onward.
* Until Phase 5 lands, `expected_cash_vnd` reflects fund movements only and must not be presented to staff as a reconciliation figure.
* The guard on the total is symmetric, because sustained Pay Outs can legitimately drive the partial figure negative.
* **Superseded in part by ADR-020** for the Cash Refund term.

---

## ADR-009: `auth.VerifyManagerApproval` as a Shared Second-Party Approval Primitive

* **Decision Date:** 2026-09-13
* **Status:** Accepted
* **Context:** Recording a Cash Movement requires approval by a second identity holding the Manager role, who authenticates inline with a login code and PIN. This differs from the Catalog pattern, which re-verifies the actor's own PIN. Phase 5 requires the identical mechanism for Refund, Payment Void, and Comp.
* **Decision:**
* The verification lives in `internal/auth` as `VerifyManagerApproval`, and slices supply only the capability the approver must hold.
* It locks the approver row with `FOR UPDATE`, runs PIN verification against a dummy hash when no identity matches so response timing reveals nothing, and reports one of four denial reasons.
* Callers collapse every denial reason to one client-visible code. The specific reason reaches the server log and the denial audit event only.
* **Consequences:**
* Security-critical verification is implemented and tested once rather than copied into each slice that needs it.
* This is a deliberate exception to the general rule that slices do not share helpers. It does not extend to idempotency helpers, which ADR-007 keeps slice-local.

---

## ADR-010: Decomposition of Phase 5 into Four Sub-Phases

* **Decision Date:** 2026-09-13
* **Status:** Accepted
* **Context:** The canonical Sales module is roughly 16,000 lines exposing eighteen commands, five reads, and seventy-eight error codes, against three operations in Phase 4. A single Phase 5 specification would be unreviewable and a single implementation plan unexecutable.
* **Decision:**
* Phase 5 ships as 5A (Service Session and Order Draft), 5B (Commit, Checks, Charge Allocations), 5C (Payments, Check restructuring, settlement), and 5D (Submit, Orders, Preparation Units, closure), each with its own spec, plan, and suite, in that fixed order.
* **Consequences:**
* Each sub-phase is reviewable and independently testable; the cost is four spec-and-plan cycles instead of one, and a public contract that ships with fields no sub-phase before its owner can fill.

---

## ADR-011: Service Number Allocation Scoped to a Sales Shift

* **Decision Date:** 2026-09-13
* **Status:** Accepted
* **Context:** The canonical implementation derives the number from six hexadecimal characters of the Session UUID against a permanently global unique index with a five-attempt retry, so collision probability grows with all Sessions ever recorded and ends in an unrecoverable `SERVICE_NUMBER_UNAVAILABLE` in the system's most frequent operation. `CONTEXT.md` defines the Service Number as an operational label, which needs to be unambiguous among Sessions currently being served, not unique for all time.
* **Decision:**
* Allocate `S%05d` sequentially within the Sales Shift, serialized by transaction-scoped advisory lock, with a `(sales_shift_id, service_number)` unique index as a safety net and a dedicated `sequence` column as the authoritative ordinal; the six-character check constraint is unchanged and `SERVICE_NUMBER_UNAVAILABLE` is not migrated.
* **Consequences:**
* No exhaustion mode, no retry loop, and a label staff can read aloud; the number is no longer globally unique, so any future cross-Shift reference must carry the Shift id alongside it.

---

## ADR-012: Sales Resolves Catalog Through Its Own SQL

* **Decision Date:** 2026-09-13
* **Status:** Accepted. Amended by ADR-096
* **Context:** Draft item validation needs each Menu Item's effective Modifier Groups, which `internal/catalog` already computes in the exported pure function `EffectiveGroupIDs`; `docs/history/MIGRATE_PLAN.md` §4.1 forbids importing another slice, and ADR-006 established reading another slice's tables through one's own sqlc query.
* **Decision:**
* `internal/sales` expresses the resolution once, in SQL, in `sql/queries/sales.sql`, rather than importing the function or reimplementing it in Go; an integration test importing both packages pins the SQL result to `catalog.EffectiveGroupIDs` over shared fixtures including the inherited-and-excluded and excluded-and-direct cases.
* **Consequences:**
* Slice boundaries hold at the code layer and the duplication is one function against one query with a mechanical consistency check, rather than two hand-maintained Go copies.

---

## ADR-013: Monetary bounds follow `int64`, not the canonical JavaScript ceiling

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** The canonical `MAX_CHECK_CHARGE_VND` is `Number.MAX_SAFE_INTEGER`, and `check-totals.ts` guards every accumulation against it, because JavaScript numbers lose integer precision beyond that point. Go stores VND in `int64` against `BIGINT` columns and has no such limit; the constant is a foreign artifact, as 5A already found when it replaced the derived `MAX_DRAFT_QUANTITY` with a plain 9,999.
* **Decision:**
* `unit_price_vnd`, `total_vnd`, and `charge_vnd` are `BIGINT` constrained only to be positive (non-negative for a Check's charge); Go keeps explicit positivity and overflow guards, raising `LINE_TOTAL_OUT_OF_RANGE` and `CHECK_CHARGE_OUT_OF_RANGE`, because Go's arithmetic wraps silently rather than failing.
* No business ceiling is imposed on a Check's total.
* **Consequences:**
* No arbitrary limit propagates into a domain that does not need one, and the guards that remain exist for a reason that is true in Go.

---

## ADR-014: The `checks` state domain ships complete in 5B; settlement columns do not

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** 5B writes only `OPEN` Checks, but its Check-target query filters on `state = 'OPEN'`, and 5C introduces `SETTLED` and `MERGED` along with the columns evidencing them.
* **Decision:**
* Migration `000009` declares `CHECK (state IN ('OPEN', 'SETTLED', 'MERGED'))` from the start, while `settled_at`, `settled_by_staff_identity_id`, `settled_during_sales_shift_id`, `settled_staff_access_session_id`, `merged_into_check_id`, and the composite constraint tying them to the state are added by 5C.
* This follows 5A's treatment of the `COMMITTED` value in the `order_drafts` domain.
* **Consequences:**
* The state filter is meaningful rather than vacuous from 5B, and 5C adds columns without rewriting a constraint; the cost is that two state values are unreachable until 5C, which 5B's suite asserts explicitly.

---

## ADR-015: Commit locks Catalog rows `FOR SHARE`

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** The canonical Commit locks `menu_items`, `menu_item_sizes`, and `modifier_options` `FOR UPDATE` to prevent retirement or an availability change between validation and write. Under `FOR UPDATE`, two cashiers committing orders that share one popular item serialize against each other on the system's busiest path, for no correctness gain — Commit only reads those rows.
* **Decision:**
* Commit takes `FOR SHARE` on Catalog rows, in sorted id order, after the Sales rows.
* `internal/catalog`'s mutations take `FOR UPDATE` and are therefore still blocked for the duration of a Commit.
* 5A's single-row `FOR UPDATE` in the add-draft-item path is left unchanged rather than churned.
* **Consequences:**
* Concurrent Commits sharing menu items proceed in parallel while retirement and availability changes remain excluded; the Sales-before-Catalog lock order of 5A §10 is preserved, so no deadlock cycle is introduced.

---

## ADR-016: One Check lock protocol for every 5C command

* **Decision Date:** 2026-09-14
* **Status:** Accepted; **superseded in part by ADR-030** for the Session-lock clause.
* **Context:** The canonical source locks `checks`, `service_sessions`, and `sales_shifts` all `FOR UPDATE` in the Payment path, but only `FOR UPDATE OF checks` in the restructuring path, with a source comment noting that locking parent rows there "can create a reverse dependency when Payment already owns one of the affected Check rows" — a deadlock hazard documented rather than removed.
* **Decision:**
* All four 5C commands lock `checks` `FOR UPDATE` in ascending id order, and `service_sessions` and `sales_shifts` `FOR SHARE`.
* `FOR SHARE` matches what the commands do, which is read parent state to evaluate a precondition.
* **Consequences:**
* No deadlock cycle exists among the 5C commands or against 5A and 5B; two cashiers paying different Checks of one Session proceed in parallel; Session and Shift closure, which take `FOR UPDATE`, remain excluded for the duration of each transaction.

---

## ADR-017: Settlement is a consequence of Payment, evaluated as a zero balance

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** The canonical `evaluateCheckSettlement` takes three inputs — `balanceVnd`, `hasPendingRefund`, `hasCustomerExcess` — of which the latter two are supplied as compile-time `false` constants from a `NO_RECORDED_CHECK_CORRECTIONS` object, because Refund does not exist yet.
* **Decision:**
* 5C has no settlement command and no settlement route; a Payment that brings the balance to zero settles the Check in the same transaction, writing all four evidence columns and a separate `CHECK_SETTLED` audit event.
* The condition is written as `balance == 0`.
* **Consequences:**
* A fully paid but unsettled Check cannot exist, guarded by the database constraint and the read invariant from both sides; Refund, when it arrives, brings its own readiness definition rather than inheriting a pre-built extension point nobody has designed against.

---

## ADR-018: Sales error codes are keyed by condition, not by operation

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** The canonical source declares twenty-seven codes across Payments, Split, and Merge, of which six pairs differ only by an operation prefix for an identical condition (`SALES_SHIFT_NOT_OPEN_FOR_SPLIT` against `MERGE_SALES_SHIFT_NOT_OPEN`, both describing what 5A already calls `OPEN_SALES_SHIFT_REQUIRED`), and three more describe field-shape violations that 5A's conventions treat as request validation.
* **Decision:**
* 5C declares thirteen new codes, one per condition, reuses 5A's and 5B's codes where the condition is the same, and demotes field-shape codes to request validation.
* `CHECK_CREATION_FAILED` is not migrated, per 5B §6.4.
* The design spec carries the complete canonical-to-5C mapping table.
* **Consequences:**
* A client handles one code per situation instead of one per situation per operation; the trace back to the canonical source stays mechanical through the mapping table; distinguishing `CHECK_NOT_FOUND` from `CHECK_NOT_OPEN` — which the canonical source collapses into one empty `WHERE` result — additionally makes the failure actionable for a cashier.

---

## ADR-019: A Payment stores its own Sales Shift and no attestation column

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** The canonical `payments` table stores `salesShiftId` even though it is reachable through `check → service_session → sales_shift`, and the Manual QR command takes a `receiptObservedInBankApp` boolean that must be `true` for the Payment to exist.
* **Decision:**
* `sales_shift_id` is stored on the Payment, because the Shift in which the money reached the cashier is an independent fact — a Session opened in one Shift can be paid in the next, and the derived path would answer the reconciliation question wrongly.
* No `receipt_observed_in_bank_app` column is created; the attestation is required in the request body and recorded in the audit event's details.
* **Consequences:**
* Expected Cash is a single-table scan over a partial index; a Payment's Shift attribution survives any later change to its Session; and the database stores no column whose value is `true` on every row.

---

## ADR-020: Expected Cash gains its Cash Payment term in 5C; the Cash Refund term is deferred to Refund

* **Decision Date:** 2026-09-14
* **Status:** Accepted
* **Context:** ADR-008 shipped `expected_cash_vnd` as Opening Float plus Pay Ins less Pay Outs, and recorded that "Phase 5 adds the Cash Payment and Cash Refund terms". 5C is the first sub-phase that creates a Cash Payment, and no sub-phase of Phase 5 creates a Refund.
* **Decision:**
* `internal/shift` adds one sqlc query summing applied amounts of `CASH` Payments for a Shift, and `ComputeExpectedCash` becomes Opening Float plus Cash Payments and Pay Ins, less Pay Outs.
* The sum is over applied amounts rather than tendered amounts, per `CONTEXT.md`.
* The Cash Refund term is deferred to whichever phase introduces Refund, and the Swagger description names Refund as the outstanding dependency rather than "Phase 5".
* `internal/shift` reads the `payments` table through its own query and does not import `internal/sales`, following ADR-012.
* **Consequences:**
* Expected Cash becomes a usable reconciliation figure for every cafe that does not issue cash refunds, which is the current operating reality; the remaining gap is named precisely instead of being attributed to a phase that will close without filling it.

---

## ADR-021: A Check command locks the Shift that is open, not the one its Session was opened in

* **Decision Date:** 2026-09-15
* **Status:** Accepted; **superseded in part by ADR-030** for the Session-lock clause.
* **Context:** ADR-019 stores a Payment's `sales_shift_id` because the Shift in which money reached the cashier is an independent fact, and a Session opened in one Shift can be paid in the next. The 5C implementation nonetheless read both that attribution and the "Shift must be open" precondition by joining `checks → service_sessions → sales_shifts`, recovering exactly the derived value ADR-019 exists to avoid. The two disagree as soon as a Session outlives its Shift.
* **Decision:**
* `LockCheckForPayment` and `LockChecksForRestructuring` no longer join `sales_shifts`. They lock the Check `FOR UPDATE` and its Session `FOR SHARE`, as ADR-016 requires.
* A separate query, `LockOpenSalesShiftForShare`, takes the Shift whose state is `OPEN` `FOR SHARE` and returns its id. `sales_shift_only_one_open_unique` makes "the open Shift" unambiguous, so the query needs no ordering.
* The Shift a Payment is attributed to, the Shift its settlement records, and the Shift precondition every Check command evaluates are all that row.
* The lock order is unchanged: `checks`, then `service_sessions`, then `sales_shifts`. The Shift lock is a second statement rather than part of the join, but no transaction takes these in a different order, so ADR-016's no-deadlock-cycle guarantee holds.
* **Consequences:**
* A Session that outlives its Shift stays payable, and its Payments are attributed to the Shift that was open when the money arrived — which is what reconciliation reads and what ADR-019 promised.
* The precondition is now "a Shift is open" rather than "the Session's Shift is open", matching §6.4's wording and removing a rejection that no cashier could act on.
* `internal/sales` no longer carries a `ShiftStateOpen` literal: whether a Shift is open is answered by reading `sales_shifts`, not by comparing a string.

---

## ADR-022: Split and Merge run the same charge invariant and preconditions as Payment

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** 5B established that a Check's stored `charge_vnd` is a denormalization of the sum over its allocations, and that a disagreement is a defect surfacing as a logged 500 rather than a business state. Payment implemented that check. Split and Merge, which also rewrite a charge, trusted the stored value instead. The three commands also evaluated the same three preconditions in two different orders, so identical bad state produced different error codes depending on which endpoint was called.
* **Decision:**
* One assertion, `assertChargeMatchesAllocations`, recomputes a Check's charge and fails on disagreement. Every command that rewrites a charge runs it before computing anything from the stored value.
* One function, `checkPreconditions`, evaluates Check state, then Session state, then Shift state, in the precedence §6.2 documents. Every command calls it, so a given state yields one code across the whole surface.
* The invariant reads one aggregate query rather than the full allocation projection, so Payment no longer loads every allocation and its modifiers to compute a single sum.
* Split and Merge plan their whole allocation redistribution in Go and apply it in a fixed number of batched statements, so the work done while both Checks are locked does not grow with the number of items moved.
* **Consequences:**
* A charge that has drifted fails the command that would have built on it, instead of being propagated into a second Check before the read path notices.
* Split and Merge each cost one extra aggregate read inside the transaction; that is the price of not trusting a denormalization, and it is bounded.
* A Check that is `SETTLED` with its Session and Shift also closed now reports `CHECK_NOT_OPEN` from every endpoint, rather than `CHECK_NOT_OPEN` from Split and `SERVICE_SESSION_ALREADY_CLOSED` from Pay Cash.

---

## ADR-023: Phase 5D borrows the Preparation Unit advance command from Phase 6

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** ADR-010 assigned Preparation Units to 5D meaning their creation at Submit, leaving every state transition to Phase 6. But closure requires every unit to be terminal, and a Completed Sale's `preparation_history` is made of those transitions, so without an advance command the closure branch would be unreachable through the API and the history would ship permanently empty.
* **Decision:**
* 5D implements the linear advance chain and nothing else of Phase 6.
* **Consequences:**
* Phase 5 closes as a genuinely deployable whole with no seeded fixtures; the cost is one command implemented one phase early, in the package that will own it anyway.

---

## ADR-024: `internal/preparation` is created in 5D

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** the advance command could live in `internal/sales`, which already carries forty-plus files and is gaining four tables in this sub-phase.
* **Decision:**
* create the package now, with the read/write boundary of §4.1.
* **Consequences:**
* Phase 6 grows into an existing package instead of extracting code out of `internal/sales`; the cost is a package holding one command, and a boundary that review must enforce because sqlc's single generated package cannot.

---

## ADR-025: `order_items` carries no commercial snapshot

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** the canonical table duplicates eight immutable columns from `committed_items` across a one-to-one foreign key.
* **Decision:**
* store the foreign key alone.
* **Consequences:**
* one source of truth and no possibility of divergence; the cost is a join on the Completed Sale and Order reads, and an intentional asymmetry with `preparation_units`, which snapshots for a read-path reason `order_items` does not have.

---

## ADR-026: Closure idempotency uses the shared executor

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** the canonical source maintains `completed_sale_closing_requests` because its idempotency helper is typed to the Service Session projection.
* **Decision:**
* the Go executor is generic over the result type, so closure uses it with `T = CompletedSaleResponse`.
* **Consequences:**
* one fewer table and one fewer replay path; closure's idempotency and audit behave identically to every other command's.

---

## ADR-027: Preparation history is a table, not a projection over `audit_events`

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** the canonical source reconstructs it by joining audit rows on a JSONB field cast to text and silently dropping unparseable rows.
* **Decision:**
* write `preparation_unit_transitions` in the same transaction as the advance, and keep the audit event alongside it.
* **Consequences:**
* a Completed Sale's immutable content rests on real foreign keys, real indexes, and a `CHECK`-enforced transition graph; the cost is one table and a deliberate, documented double write of the same moment to two records with different purposes.

---

## ADR-028: `preparation_units.state` declares all six canonical values in 5D

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** 5A guessed a partial `service_sessions.state` domain and had to correct it; 5C responded with ADR-014's complete-domain precedent.
* **Decision:**
* declare `QUEUED`, `IN_PREPARATION`, `READY`, `FULFILLED`, `CANCELLED`, `WASTED`, and write only the first four.
* **Consequences:**
* Phase 6 adds commands without a schema migration; the closure policy is written once against the complete domain.

---

## ADR-029: The pending-Refund closure check is not migrated

* **Decision Date:** 2026-09-15
* **Status:** Accepted
* **Context:** the canonical readiness function reports Checks carrying a pending Refund, but Refund is outside Phase 5 and `pending_refund_vnd` is absent from the contract by 5C's decision.
* **Decision:**
* omit the branch rather than stub it against a column that does not exist.
* **Consequences:**
* the closure policy has one fewer condition than canonical; it is restored together with Refund, and §6.4 records that the omission is deliberate.

---

## ADR-030: A Check command locks its Service Session `FOR UPDATE`

* **Decision Date:** 2026-09-15
* **Status:** Accepted; supersedes the Session-lock clause of ADR-016
* **Context:** ADR-016 weakened the canonical `FOR UPDATE` on `service_sessions` to `FOR SHARE` on the premise that the 5C commands "read parent state to evaluate a precondition". That premise is incomplete: every 5C command also rebuilds the whole Service Session read model via `LoadServiceSession` inside the same READ COMMITTED transaction, and `loadChecks` does it in several statements. A sibling Check's commit landing between those statements is observed half-applied and trips the settlement invariant, rolling back a valid Payment. Latent since 5C, and reproducible 3/3 once the integration suite shares one warm pool per package (the per-test connection handshake had been staggering the racing goroutines past the window).
* **Decision:**
* `LockCheckForPayment` locks the Check `FOR UPDATE` and its Session `FOR UPDATE` in two separate statements, Check first: SQL does not guarantee that one statement's `FOR UPDATE OF c, s` acquires the two relations' tuple locks in OF-list order, and the no-deadlock argument below depends on that order being explicit.
* `LockChecksForRestructuring` locks its Checks only and the caller takes the Session lock afterwards, so the lock order stays Check(s) then Session for every command and ADR-016's no-deadlock guarantee survives. Two Payments on one Session no longer proceed in parallel; they serialize.
* **Consequences:**
* Sibling-Check parallelism within a Session is given up deliberately. Payments on different Sessions, and every other command, are unaffected.
* **Known remaining hole, recorded rather than fixed:** the other commands that call `LoadServiceSession` (Commit, draft add/edit/remove) do not take the Session lock at all, so a concurrent Payment can still tear *their* read-model rebuild. No test exercises that pairing, and closing it belongs in its own change.

---

## ADR-031: Submit keeps its Session-then-Checks lock order, recording the Submit-Payment AB-BA window

* **Decision Date:** 2026-09-16
* **Status:** Accepted
* **Context:** Submit locks its source in the order the 5D plan mandates — the Service Session and its committed draft first, the Checks second — while ADR-030 has every 5C command lock the Check first and the Session second. A Submit racing a Payment on the same Session is therefore an AB-BA: Submit holds the Session and waits on the Check while Payment holds the Check and waits on the Session. §10's "serialize rather than deadlock" claim holds for the Check locks, which both sides take in ascending (created_at, id) order, but not for the Session lock. Before the final-fix split the window was one query round-trip wide and Task 11's `TestSubmitAgainstConcurrentPayment` ran clean over 30+ `-race` runs; splitting the Session lock from the draft lock widened it to the span of Submit's Session → Draft → Checks lock sequence — two intervening round trips — and the abort then fired twice in that test's first `-race` runs, with every later run stable (20/20 under the contract-aligned test). The exposure is real but narrow — and when PostgreSQL does abort one side with 40P01, the abort rolls the transaction back including its idempotency claim, so a client retry runs clean.
* **Decision:**
* Keep Submit's Session+Draft → Checks order. §6.1's step order and the idempotency/audit machinery all treat the locked source as the fact the mutation committed against; the window is accepted and recorded rather than reordered, and no lock retry is added.
* `TestSubmitAgainstConcurrentPayment` asserts this contract — either interleaving, any failure must be the 40P01 abort, no corruption — rather than asserting the absence of deadlock.
* The caveat lives where the window does, in the comment on `LockSubmittableDraft` in `sql/queries/sales.sql`.
* **Consequences:**
* A concurrent Payment racing a Submit on one Session can surface a single 500 (40P01) and succeed on retry; the rollback leaves no partial state and no stored result, so the retry is a first attempt, not a replay.
* The exposure stays bounded by the two-round-trip width of Submit's lock span and the empirical record — observed twice in the split's first runs, then 20/20 stable `-race` runs. If the window ever observably hurts, reordering Submit to Checks-then-Session remains open for Phase 6 as its own measured change.

---

## ADR-032: Phase 6 is decomposed

* **Decision Date:** 2026-09-16
* **Status:** Accepted
* **Context:** Preparation spans ordinary queue work, exceptional corrections, and Cancellation's unresolved Refund/Comp dependencies.
* **Decision:**
* ship 6A queue and ordinary transitions, 6B exceptional preparation workflows, and 6C cancellation with its financial dependencies.
* **Consequences:**
* ordinary operational work remains independent from correction and refund policy; Phase 6 is not complete when 6A ships.

---

## ADR-033: Submit remains the queue creation boundary

* **Decision Date:** 2026-09-16
* **Status:** Accepted
* **Context:** Phase 5D already creates Preparation Units atomically with Submit.
* **Decision:**
* do not publish or consume `order.submitted` through Watermill for queue creation.
* **Consequences:**
* a committed Submit is immediately queue-visible with no duplicate delivery path; Sales remains the sole creator while Preparation owns transitions.

---

## ADR-034: Bulk advance uses per-unit savepoints

* **Decision Date:** 2026-09-16
* **Status:** Accepted
* **Context:** stale or missing selected units are normal operational outcomes, while audit, database, and idempotency failures are not.
* **Decision:**
* verify authority and idempotency once, lock unique units in UUID order, and process each unit in a fixed package-private PostgreSQL savepoint.
* **Consequences:**
* missing and stale units become typed outcomes; infrastructure failures abort every successful unit in the outer transaction.

---

## ADR-035: Launch queue freshness uses polling

* **Decision Date:** 2026-09-16
* **Status:** Superseded by ADR-079
* **Context:** the staff-LAN client needs fresh shared queue state but no Phase 6A behavior requires server push.
* **Decision:**
* expose a side-effect-free GET with PostgreSQL `observed_at`; let Phase 7 poll and invalidate after local mutations.
* **Consequences:**
* Phase 6A adds no SSE, WebSockets, notifier seam, long-lived connections, or background fan-out.

---

## ADR-036: Phase 6B uses typed correction facts and typed transition history

* **Decision Date:** 2026-09-17
* **Status:** Accepted
* **Context:** Waste, Remake, State Correction, and Alerts are the exceptional half of preparation, and every one of them changes a unit's current state. Storing the facts as audit JSON, or reconstructing a Completed Sale's history by re-deriving states from audit payloads, would repeat the exact pattern ADR-027 rejected for the advance chain — real business content resting on unparseable, unparsed log rows.
* **Decision:**
* Waste, Remake, State Correction, and Alerts each receive an explicit append-only table (`preparation_wastes`, `preparation_remakes`, `preparation_state_corrections`, `preparation_alerts`), with CHECK-enforced reason catalogs and transition pairs.
* Every current-state change — forward advance, WASTED, one-step reverse — also writes a typed `preparation_unit_transitions` row in the same transaction, so a Completed Sale's history is read from tables and never reconstructed from audit JSON.
* **Consequences:**
* Correction history carries real foreign keys and database-enforced integrity; the cost is four tables and the deliberate, documented double write of each moment to a fact and an audit with different purposes (ADR-027's precedent extended to 6B).
* Replay and conflict detection stay on the shared `idempotency_keys` executor (ADR-026); facts are never consulted to answer an idempotency question.

---

## ADR-037: A Remake is a linked new unit and the only launch priority

* **Decision Date:** 2026-09-17
* **Status:** Accepted
* **Context:** A wasted drink must be remade without touching the customer's bill, and the bar must see the replacement ahead of ordinary FIFO work. A general rush priority — any unit boostable on request — would reintroduce the queue-jumping the FIFO lane exists to prevent and would need its own authorization policy.
* **Decision:**
* A Remake creates one linked new unit: it copies the source's immutable preparation snapshot, allocates the Order Item's next unit number under the Order Item lock, and links to the exact wasted source unit through `remake_of_preparation_unit_id`.
* REMAKE is the only priority. It is derived from the remake link rather than being a requestable field, and only active REMAKE units take the queue's priority lane.
* A Remake changes no Order Item, allocation, Check charge, Payment, Refund, or Comp, and one Waste carries at most one Remake, enforced by a database constraint.
* **Consequences:**
* Queue order stays explainable — linked remakes first, then FIFO — with no general rush priority to govern; the cost is that a barista cannot prioritize anything a Waste did not create.
* Every replacement is traceable to its wasted source forever, and the copy is the snapshot at waste time, not a re-resolution of the catalog.

---

## ADR-038: State Correction is an atomic one-step reverse command with Manager self re-authentication

* **Decision Date:** 2026-09-17
* **Status:** Accepted
* **Context:** A barista can advance a unit one step too far, and nothing can undo it. `VerifyManagerApproval` (ADR-009) exists for second-party approval of money movements, but a state correction only undoes a recorded mistake on the actor's own station — there is no second party whose approval the act needs, only certainty about who is acting.
* **Decision:**
* State Correction is one all-or-nothing command accepting 1 through 50 unique units, each moved exactly one step backward — QUEUED ← IN_PREPARATION ← READY ← FULFILLED — with no skipping and no multi-step reversal.
* The command requires the actor to hold Manager and re-authenticate with their own current PIN inside the mutation transaction, before the fingerprint is hashed and before any replay. It is self re-authentication, deliberately not ADR-009 second-party approval.
* The PIN is request-only: it never enters a fingerprint, stored result, database fact, audit, response, or log.
* **Consequences:**
* A stolen unlocked session cannot rewrite preparation history without the Manager's PIN, and PIN rotation or role revocation takes effect on the very next call — including replays — because the gate runs before the claim is consulted.
* The loser of a concurrent advance or correction re-reads the winner's committed state and the whole batch refuses; a closed Session refuses the whole batch before any unit is touched. Partial reversals cannot exist.
* **Supersedes nothing; complements ADR-009**, which remains the primitive for approving other people's financial acts.

---

## ADR-039: Alert acknowledgment controls terminal-unit queue visibility only

* **Decision Date:** 2026-09-17
* **Status:** Accepted
* **Context:** A WASTED unit is terminal the instant its Waste fact commits, so state-based queue membership would hide it before anyone has seen it; keeping terminal units visible forever would eventually bury the live queue under acknowledged history. Neither the queue's unit list nor the unit's state domain has room for a third answer.
* **Decision:**
* An unacknowledged WASTE alert retains its terminal unit on the queue, in a lane behind the live work; the acknowledgment records who saw it — identity, access session, time — and is the only act that removes the unit from the queue.
* Acknowledgment changes no unit state, transition, closure verdict, Check, Payment, or allocation; it writes its evidence and nothing else.
* Phase 6B writes only the WASTE kind; the reserved CANCELLATION and CHANGE kinds stay unwritten until 6C, without a schema migration.
* **Consequences:**
* Exceptional work can neither be silently lost nor buried by acknowledged history; alerts are the visibility mechanism, so no extra state is added to the unit.
* Closure ignores alerts entirely — a wasted unit is terminal for closure whether or not anyone acknowledged it — because the alert exists for the bar display, not for the closure policy.

---

## ADR-040: Cancellation is one cross-slice PostgreSQL consistency boundary

* **Decision Date:** 2026-09-18
* **Status:** Accepted. Amended by ADR-093
* **Context:** Cancellation changes a Preparation Unit's lifecycle and the customer's charge in one act, so splitting it across an event or a new orchestration package would leave a terminal unit and a reduced Check able to commit apart.
* **Decision:**
* Preparation owns the command, state transition, fact, and alert, and receives a narrow exception to write the live Charge Adjustment and Check charge atomically. No event or new orchestration package is introduced.
* **Consequences:**
* Cancel/Change requires `sales.operate`, not `preparation.operate`: it is initiated by Cashier work and changes customer charge; Manager also has the capability, and a Barista alone cannot cancel commercial work.
* Cancel or active Comp racing a later Submit on the same Session can reach the same narrow AB-BA window as Payment versus Submit; PostgreSQL `40P01` is an accepted retryable outcome for this pairing only (ADR-031), and rollback removes every business write and idempotency claim.
* Every successful Cancellation writes one terminal state, typed transition, typed fact, alert, and audit evidence atomically with the live Charge Adjustment; unchanged Check charge must equal base allocations less live adjustments.

---

## ADR-041: Charge reduction is append-only and has live versus post-sale scope

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Cancellation and Comp must reduce what the customer owes without editing any immutable source fact, and a correction requested after closure must not rewrite the sale the customer already received.
* **Decision:**
* Cancellation and active Comp update the denormalized live Check charge; post-sale Comp links to Completed Sale and never rewrites its snapshot.
* **Consequences:**
* Every reduction is an append-only Charge Adjustment carrying `LIVE_CHECK` or `POST_SALE` scope, its exact source allocation, and the Shift it was recorded in.
* Completed Sale loading uses a structural closure boundary, not occurrence timestamps: a correction that observes `CLOSED` either rejects (Cancellation and Payment Void) or writes an explicit `POST_SALE` adjustment and Refund carrying `completed_sale_id` (Comp and Refund), and later facts appear only in the additive `post_sale_corrections` history.

---

## ADR-042: Refund consumes two independently locked capacities

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Money leaves through the same method it arrived, so a Refund must reconcile both the corrected charge it is returning and the original receipt it is returning it through; verifying only one of them would let either side be spent twice.
* **Decision:**
* Every Refund allocates against both source Charge Adjustments and original non-voided Payments; pending Manual QR intents reserve both before money moves.
* **Consequences:**
* A Refund allocates equal positive totals against explicit source Adjustments and non-voided source Payments of one method and one Check, and a mixed-method source requires separate Refunds.
* Concurrent or pending Refunds cannot spend Adjustment or Payment refundable capacity twice, including by pending Manual QR intents.

---

## ADR-043: Refund completion is an append-only fact

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Cash moves the moment staff record it, while a Manual QR Refund is approved before the outbound transfer exists, so completion time is real business content rather than a mutable status.
* **Decision:**
* Cash intent and completion commit together; Manual QR completion is appended after outbound confirmation, with no mutable Refund state column.
* **Consequences:**
* A Cash Refund always has a completion on successful command return; a Manual QR Refund does not until confirmed, and the approved amount and allocations cannot change during confirmation.
* Manual QR Refund confirmation requires current `sales.operate` but no second approval: it attests that the approved money movement occurred rather than approving a new one.

---

## ADR-044: A Check remains settled while Refund is pending

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** A Check's state records covered customer debt; once Cancellation or Comp reduces a paid Check's charge, the overpayment is an obligation to return rather than an unpaid balance, and ADR-029 deliberately omitted that branch until Refund existed.
* **Decision:**
* Check state records covered customer debt; pending Refund is a separate obligation that blocks Service Session closure, restoring ADR-029's omitted branch without adding a Check state.
* **Consequences:**
* Service Session closure rejects pending Refund after unsettled Checks and before work/preparation failures, through the new `PENDING_REFUND_FOR_CLOSURE` condition.
* A settled Check remains settled while carrying pending Refund and remains ineligible for split or merge, and a cancellation that settles an already-settled Check writes no second settlement evidence.

---

## ADR-045: Payment Void is whole, append-only, and open-original-Shift only

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** A Payment recorded in error must leave the reconciliation trail intact, and un-doing money from a closed Shift or a closed Session needs the deferred Post-Shift Payment Correction contract rather than an under-specified command here.
* **Decision:**
* It may reopen a Check but never edits the Payment; a closed Shift requires the deferred Post-Shift Payment Correction.
* **Consequences:**
* The Void is always for the entire applied amount and the source Payment is never edited or deleted; it reopens a Check when the remaining valid coverage no longer covers its charge and clears settlement evidence atomically, and leaves a covered Check settled.
* A refunded Payment, an already-voided Payment, a closed original Shift, a merged Check, or a closed Service Session rejects; it does not automatically create a replacement Payment, and staff record one through the ordinary Cash or Manual QR command.
* Expected Cash removes the voided Cash Payment term, and received totals remove the voided Manual QR Payment term.

---

## ADR-046: Expected Cash uses valid Cash Payments less completed Cash Refunds

* **Decision Date:** 2026-09-18
* **Status:** Accepted, amended by issue #67 (the obligation fields are no longer Shift terms); clarified by ADR-095 (reading shared SQL views in `shift.sql` still satisfies it)
* **Context:** The Shift read reconciles the drawer, so it must count money that actually moved: voids reverse a receipt, pending Refunds have not moved yet, and resolved post-sale corrections change what the drawer owes without rewriting receipt history.
* **Decision:**
* Cash Payment Voids remove their source term, pending Refunds do not move money, and `internal/shift` derives all terms through its own SQL.
* **Consequences:**
* Expected Cash is Opening Float + non-voided Cash Payments − completed Cash Refunds + Pay Ins − Pay Outs; Manual QR net received is `manual_qr_payment_vnd - manual_qr_payment_void_vnd`, and completed Refunds remain separately visible rather than silently changing received history.
* `internal/shift` derives every term with its own sqlc queries and imports no Sales or Preparation package.
* Because Shift Close is not implemented, Phase 6C reports pending Refund intents and unresolved post-sale correction amounts in the current-Shift read but does not add a Shift closure route or claim to enforce its future closure policy; a later Shift Close design must consume these authoritative fields rather than inventing another calculation.
* **Amendment (2026-12-27, issue #67):** The third consequence above asked for pending Refund intents and unresolved post-sale correction amounts in the current-Shift read, for a later Shift Close to consume. The close design that followed did not consume them: ADR-049 removed every money term from the `OPEN` Shift read, and ADR-050 moved enforcement to global closure blockers. `GetShiftReconciliationTotals` now returns only the six Cash and Manual QR source terms, and `GetGlobalShiftClosureBlockers` is the only owner of outstanding obligations, with its rules unchanged. The removed Shift-scoped post-sale amount subtracted one total from another; only the blockers rule, which clamps each adjustment at zero, remains. The `pending_manual_qr_refund_vnd`, `pending_refund_vnd` and `unresolved_post_sale_adjustment_vnd` snapshot columns stay, CHECK-enforced at zero, and Shift history still reads them.


---

## ADR-047: Migration closed; pos-cafe is its own authority

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** The Go system has passed its TypeScript source. The `cafe-pos` tracker `.scratch/opening-day-pos-v0/` holds seventeen implementation tickets, of which nine are completed there; tickets 07 (Split Checks and mixed settlement) and 11 (Correct charges and Payments without mutation) remain `ready-for-agent` in TypeScript while Go delivered them as Phase 5C and Phase 6C. From ticket 12 onward no canonical implementation exists on either side. Meanwhile fifteen citations of `cafe-pos/CONTEXT.md` across the approved Phase 0-6C specifications made the binding domain authority live in a repository this project neither owns nor tracks.
* **Decision:**
* `CONTEXT.md` is copied verbatim into this repository and is the binding domain authority. The fifteen citations are rewritten to the local path.
* References to `cafe-pos/src` and `cafe-pos/.scratch` inside Phase 0-6C specifications are historical provenance and carry no live authority. They are left exactly as written; rewriting them would falsify an approved record.
* Work from Phase 07 onward is designed from `CONTEXT.md`, not ported. `ROADMAP.md` supersedes `docs/history/MIGRATE_PLAN.md`, which is frozen as the migration's historical record.
* The domain glossary is not annotated with Go deviations. Every deviation is recorded here, as this document has recorded forty-six of them.
* **Consequences:**
* Every authority citation in the repository resolves locally; the project has no documentation dependency on `cafe-pos`.
* A future session must not treat the TypeScript repository as a specification source, and must not go looking for TypeScript code to port for any remaining phase.
* The nine completed TypeScript effort directories are deliberately not imported. Their acceptance criteria name tRPC, Drizzle, and HeroUI, and the behavior that survived is already carried by the Go specifications, code, and tests. `cafe-pos` remains on disk for anyone needing the original wording.
* The six remaining implementation tickets are renumbered onto Go phases 07 through 12 under `docs/backlog/`, each retaining a `Source:` line. They are marked `ready-for-design` rather than `ready-for-agent` because no approved Go design exists for any of them.
* The nine resolved design questions from the `opening-day-pos` Wayfinder map are copied verbatim to `docs/domain-rationale/`. They are the reasoning that produced `CONTEXT.md`, they hold rules that reached no ticket's acceptance criteria, and ticket 06 is the direct design ancestor of Phases 07 through 09. They are historical reasoning, not authority: `CONTEXT.md` and this document win over them.
* Unresolved design questions that gate launch - receipt and PDF boundary, opening-day readiness, cafe fiscal identity, and the fiscal invoice path - are preserved in `docs/backlog/open-questions.md`. The fiscal invoice path is covered by no phase; if the cafe needs registered e-invoices at opening, a phase must be added.

---

## ADR-048: Authorize current capabilities inside domain transactions

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Adopted from `cafe-pos/docs/adr/0002-authorize-current-capabilities-inside-domain-transactions.md`, the one TypeScript architecture decision that survives migration. Every Go slice already implements this rule, and ADR-009 and ADR-038 record specific applications of it, but no existing record states it as the cross-cutting principle. Closing the migration without adopting it would leave the principle sourceless.
* **Decision:**
* The authenticated request context is not an authority token. Every domain command reloads the acting Staff Identity's current enabled state, roles, and capabilities inside its own transaction, before the idempotency claim and before any replay.
* Manager-only administration and Manager Approval additionally require the current `MANAGER` role and a fresh PIN bound to the exact action.
* Authorization denial returns a decision inside the transaction so its required Audit Event commits without committing an idempotency claim or business effect; the stable domain error is raised after that transaction completes.
* **Consequences:**
* `internal/auth` owns capability derivation, current-authority decisions, fresh-PIN verification, Staff Access Session policy, and security Audit Events behind a transaction-aware interface. Business slices invoke it inside their own single transaction.
* Every idempotent replay rechecks current session, enabled state, Manager role where required, capability, and current PIN. PIN values are excluded from fingerprints, persisted results, Audit Events, logs, and responses.
* Role replacement does not revoke a Staff Access Session, because the next operation reloads current authority. Disabling an identity and resetting its PIN revoke all of its sessions.
* Restated for this stack: the Echo HTTP layer authenticates transport context, validates input, and maps errors, but never becomes the sole authorization enforcement point.
* Verifying a PIN before the business transaction was rejected: identity, role, capability, or PIN state could change before the mutation commits, and any returned proof could become reusable authority.

---

## ADR-049: Blind Shift reconciliation uses a non-abortable CLOSING state

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Phase 07 requires an initial cash count before Expected Cash is revealed. The shipped current-Shift read exposes both Expected Cash and every source term needed to derive it, while leaving a Shift `OPEN` after reveal would allow the reconciled totals to change or let staff return to sales with knowledge of the target.
* **Decision:**
* While a Shift is `OPEN`, its current read exposes metadata but no Opening Float, Cash Movement history, Refund, Expected Cash, or aggregate reconciliation source amount, and Cash Movement mutation responses do not return recomputed Expected Cash. A mutation may echo the individual value its actor just supplied; the control prevents server disclosure of aggregate targets rather than pretending staff forget their own inputs. Starting reconciliation atomically records the blind initial count, freezes the authoritative totals, and changes the Shift to `CLOSING`; only the committed response reveals the snapshot.
* No failed pre-commit reconciliation response exposes Expected Cash, an aggregate source total, or arithmetic operands; guarded calculation failures use a generic stable error.
* `CLOSING` is resumable by any staff member with current `sales_shift.operate`, but it cannot be abandoned back to `OPEN`. At most one `OPEN` or `CLOSING` Shift may exist.
* **Consequences:**
* Current-Shift money visibility is an intentional breaking API change. Blind counting is enforced by the service rather than entrusted to a client.
* An interrupted close does not strand ownership with one login, but normal sales remain suspended until an authorized staff member completes the durable workflow.
* The earlier normal path in which a Service Session outlived its Shift is superseded for new closures; historical cross-Shift attribution remains valid.
* **Amendment (2026-12-28):** Store feature `blind_shift_count` (`store_features`, default `TRUE`, fail-closed when missing) makes open-shift financial detail configurable via `GET /reports/shifts/:shiftId/detail` while keeping `GET /shifts/current` redacted.

---

## ADR-050: Shift closure uses global blockers and the Shift row as its writer gate

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** One cashier Shift is active for the cafe. Scoping blockers only to rows carrying its id can miss an active Session or open Check whose financial activity spans Shifts. Closure must also race safely with Session Start and financial writers without reversing their established Check-to-Session-to-Shift lock order.
* **Decision:**
* Reconciliation start and final closure reject global unsettled Checks, pending Refund intents, unresolved financial correction obligations, and active Service Sessions, in that precedence. The correction predicate sums every live adjusted Check's positive valid-receipt excess over corrected charge plus every post-sale adjustment's positive amount not covered by completed Refund allocations, without filtering by Shift attribution.
* Start and close lock the Shift `FOR UPDATE` and perform non-locking blocker reads. Session Start and financial writers whose effects can survive Session closure coordinate through the Shift row; Session Start is brought under this protocol before it inserts a Session. Draft and Commit remain transitively excluded by the global active-Session blocker and their existing Session/Draft locks.
* **Consequences:**
* A writer commits wholly before the frozen snapshot or waits and rejects after the state leaves `OPEN`. Closure never takes Check or Session row locks while holding the Shift, avoiding an inverse lock cycle.
* Financial blockers are reported before the generic active-Session blocker so staff receive the most actionable error.
* Phase 08 may append Awaiting Submission to the precedence but may not weaken these blockers.

---

## ADR-051: Shift closure preserves normalized attempts and three discrepancy dimensions

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Recounts and Manual QR rechecks require durable actor/time evidence, while one net or JSON discrepancy would hide whether Cash, QR received, or QR refunded failed to reconcile. A Manager Approval must authorize the exact final facts rather than a client-provided total.
* **Decision:**
* Cash Counts and Manual QR Observations are normalized append-only ledgers. Final closure references the latest attempt in each ledger and preserves an immutable scalar snapshot.
* Differences are stored separately for `CASH`, `MANUAL_QR_RECEIVED`, and `MANUAL_QR_REFUNDED`, always as observed minus expected. Each nonzero dimension has its own immutable reason; cash-specific and QR-specific reasons may be used only with their matching dimensions, while `UNEXPLAINED` and `OTHER` are shared. One fresh Manager Approval authorizes the complete final discrepancy set.
* A nonzero Cash difference requires a recount. Either nonzero QR difference requires a second full QR observation. No discrepancy creates a balancing financial record.
* **Consequences:**
* The product can explain shortages and excesses without reconstructing overwritten observations or conflating received and refunded bank activity.
* Closure commands bind approval to latest attempt ids and server-derived differences. A later attempt makes a prepared close stale.
* Phase 09 adds post-Shift correction history alongside this snapshot and never rewrites it.

---

## ADR-052: Closed Shift history requires audit.inspect

* **Decision Date:** 2026-09-18
* **Status:** Accepted
* **Context:** Cashiers need the result of the Shift they close, but complete historical reconciliation includes sensitive drawer and bank-observation facts. The role model already grants `audit.inspect` to Manager and not Cashier.
* **Decision:**
* The close mutation returns its immutable summary to the initiating Shift operator. Listing closed Shifts by time range and reading a closed Shift by id require current `audit.inspect` authority.
* **Consequences:**
* No new history capability or role is introduced. Manager can inspect the complete record; Cashier cannot browse historical Shifts after the close response.

---

## ADR-053: Server-authoritative sales state is not mirrored into client stores

* **Decision Date:** 2026-09-21
* **Status:** Accepted
* **Context:** The approved web architecture spec (2026-09-20) allocated `stores/use-pos-store.ts` to hold "cart items, active order, discount" and `stores/use-shift-store.ts` to hold "active shift info". But an Order Draft is not a client cart: it is created, itemized, modified, and committed through `/sales/service-sessions/{id}/draft/*`, and the Sales Shift is likewise server state. A client store holding either would be a second copy of an authoritative fact, free to drift from the server that owns it, with the drift surfacing as a wrong total at the moment money changes hands.
* **Decision:**
* Order Draft, Check, Sales Shift, and Preparation Queue live in the react-query cache and are mutated through the API with optimistic updates. No Zustand store holds them.
* Zustand holds the Staff Access Session and client-local interface state only, such as the open tab or an expanded panel.
* The web architecture spec's `use-pos-store.ts` and `use-shift-store.ts` are superseded and are not created.
* **Consequences:**
* The cashier screen has no local cart to reconcile; a stale draft surfaces as a refetch rather than as a divergent total.
* Every draft edit costs a round trip. On the staff LAN this is the intended trade: correctness of the money path over interaction latency.
* Optimistic update and rollback become a shared concern of the feature `api/` seam rather than of a store.

## ADR-054: Capability-denied routes redirect to /no-access, never to /

* **Decision Date:** 2026-09-21
* **Status:** Accepted; **superseded in part by ADR-056** for the `/settings` capability requirement.
* **Context:** Web slice 1 ships `requireCapability(capability)` in `web/src/lib/guards.ts`, whose implementation plan mandated redirecting a capability miss to `/`. But `/` itself is guarded by `requireCapability("sales.operate")`, and the Barista role holds `catalog.manage_availability` and `preparation.operate` but not `sales.operate`. Under that composition, a Barista signing in, declaring any workspace, and landing on `/` — or entering any route they lack the capability for — triggers a redirect whose target re-runs the identical failing guard: an unresolvable self-redirect cycle.
* **Decision:**
* A dedicated `/no-access` route (`web/src/routes/_app/no-access.tsx`) is the redirect target for every capability miss. It carries no `beforeLoad` of its own; the `_app` layout's `requireAuthenticated` is its only guard, so the redirect always settles on the first hop.
* Route capability guards are unchanged: `/` requires `sales.operate`, `/shift` requires `sales_shift.operate`, `/kds` requires `preparation.operate`, `/settings` requires `staff.administer`.
* **Consequences:**
* A role with no slice-1 screen of its own (Barista today) lands on an explicit Vietnamese access-denied screen instead of looping or silently rendering an unauthorized surface.
* Later slices that give a role its first screen (KDS in slice 6) should land users on their first permitted route after workspace declaration, making `/no-access` a rarely-seen fallback rather than a destination.

## ADR-055: Bulk availability is one atomic, explicit-list command with one audit event

* **Decision Date:** 2026-09-28
* **Status:** Accepted
* **Context:** Web slice 9a's "Khôi phục tất cả còn hàng" must turn many Menu Items, Sizes, and Modifier Options back on at once. The catalog had only single-entity availability commands, each writing one audit event.
* **Decision:**
* `POST /catalog/availability/batch` takes an explicit list of `{kind, id, available}` (1 to 200 entries) and applies it inside one `ExecuteMutation` transaction: all entries succeed or none do. A retired entity is `409 ENTITY_RETIRED`; an unknown one is `404 CATALOG_NOT_FOUND`.
* Same-state entries are no-ops, as in the single commands. One `catalog.availability.batch_changed` audit event lists only the entries that changed; a batch that changes nothing writes none.
* The fingerprint is the list sorted by `(kind, id)`. Rows are locked in one global order (Menu Items then their Sizes, then Modifier Groups then their Options) so that crossed concurrent batches cannot deadlock.
* **Rejected:** a server-scoped "restore all", which would turn back on an entity another terminal marked unavailable after the operator last saw the list; and one audit event per entity, which would require `ExecuteMutation` to accept several `AuditRecord`s for one caller.
* **Consequences:** The client must send the list it displayed. One user intent produces one audit event, consistent with ADR-048.

## ADR-056: /settings is guarded per tab, not by staff.administer

* **Decision Date:** 2026-09-28
* **Status:** Accepted
* **Context:** ADR-054 recorded `/settings` as requiring `staff.administer`, a Manager-only capability. Web slice 9a puts availability — operational work Cashier and Barista hold `catalog.manage_availability` for — under `/settings`, as the prototype does.
* **Decision:**
* `/settings` is a layout route guarded by `requireAnyCapability` over every tab's capability. Each tab is a child route guarded by its own capability; `/settings` itself redirects to the first tab the session may open. `web/src/features/settings/lib/tabs.ts` is the single source for all three.
* The header hides every navigation entry whose capabilities the session lacks. `/history` stays visible until slice 8 guards it.
* This supersedes ADR-054's line "`/settings` requires `staff.administer`"; ADR-054's `/no-access` rule is unchanged.
* **Consequences:** A Barista reaches "Món tạm hết" from the header. Slices 9b and 9c add tabs by appending to `SETTINGS_TABS`, without touching the layout guard.

## ADR-057: Catalog images are content-addressed files under MEDIA_DIR, served unauthenticated at /media

* **Decision Date:** 2026-09-29
* **Status:** Accepted
* **Context:** The menu screens show an image per Menu Item. Phase 11 forbids an Internet dependency; Phase 12 must back everything up.
* **Decision:**
* `PUT /catalog/items/{item_id}/image` stores the file under `MEDIA_DIR/catalog/` named `sha256 + ext` (`.jpg`, `.png`, `.webp`), written and renamed into place before the database transaction begins. A rolled-back transaction leaves an unreferenced file, never a reference to a missing file.
* `GET /media/catalog/{key}` is served without authentication because an `<img>` tag sends no bearer token and the hash cannot be guessed. Projections return a relative `image_url`, so the URL works on any LAN host name.
* **Rejected:** bytes in PostgreSQL (heavier database and backups), external URLs (break offline).
* **Consequences:** Backups must include `MEDIA_DIR`; unreferenced files accumulate until a cleanup job exists.

## ADR-058: Menu display fields are non-commercial

* **Decision Date:** 2026-09-29
* **Status:** Accepted
* **Context:** The prototype's admin forms edit a Menu Item's code, badge, description, and image and a category's icon and display order. The catalog's commercial facts need a fresh Manager PIN and are snapshotted into Committed Items; treating the display fields the same would make every typo a financial ceremony.
* **Decision:**
* Code, badge, description, image, icon, and display order are edited in place, need no Manager Approval, and are not snapshotted into Committed Items. They still go through the command pipeline: request identity, idempotency, and an Audit Event (ADR-048).
* Code is optional; the web derives one from the name when it is empty, so the backend holds no Vietnamese word-splitting logic. Badge is a closed enum.
* **Consequences:** A Manager can fix a typo or reorder the menu mid-service without a PIN, and the audit trail still records who changed what. Commit is unaffected: the fields change how the menu looks, never what is sold or what it costs.

## ADR-059: Modifier assignments have replace-set commands, and an exclusion exists only while the item's category provides the group

* **Decision Date:** 2026-09-29
* **Status:** Accepted
* **Context:** The prototype's Batch Linker sets one Modifier Group's assignments in bulk, and its forms detach a group by omission. The catalog had only attach commands, with no way to detach or to lift an inherited-group exclusion, and nothing kept an exclusion row meaningful when its category stopped providing the group.
* **Decision:**
* `PUT /catalog/items/{item_id}/modifier-groups`, `PUT /catalog/categories/{category_id}/modifier-groups`, and `PUT /catalog/modifier-groups/{group_id}/assignments` each replace a whole set atomically, record one Audit Event listing added and removed, and treat an identical set as a successful no-op. Detach is expressed by omitting an id.
* An exclusion row exists only while the item's category provides that group. Detaching a group from a category or moving an item deletes orphaned exclusions in the same transaction and lists them in the audit. Adding an item that excludes a group through the group-centric command is rejected; the caller lifts the exclusion with the item-centric command first.
* **Consequences:** An item's effective modifier set is always consistent with its category; no read path has to filter orphaned exclusions. "Direct" and "excluded" never mean both at once for one item and group.

## ADR-060: Pricing mode is fixed at item creation

* **Decision Date:** 2026-09-29
* **Status:** Accepted
* **Context:** The prototype's item form hides the price-type toggle when editing, implying the mode never changes. A conversion would have to decide what happens to Order Drafts holding the item, whose Committed Items are immutable snapshots.
* **Decision:**
* A sized item gains Sizes; a single-price item never does. Adding a Size to an existing item is valid only for a sized item.
* **Rejected:** a conversion command, which needs rules for Order Drafts holding the item.
* **Consequences:** The item form can branch on a fact that never changes; the web hides the toggle when editing.

## ADR-061: The availability projection returns prices only to callers holding `catalog.view_prices`

* **Decision Date:** 2026-09-29
* **Status:** Accepted
* **Context:** The availability capability `catalog.manage_availability` is held by Barista, who lacks `catalog.view_prices`. The availability cards must show a price, so the design had to decide whether a session without the price capability sees one.
* **Decision:**
* `GET /catalog/menu/availability` returns `price_vnd` and `surcharge_vnd` only when the caller holds `catalog.view_prices`, as `omitempty` pointer fields: a caller without the capability receives the fields absent, not zeroed. For a sized item `price_vnd` is the lowest price among its non-retired sizes.
* **Rejected:** prices for everyone, which would hollow out the capability.
* **Consequences:** Granting `catalog.view_prices` to another role widens visibility without an API change; the web falls back to "—" when the price is absent.

## ADR-062: A web form save is a planned sequence of existing commands

* **Decision Date:** 2026-09-30
* **Status:** Accepted
* **Context:** The slice 9b item, category, and modifier-group forms each edit fields that belong to several catalog commands (rename, reprice, sizes, details, image, assignments), and the prototype gives each form one "Lưu" button. The commands are separate by design: each carries its own capability, Manager PIN rule, and Audit Event (ADR-048).
* **Decision:**
* "Lưu" diffs the form against the snapshot taken when the modal opened and runs the resulting commands in a fixed order that never exposes an invalid intermediate state (move before assignments; add options before the selection rule; the rule before retiring options). The Manager PIN is asked once when any command needs it and is held only for that run.
* The run stops at the first failure and shows which steps finished. Pressing "Lưu" again re-plans against refreshed server state instead of replaying request ids: finished steps no longer differ and drop out, unsaved rows are matched to rows the server already created by name, and a finished image upload is removed from the form.
* **Rejected:** a composite backend command per form, which would merge capabilities and Audit Events that ADR-048 keeps one per intent; one save button per form section, which departs from the prototype's single save.
* **Consequences:** A save can stop part-way, and the form says so. A concurrent edit of the same entity on another terminal can be overwritten, because details and replace-set commands replace whole values. This is accepted while one Manager edits the menu.

## ADR-063: Staff profile and roles change in one command

* **Decision Date:** 2026-10-01
* **Status:** Accepted
* **Context:** Web slice 9c edits a Staff Identity's display name, login code, and Operational Roles in one form. The API could change roles (`PUT /staff/{id}/roles`) but not the name or code. ADR-062 answers a multi-field form with a planned sequence of existing commands, but its reason, keeping capabilities and Audit Events one per intent, does not hold here: every staff command needs the same `MANAGER` role and the same PIN rule, and none writes an Audit Event yet.
* **Decision:**
* `PATCH /staff/{id}` replaces display name, login code, and roles atomically, under the enabled-Manager invariant lock, and is idempotent under operation `staff.update`.
* The last-enabled-Manager check is one function, `ensureManagerRemains`, shared by this command and `PUT /staff/{id}/roles`. `PATCH /staff/{id}/enabled` keeps its own check, which asks about disabling rather than role removal.
* `PUT /staff/{id}/roles` is kept for API compatibility; the web no longer calls it.
* **Rejected:** a name-and-code-only endpoint run with the 9b plan runner. A partial save could apply a rename without its role change or the reverse, and the role change is the step most likely to fail (the invariant).
* **Consequences:** Two endpoints can change roles. Staff commands still write no Audit Event; backlog BA-6 owns that gap.


## ADR-064: Awaiting Submission is derived, not stored

* **Decision Date:** 2026-10-02
* **Status:** Accepted
* **Context:** The backlog asked for the persisted "failure meaning" of a Submit that could not finish. A failed Submit rolls back completely, so recording it would need a second transaction and a table used only as a log.
* **Decision:**
* Awaiting Submission is derived from durable facts: a Payment is present and the Order is absent. Those facts already say everything staff act on.
* **Rejected:** a `submit_failures` table.
* **Consequences:** No failure reason is stored; the state cannot drift from the Payment and Order rows it is read from.

## ADR-065: Unsubmitted charges leave a Check through a `WITHDRAWAL` Charge Adjustment, and paid recovery is Cancel, Refund, Abandon

* **Decision Date:** 2026-10-02
* **Status:** Accepted
* **Context:** Refund returns money only against a corrected charge, and every existing adjustment needs a Preparation Unit that unsubmitted work never has.
* **Decision:**
* Unsubmitted charges leave a Check through a `WITHDRAWAL` Charge Adjustment. Paid recovery is three commands: Cancel Awaiting Submission, Refund, then Abandon. Each keeps one intent per Audit Event and lets a Manual QR Refund stay pending between steps.
* **Rejected:** one composite "cancel and refund" command, which cannot finish a pending QR Refund and merges three audited intents.
* **Consequences:** Paid recovery takes three steps, and the web must present them as one flow.

## ADR-066: Abandonment ends only a Session with no Order, and its commands inherit ADR-031's lock window

* **Decision Date:** 2026-10-02
* **Status:** Accepted
* **Context:** A Session with a submitted Order closes as a Completed Sale, as `CONTEXT.md` states. Abandonment must not offer a second way to end such a Session.
* **Decision:**
* Abandonment ends only a Session with no Order. Its commands inherit ADR-031's lock window.
* Awaiting Submission is first in Session closure precedence and fourth, before active Sessions, in Shift closure precedence.
* **Consequences:** Service Session closure reports `AWAITING_SUBMISSION_FOR_CLOSURE` first; Shift closure reports `SHIFT_AWAITING_SUBMISSION` fourth, before `SHIFT_ACTIVE_SERVICE_SESSION`. Abandon can also meet a draft command (Commit, draft edits) in a Session/draft AB-BA, because those lock draft and Session in one statement; the outcome is the same 40P01-and-clean-retry contract.

## ADR-067: The Store Profile is one typed row, with a public read of the name only

* **Decision Date:** 2026-12-08
* **Status:** Accepted
* **Context:** The sign-in and lock screens show the store name before anyone is authenticated, and the POS needs the VietQR Beneficiary to draw a payment QR. BA-2 stores both.
* **Decision:**
* `store_profile` is a single row (`id = 1`), seeded by migration `000021`, with one typed, constrained column per field. A generic key/value settings table was rejected: it loses types and database constraints.
* `GET /store/public-profile` returns only `store_name` and needs no authentication. `GET /store/profile` needs authentication; `PUT /store/profile` needs `store.administer` (Manager).
* A change writes `STORE_PROFILE_UPDATED` with `before` and `after`; an unchanged save writes nothing. There is no separate history table.
* **Consequences:** No LAN device reads the bank account without signing in. Receipt fields (tagline, Wi-Fi) are added as columns when the receipt boundary is decided.

## ADR-068: Every Check carries a Transfer Reference fixed at creation

* **Decision Date:** 2026-12-08
* **Status:** Accepted
* **Context:** A Service Number repeats every Shift and a table name repeats all day, so neither can tell a later bank webhook which Check a transfer pays.
* **Decision:**
* `checks.transfer_reference` is the Store Profile's prefix followed by 6 Crockford base32 characters, unique across all Checks, matching `^[A-Z]{2,5}[0-9A-HJKMNP-TV-Z]{6}$`.
* The column default `generate_transfer_reference()` draws it in the inserting transaction. `InsertCheck` uses `ON CONFLICT (transfer_reference) DO NOTHING`; Sales makes at most 5 attempts. The prefix is frozen into each Check's value.
* It is not copied into a Manual QR Payment's `transaction_reference`, which holds the bank's own identifier; the Payment reaches it through its Check.
* **Consequences:** Every Check has one, paid by QR or not. A future webhook can find `<PREFIX>[0-9A-HJKMNP-TV-Z]{6}` anywhere in a transfer's content. Recording a Payment from a webhook without staff attestation still contradicts ADR-019 and needs its own decision.

## ADR-069: The VietQR payload is built on the client, offline, from an embedded bank list

* **Decision Date:** 2026-12-08
* **Status:** Accepted
* **Context:** The prototype loaded QR images from `api.vietqr.io`. The product runs on a LAN (Phase 11) and must take transfers while the cafe's Internet is down.
* **Decision:**
* The bank list (BIN, code, short name, name) is a static file embedded in the Go binary and served by `GET /store/banks`.
* The web builds the EMVCo/NAPAS VietQR string (tag 38 with `A000000727` and `QRIBFTTA`, amount, Transfer Reference in tag 62-08, CRC16/CCITT-FALSE) and draws it locally.
* **Consequences:** No account number or amount leaves the LAN to draw a QR. Refreshing the bank list is a code change.

## ADR-070: Staff administration is a slice on the shared command pipeline

* **Decision Date:** 2026-12-11
* **Status:** Accepted
* **Context:** The five staff commands (create, update, enable/disable, replace roles, reset PIN) lived in `internal/auth` and broke ADR-048 in four ways: they wrote no Audit Event; the Manager PIN was checked before the transaction, so a wrong PIN left no evidence; the actor's authority came from the HTTP middleware instead of a reload inside the transaction; and the idempotency fingerprint hashed the whole request body, `manager_pin` and the new `pin` included. They could not use `internal/platform/command` because `command` imports `auth` for session state, timeouts, capability derivation and Manager approval.
* **Decision:**
* Staff administration moves to its own slice, `internal/staff`, on `command.ExecuteMutation` and `command.ExecuteRead`, with a policy of its own: `staff.authorization_denied`, actor attributed only when confirmed, a lost denial record surfaces as a server error, and a wrong Manager PIN is a security denial. The shared pipeline reloads the actor's session, enabled state, roles and capabilities inside the transaction and requires `staff.administer`. A gate re-checks the Manager's own PIN there too, before the replay.
* Each change writes one Audit Event in its own transaction: `STAFF_CREATED`, `STAFF_UPDATED` (with `before` and `after`), `STAFF_ROLES_REPLACED`, `STAFF_ENABLED`, `STAFF_DISABLED`, `STAFF_PIN_RESET`. No `details` value, fingerprint, log line or stored result contains a PIN, a PIN hash or a derivative of either.
* Fingerprints are the normalized business input plus the target id. `staff.reset_pin` fingerprints the target only.
* A request that changes nothing (update or role replacement) returns 200 with the current detail and writes no event, the rule ADR-059 set for catalog.
* Rejected: keeping the commands in `auth` and growing `ExecuteWithIdempotency` into a second copy of the pipeline (it drifts from the first); inverting the import so `auth` can call `command` (restructures `auth` for no gain over a new slice).
* **Consequences:** ADR-063's line "Staff commands still write no Audit Event" no longer holds. Reusing a `request_id` for a different body on `/staff/*` now returns `409 REQUEST_CONFLICT` instead of `CONFLICT`. Reusing a `request_id` with a different new PIN on `staff.reset_pin` replays the first result; the web sends a fresh `request_id` per attempt. Migration `000022` overwrites the legacy `request_hash` of the five `staff.*` actions in `idempotency_keys`: the old hash covered the whole body, Manager PIN included, and an unsalted SHA-256 over a 4 to 8 digit PIN is brute-forceable. A staff request claimed under the old scheme and retried across the deploy therefore returns `REQUEST_CONFLICT`. Responses now carry roles sorted and de-duplicated, not in the request's order. Staff commands take one advisory lock (the enabled-Manager invariant lock) at their gate, so two Managers acting on each other serialize instead of deadlocking. `GET /catalog/audit-events` with an empty prefix also returns staff events until Phase 09 adds a reader.

## ADR-071: Session Merge reparents the absorbed Session's work

* **Decision Date:** 2026-12-12
* **Status:** Accepted
* **Context:** BA-5: two dine-in parties become one ("Gộp bàn") and must pay one bill. Phase 5C's Check merge works inside one Session and cannot join two. Three approaches were weighed: reparent the absorbed Session's work into the survivor; link the absorbed Session to the survivor and move nothing; move only the bills and leave two Sessions.
* **Decision:**
* Merge Service Sessions (`sales.merge_service_sessions`) reparents. In one transaction the absorbed Session's drafts, Orders and Checks change `service_session_id` to the survivor's, its open Checks fold into the survivor's one open Check, its Tables are assigned to the survivor (once, when both already share a Table), and it becomes `MERGED`, a terminal state that carries `merged_into_service_session_id`. The absorbed Session's empty editable draft is deleted rather than moved, because the survivor may hold its own editable draft. An append-only `session_merges` row records the Sessions, the absorbed Service Number, the actor, and the ids of the moved drafts, Orders and Checks and of the folded Checks. It writes `SERVICE_SESSION_MERGED`. No Manager Approval is needed.
* Trade-off: the "which Session" column on old Orders and Checks is rewritten, so their origin lives in the Session Merge record. Every reader (projection, KDS, closure, Completed Sale, pending orders, Shift blockers) works unchanged. Linking without moving was rejected because every present and future reader would have to learn "this Session plus the Sessions merged into it". Merging only the bills was rejected because the absorbed table would still appear as a separate party and end as a zero-dong sale.
* No money fact changes. Payments, Refunds, Committed Items, prices and Charge Adjustment amounts are never edited. A folded Check hands over its Charge Allocations and its `LIVE_CHECK` Charge Adjustments together, so an adjustment keeps pointing at the Check that holds its allocation (a Bàn that already cancelled a drink can still merge), and the survivor's open charge is raised with `AddCharge` by the folded Check's stored net charge.
* One open Check after a merge. When the survivor's bill is already settled, the absorbed Session's most recent open Check stays open under the survivor and any other absorbed open Checks fold into it. A merge is refused while either Session has an open Check carrying a Payment (`SESSION_MERGE_OPEN_CHECK_PAID`), is in Phase 08 checkout recovery (`SESSION_MERGE_RECOVERY_PENDING`), has items in the absorbed editable draft (`SESSION_MERGE_DRAFT_PENDING`) or a committed round the kitchen has not received (`SESSION_MERGE_ROUND_UNSUBMITTED`); a withdrawn round beside an Order does not block (ADR-072).
* There is no undo. Reversing a merge would have to split the Orders and Checks back and re-fold the charges against the Payments taken since; a mistaken merge leaves the money exact, because no money fact changed, and the group simply pays one bill. The confirmation step before the merge is the guard. Staff do not re-enter the work: that would charge it twice.
* The Preparation Unit's Service Number stays as it was at Submit. It is a snapshot owned by `internal/preparation` (ADR-024), and for dine-in the table label, which now shows the survivor's Tables, is what staff go by.
* Lock order, which is the body's order of steps: the open Shift (`FOR SHARE`), then both Sessions in ascending id order (`FOR UPDATE`), then the draft facts of each, then the absorbed Session's Checks, then the survivor's Checks, then the survivor's open Check, then Table Assignments. Every refusal runs before the first write. The merge follows ADR-031's window: a Payment, Commit or Cancellation racing it on either Session ends in a whole merge, a clean refusal, or PostgreSQL `40P01` with the aborted transaction rolled back, never a partial merge. Payment and Cancellation lock a Check and then the Session, the reverse of the merge, so each of those pairings can deadlock, and PostgreSQL may abort either side: the merge or the Payment or Cancellation. The client retries the aborted command. A retry after a landed merge meets the survivor: a Payment on the survivor's Check is accepted, while one naming the absorbed Check is refused (`409`, the Check is no longer open), so the client must re-target the survivor's Check; a Cancellation that was in flight on the absorbed Session when the merge landed is refused with `SERVICE_SESSION_ALREADY_CLOSED`, and its retry resolves the unit through `orders.service_session_id` to the survivor and succeeds. A Commit takes the Session before the Check, as the merge does, so that pairing does not invert the order and both outcomes are tested: the merge reads the absorbed Session's drafts under the Session lock and refuses a draft with items (`SESSION_MERGE_DRAFT_PENDING`) or a committed round without an Order (`SESSION_MERGE_ROUND_UNSUBMITTED`), and a Commit on the survivor lands on the survivor's one open Check whichever side goes first.
* **Consequences:** `service_session_state_valid` gains `MERGED`, and `GET` of an absorbed Session returns `state: "MERGED"` with `merged_into_service_session_id`, so a POS tab still showing the old table can follow it. Every other command on the absorbed Session answers `SERVICE_SESSION_ALREADY_CLOSED`. Shift closure counts `MERGED` as terminal. The survivor closes into one Completed Sale holding both parties' work. Phase 09 history reads `session_merges` to recover an Order's original table. `TestSessionMergeAgainstConcurrent{Payment,PartialPayment,Commit,Cancellation}` force each pairing under a held Session lock, in both arrival orders, and pin it: a deadlock aborts exactly one side, a Check carrying a Payment is never folded, the charges add up, and when the merge lands one open Check remains (a refused merge leaves each Session its own open Check).

## ADR-072: A withdrawn round blocks new rounds only in an orderless Session

* **Decision Date:** 2026-12-12
* **Status:** Accepted
* **Context:** BA-5's stuck round: a Session has an Order, a later round is committed, and the kitchen never receives it (the customer left, or staff entered it by mistake). Cancel Awaiting Submission and Abandon both require a Session with no Order (ADR-066), so nothing could remove that round. A plain withdrawal would not have helped: `FindBlockingDraft` kept a `CANCELLED` draft blocking new rounds forever, and closure counted the withdrawn Committed Item as unsubmitted.
* **Decision:**
* Withdraw Round (`sales.withdraw_round`, `POST /sales/service-sessions/{id}/withdraw-round`) runs the same withdrawal as Cancel Awaiting Submission, paid or not, on a Session that has at least one Order and a committed draft without one. Otherwise `NOTHING_TO_WITHDRAW`. It writes `ROUND_WITHDRAWN`, shaped like `AWAITING_SUBMISSION_CANCELLED`.
* `FindBlockingDraft`: a `CANCELLED` draft blocks a new round only in a Session with no Order.
* Session closure: a Committed Item whose allocation was withdrawn does not count as unsubmitted.
* **Consequences:** It narrows ADR-066's blocking consequence: the reason it gave (an orderless Session must be abandoned, not re-ordered, or the withdrawn allocations strand it ACTIVE) no longer applies once an Order exists, and the closure rule removes the stranding. An orderless Session behaves as before. A paid withdrawn round leaves a pending Refund on its Check, resolved through the existing Refund command before closure.

## ADR-073: Audit Events carry a Service Session link; the audit read is Manager-only

* **Decision Date:** 2026-12-13
* **Status:** Accepted
* **Context:** Phase 09a gives a Manager one place to read the business history and one place to open a sale's story. Audit Events are written per intent across every slice (ADR-048) and their `details` are free-form JSON, so nothing joined an Event to the Service Session it happened in. The ticket also required the design to fix whether the audit read is one projection with fields elided or distinct per-role projections, because a leak there would be a privacy defect rather than a bug.
* **Decision:**
* `audit_events.service_session_id` (migration `000025`) is a nullable reference to `service_sessions`. The database owns it: `audit_event_service_session(details)` resolves the Session from whichever id the `details` already carry — a direct Session id (`service_session_id`, `surviving_service_session_id`, `into_service_session_id`), a Check, a Payment or a Refund through its Check, an Order Draft, or a Preparation Unit through its Order Item and Order — and resolves every candidate against the real table, so a malformed or dangling id becomes NULL instead of raising. A `BEFORE INSERT` trigger (`audit_events_service_session_fill`, function `audit_events_fill_service_session`) sets the column only when the writer leaves it NULL, so no AuditRecord construction site can forget it. The same migration backfills existing rows through the same function; rows that resolve to nothing stay NULL.
* The link is a navigation aid, never a business fact: it does not authorise a read, compute money, or enter any total. Writing slices keep writing `details` exactly as before, and the resolver is best-effort by design, so an Event with no resolvable Session is still a complete Event.
* The audit read has exactly one caller role. `GET /audit-events` and `GET /audit-events/actors` require `audit.inspect`, which only the Manager role holds, and the pipeline re-checks the capability inside the read transaction (ADR-048). One projection serves both, and `details` is returned verbatim because ADR-048 and ADR-070 keep every PIN, PIN hash and credential out of `details` at write time. There is no per-role field elision to get wrong, because there is no second caller.
* Cashier and Barista operational history is not the audit read. A Cashier's history is the current-Shift Completed Sales list (`GET /sales/completed-sales`, `CURRENT_SHIFT` scope); a Barista's is the KDS. Both already expose only what those roles may see. The ticket's per-role projection question is answered by giving each role its own already-scoped surface, not by shaping one audit response differently per role.
* Areas (`sales`, `shift`, `preparation`, `catalog`, `staff`, `inventory`, `tables`, `store`) are a hand-kept map from stored event type to business meaning, not to the writing slice: `CHECK_SETTLED` is a sales event whichever slice writes it. A stored type this build does not know shows as `other`, which cannot be requested as a filter. `audit.authorization_denied`, the audit slice's own refusals, is mapped to `staff`: who may read the log is an access question, and under `other` a Manager could not filter for those refusals.
* `GET /catalog/audit-events`, its handler, DTO and query are removed. Catalog owning every slice's history was the wrong owner, and no screen called it.
* **Rejected:** resolving the Session in Go at each audit write site (every site must remember, and a missed site fails silently); requiring the writing command to set the foreign key (the same silent failure); distinct per-role audit projections (no role but Manager can call the read); keeping `/catalog/audit-events` as a second read (two owners, two shapes).
* **Consequences:** A merged family of Sessions reads as one history: a Session-scoped query also returns the Events of every Session merged into it, read from `session_merges` (ADR-071). The link is reliable enough to navigate from a sale to its Events, but it may be NULL, and nothing may treat NULL as a fact. A future event type whose ids the resolver does not recognise still lands with a NULL link until the function learns them; that is a missing convenience, not a lost Event.
* Session row locks are `FOR NO KEY UPDATE`, never `FOR UPDATE`. This amends the lock protocol of ADR-016 and ADR-030 in mode only, not in order. The new reference means every Audit Event insert takes `FOR KEY SHARE` on the Session it resolves to, and `FOR UPDATE` would make a KDS or audit write wait behind, or deadlock against, a Sales command holding that Session. `FOR NO KEY UPDATE` still excludes every other command that locks the Session, so commands serialise exactly as before; what changes is that any transaction may now insert a row referencing a locked Session (Audit Events, and also Checks, Orders, Order Drafts and Table Assignments) without waiting. Nothing may rely on a Session lock to block such inserts: a writer of those rows that needs exclusion locks the Session itself, as every writer does today. `TestNoQueryLocksServiceSessionsForUpdate` (`internal/sales`) fails any sqlc query that locks `service_sessions` `FOR UPDATE`. The precedent is `InventoryLockIngredient`, which takes the same mode for the same reason.

## ADR-074: Guest QR table orders enter Core Sales only through a staff confirmation gate

* **Decision Date:** 2026-12-13
* **Status:** Accepted
* **Context:** Guests scanning a fixed QR code printed on a café table should be able to browse the menu, submit one or more ordering rounds from one or more phones, track preparation progress, and call for the bill without staff having to pre-open a table. Letting unauthenticated guest phones write directly into `Order Draft`, `Check`, `Order`, or `Preparation Unit` would break staff accountability (ADR-019, ADR-048), allow prank or wrong-table orders straight into KDS, and pollute Core Sales tables with unconfirmed intents.
* **Decision:**
* Guest table ordering lives in its own extension slice, `internal/guestorder`, gated by a store-wide `Store Feature` switch (`guest_qr_order`, default disabled) matching the `internal/inventory` extension pattern.
* Each `Table` has at most one opaque, cryptographically random 16-character base62 QR token in `table_qr_tokens` (~95 bits of entropy, never derived from `table_id`), lazily provisioned on first read and rotatable atomically by a Manager (`tables.administer`, writing `table_qr.rotated`).
* Unconfirmed guest rounds are persisted in `guest_order_requests` and `guest_order_request_items` (`PENDING` → `CONFIRMED` | `REJECTED`), idempotent on `(table_id, client_request_id)`, with a cap of 5 concurrent `PENDING` rounds per table and 30 units per round. They are not `Order Draft`s, `Committed Item`s, `Check`s, or `Order`s.
* Staff confirmation (`POST /api/v1/guest-orders/:id/confirm`, `sales.operate`) runs inside one `command.Runner` transaction (idempotent on `request_id`, writing `guest_order.confirmed` with any staff quantity edits or removals in the same transaction per ADR-048). To keep vertical slices decoupled, `internal/guestorder` depends only on a narrow `RoundAcceptor` interface, implemented over `(*sales.Slices).AcceptGuestOrderRound` by `internal/guestsales` and wired in `cmd/api/main.go`. Inside the caller's transaction, `AcceptGuestOrderRound` opens or attaches to the table's active dine-in `Service Session` (returning `409 AMBIGUOUS_TABLE_SESSION` if 2+ active sessions exist and neither `target_service_session_id` nor `create_new_session: true` was provided), re-validates items against live Catalog authority, commits into the Session's `Check`, submits an `Order` and KDS `Preparation Unit`s, and fires `hooks.Bus` so downstream extensions (such as `inventory` consumption) run identically to POS orders.
* Guest bill calls (`guest_bill_requests`, partial unique `OPEN` per table) transition to `ACKNOWLEDGED` either via staff action (`guest_bill.acknowledged`) or automatically via `hooks.Bus` (`OnServiceSessionClosed`) when the table's last active `Service Session` closes.
* **Rejected:** Writing guest submissions straight into `order_drafts` or `orders` (breaks staff attribution, lets unconfirmed phones block or commit a cashier's active draft, and sends prank orders to KDS); importing `internal/sales` directly from `internal/guestorder` (breaks vertical-slice isolation).
* **Consequences:** Turning off `guest_qr_order` hides the guest ordering UX cleanly while leaving every already-confirmed `Service Session`, `Check`, and `Order` untouched. Confirming a round on a Session whose editable POS draft already carries unsent items is refused (`NEW_ORDER_DRAFT_NOT_AVAILABLE`) so a cashier's in-progress draft is never silently committed alongside a guest round.

## ADR-075: The Guest Ordering SPA and API are isolated under `/guest/*` and `/api/v1/guest/*`

* **Decision Date:** 2026-12-13
* **Status:** Accepted
* **Context:** The café's POS (`apps/web`) serves staff-only flows on a dense cashier UI, while guest phones join the café's guest Wi-Fi (or a public reverse proxy / tunnel) where POS assets, staff authentication endpoints, Swagger docs, and operational APIs must never be exposed. Guest phones also run on local LAN Wi-Fi without guaranteed public Internet access.
* **Decision:**
* Guest ordering ships as a standalone lightweight mobile SPA (`apps/guest`, built with `base: "/guest/"` and zero POS dependencies) embedded in the Go binary via `internal/guestui` and mounted at `/guest/*`, while `internal/webui` excludes `/guest/*`.
* All unauthenticated guest endpoints live strictly under `/api/v1/guest/t/:token/*`, scoped solely to the table matching `:token`. Invalid or rotated tokens return a generic `404 GUEST_TABLE_NOT_FOUND` without disclosing table existence. Public responses never include staff identities, PINs, costing, audit logs, or any closed `Service Session` (preventing cross-visit privacy leaks on the same fixed table QR).
* Public write endpoints (`POST /api/v1/guest/t/:token/orders` and `POST /api/v1/guest/t/:token/bill-request`) are protected by an in-memory per-IP token-bucket rate limiter (20 writes/min, burst 5, returning `429 RATE_LIMITED`) with no external Redis dependency, alongside the 5-pending-rounds-per-table cap (`429 TOO_MANY_PENDING_REQUESTS`).
* Public reads (`GET .../menu` and `GET .../status`) share a per-IP limit of 3,000 a minute, which only stops a runaway client: 100 phones on one address make about 1,200. The address is the connection's, or the one a trusted proxy names (ADR-081).
* Guest typography (`@fontsource/playfair-display`, `@fontsource/be-vietnam-pro`) and VietQR generation (EMVCo CRC-16 + local QR rendering, matching ADR-069) run 100% locally with zero public CDN calls.
* **Rejected:** Serving guest routes from the same `apps/web` bundle under `/` (forces a firewall/proxy to expose the POS bundle to guest Wi-Fi and bloats mobile page weight with POS code); requiring Redis for guest rate limiting (adds operational complexity to a single-binary local-first café server).
* **Consequences:** An operator exposing guest ordering on guest Wi-Fi or behind Nginx, Caddy, or Cloudflare Tunnel only whitelists `/guest/*`, `/api/v1/guest/*`, and `/media/*`, keeping `/`, `/api/v1/auth/*`, `/api/v1/sales/*`, `/api/v1/staff/*`, `/api/v1/guest-orders/*`, and `/swagger/*` unreachable from guest networks.

## ADR-076: Production LAN binding, hardening, build identity, and single-binary hardware budget

* **Decision Date:** 2026-12-14
* **Status:** Accepted
* **Context:** Phase 11 turns Open POS into a standalone single-binary service (`open-pos`) serving staff clients and the Guest SPA over a café's local area network without public Internet dependence. Previously the server listened on `:PORT` across all interfaces without host validation, fell back to a dev PostgreSQL URL and wildcard CORS (`*`), mounted Swagger unconditionally, carried no build-time version identity, and had two conflicting cold-start targets (`< 20 ms` vs `< 50 ms`) in `docs/history/MIGRATE_PLAN.md` with no specified artifact.
* **Decision:**
* **Explicit LAN binding & `.env` discovery:** `BIND_HOST` defaults to `127.0.0.1` and is validated via `netip.ParseAddr` (or `localhost`); `net.JoinHostPort(cfg.BindHost, cfg.Port)` always binds an explicit address rather than `:PORT`. `config.Load()` searches `.env` in the working directory first, then alongside `os.Executable()`, without overwriting OS environment variables or logging credentials.
* **Production hardening (`APP_ENV=production`):** Startup fails if `DATABASE_URL` is unset/empty or if `CORS_ALLOWED_ORIGINS` contains `*`. When `CORS_ALLOWED_ORIGINS` is empty, Echo CORS middleware is omitted (same-origin embedded SPAs and the desktop reverse proxy need no CORS). Swagger UI (`/swagger/*`) is mounted only when `cfg.Environment != "production"`. `STAFF_LAN_URL` (optional) is validated as `http`/`https` with a host and no userinfo, query, or fragment, and exposed to authenticated staff via `GET /api/v1/system/local-access` for the Local Access QR (no tokens or credentials).
* **Build-injected version identity:** `internal/platform/buildinfo` holds `Version`, `Commit`, and `BuildTime`, populated via `-ldflags` during `CGO_ENABLED=0` builds. `open-pos --version` prints `buildinfo.Summary()` and exits `0` before loading `.env` or dialing PostgreSQL; `GET /health` includes `version` alongside `status` and `database` while omitting raw database error internals.
* **Settled hardware budget:** The measured artifact is the full production `open-pos` single binary with embedded `apps/web` (`internal/webui`) and `apps/guest` (`internal/guestui`) SPAs starting against an already-migrated local PostgreSQL 18 instance (excluding first-boot DDL migrations). The target terminal budget is **`< 30 MB` resident memory (RSS)** and **`< 50 ms` warm-DB cold start** to `GET /health` `200`. `scripts/prod-smoke-test.ts` always measures and prints both numbers, enforces `< 30 MiB` RSS everywhere, allows `< 500 ms` on shared CI runners by default, and enforces `< 50 ms` when invoked with `--strict-budget` on target hardware.
* **Rejected:** Keeping `:PORT` implicit all-interface binding in defaults (exposes dev/local machines unintentionally); allowing `DATABASE_URL` dev fallback or `*` CORS in production; settling on the stricter `< 20 ms` header note from `MIGRATE_PLAN.md` (measured before embedded SPAs and PostgreSQL pool initialization).
* **Consequences:** Production operators opt into LAN exposure explicitly via `BIND_HOST=0.0.0.0` (or a specific interface IP) and `STAFF_LAN_URL`. Both `--version` and `/health` provide authoritative version identification for release verification and Desktop version-mismatch checks.

## ADR-077: Desktop server URL configuration via `/_desktop/*` middleware and `atomic.Pointer` dynamic reverse proxy

* **Decision Date:** 2026-12-14
* **Status:** Accepted
* **Context:** The Wails v3 Windows desktop cashier app (`apps/desktop`) embeds the same `apps/web` React SPA as `apps/server`, allowing one frontend codebase to serve browser and desktop terminals. Previously `apps/desktop` read its target server URL solely from `OPENPOS_SERVER_URL` at startup, making non-technical cashier installation on a LAN machine impossible without environment-variable editing or rebuilding. Adding Wails JS IPC bindings to `apps/web` would couple the shared frontend to Wails build tooling and diverge from browser builds.
* **Decision:**
* **Persistent per-user configuration (`apps/desktop/config.go`):** `ConfigStore` persists `{ "serverUrl": "..." }` atomically (`config.json.tmp` → `os.Rename`) at `filepath.Join(os.UserConfigDir(), "Open POS", "config.json")` (`%APPDATA%\Open POS\config.json` on Windows). `OPENPOS_SERVER_URL` remains supported as an override (`lockedByEnv: true`) for dev/CI. `NormalizeServerURL` enforces `http`/`https` with a host and no userinfo, query, or fragment.
* **Local `/_desktop/*` middleware & `atomic.Pointer` dynamic proxy (`apps/desktop/routes.go`):** Wails asset middleware intercepts `/_desktop/config` (`GET`/`PUT`) and `/_desktop/test` (`POST`, probing `<serverUrl>/health` from Go with a 5s timeout to bypass browser CORS) before proxying or SPA fallback. `DynamicProxy` stores the upstream target and `httputil.ReverseProxy` in `atomic.Pointer[proxyState]` with a 5s dial timeout and 15s response-header timeout; `PUT /_desktop/config` atomically swaps the live target via `SetTarget` (returning `409 Conflict` when `lockedByEnv` is true) without restarting the app. Unconfigured server paths (`/api`, `/swagger`, `/media`, `/health`) return `503 server_not_configured`, and unreachable targets return `502 server_unreachable`.
* **SPA isolation:** `apps/server/internal/webui/handler.go` excludes `/_desktop` and `/_desktop/*` from HTML5 SPA fallback (returning `404`), and `apps/desktop`'s `spaFallback()` does the same, so `apps/web` detects the desktop shell strictly from `200 application/json` with `isDesktop === true` on `GET /_desktop/config`.
* **Rejected:** Using Wails Go-to-JS generated bindings inside `apps/web` (couples browser SPA code and build pipeline to Wails); requiring app restarts after changing server IP; storing the server URL in `localStorage` (cannot reconfigure the Go reverse proxy without an API).
* **Consequences:** One `apps/web` build runs unchanged in browsers and inside `pos-desktop.exe`. Staff can configure or switch the server LAN URL on first run, from `/settings`, or directly from the `ConnectionBanner` when a server IP changes, with zero Wails runtime imports in `apps/web`.

## ADR-078: `open-pos --schema-version` CLI contract for launcher restore compatibility

* **Decision Date:** 2026-12-16
* **Status:** Accepted
* **Context:** Launcher L2 restores `.opbak` backups produced by possibly different `open-pos.exe` versions. The migrator skips applied migrations but does not reject databases containing migrations unknown to the binary, so restoring a backup from a newer build onto an older binary would silently run on an incompatible schema.
* **Decision:** `open-pos.exe --schema-version` (and `-schema-version`) prints exactly one line to stdout — the newest embedded migration filename as stored in `schema_migrations.version` (e.g. `000028_use_uuidv7_defaults.sql`) — and exits `0`; failures print to stderr and exit `1`. It is handled before logger setup, `.env` loading, and database access. The value comes from `database.LatestEmbeddedMigration()`, which reads the same embedded FS and sorted listing as `runMigrations`. Versions compare by their 6-digit numeric prefix. `/health` does not expose schema identity.
* **Rejected:** Adding schema identity to `/health` (unauthenticated surface, server must be running); comparing against the live database's max migration only (wrong when the live DB is empty or damaged — kept only as the Launcher's fallback for older binaries).
* **Consequences:** The Launcher refuses restoring backups from newer schemas. Phase 12's startup compatibility check and the L3 updater reuse the same function and comparison rule.

## ADR-079: Change signals use long polling, with polling as fallback

* **Decision Date:** 2026-12-23
* **Status:** Accepted, amended by ADR-080 (catalog signals)
* **Context:** A change made on one terminal showed on the others only after a 5–15 s poll, and the current Shift and an idle open order did not refresh at all. Browsers, tablets and the Windows desktop app must all catch up within about 1 s on a healthy LAN. A signal failure must never fail or delay a sale, and a slow tablet must never hold up another client.
* **Decision:**
* An in-memory hub (`internal/platform/changes`) records which topics changed (`sales`, `preparation`, `guest_orders`, `tables`, `shift`) and wakes waiters. Commands publish only after a successful commit; signals carry no business data, and `hooks.Bus` is not used because its subscribers run inside the transaction.
* Signed-in clients long-poll `GET /api/v1/changes?since=<cursor>` and refetch the matching queries. The server holds a request for 10 s, kept at least 5 s below `HTTP_WRITE_TIMEOUT`; an unusable cursor (missing, another boot, future) answers `reset: true`.
* Polling stays as the fallback: 30 s while signals are healthy, the previous intervals as soon as they are not.
* **Rejected:** SSE with the desktop app kept on polling (Wails v3.1.0 buffers whole responses on Windows, so a stream never reaches the page and the desktop stays 5–15 s behind); SSE plus a Go bridge in the desktop app (adds a second client and a token hand-over to the desktop shell); WebSocket (traffic is one-way); third-party SSE and event-bus libraries (the hub needs only a few lines); `pg_notify` (unnecessary while there is one server process).
* **Consequences:** Signals assume one server process: the hub lives in memory, so running a second one needs a shared channel first. An idle terminal costs one light request every 10 s. A restart changes the boot id, so every client refreshes what it shows. The guest phone app, menu and availability keep their own polls.

---

## ADR-080: Catalog changes join the change signals, and the menu is not cached

* **Decision Date:** 2026-12-24
* **Status:** Accepted
* **Context:** ADR-079 left the menu and availability on their own polls, so an item marked unavailable on one terminal stayed sellable on the others for up to 30 s. Every Catalog write goes through one command runner.
* **Decision:**
* Every committed Catalog command publishes the `catalog` topic. A replay, a denial and a failed command publish nothing.
* Terminals refetch the sellable menu, the availability board, and the Service Session list and detail, whose drafts show the current name, price and availability. Their polls become the fallback of ADR-079.
* The management reads stay outside the topic: the edit forms save the difference from them, so a refetch under an open form would write old values back over another terminal's change.
* The menu is deliberately not cached in memory. A read is nine small single-table queries and the load is low. Revisit only if `BenchmarkCatalogProjections` shows it slow.
* **Rejected:** an in-memory menu cache invalidated by the same commands (a second copy of the menu to keep correct, for no measured gain).
* **Consequences:** An already open catalog management screen still shows another terminal's edits only when it next reloads. The guest phone app keeps its own polls.

---

## ADR-081: The client address comes from `X-Forwarded-For` only through configured proxies

* **Decision Date:** 2026-12-24
* **Status:** Accepted
* **Context:** The sign-in and guest rate limits count per client address. Behind a reverse proxy or tunnel (ADR-075) every connection comes from the proxy, so all clients shared one quota: an outsider with a made-up table token could use it up and lock every guest out.
* **Decision:**
* `TRUSTED_PROXIES` lists proxy addresses and CIDR ranges. The client is the rightmost `X-Forwarded-For` address that is not one of them, and only when the connection itself comes from one.
* The default is empty: the header is ignored and the connection's address counts. A range covering every address fails startup.
* The Launcher has no setting for it, but keeps the line when it rewrites `.env`.
* **Rejected:** trusting loopback and private addresses by default, as Echo does (any phone on the LAN could pose as a proxy and choose its own address); checking the table token before the limit (each made-up token would then cost a database read).
* **Consequences:** An operator who adds a proxy must set this for the limits to be per client. The proxy has to append to `X-Forwarded-For`.

---

## ADR-082: Stored requests are kept for 30 days

* **Decision Date:** 2026-12-24
* **Status:** Accepted, amends ADR-005
* **Context:** `idempotency_keys` and `catalog_mutation_requests` keep the full response of every command so a retry can replay it. Nothing deleted them, so they only grew, and so did every backup.
* **Decision:** The server deletes stored requests older than 30 days, one minute after it starts and then daily, in batches of 1,000. Business data and `audit_events` are not touched.
* **Rejected:** a retention setting (no cafe needs another value); deleting inside commands (it would slow down a sale).
* **Consequences:** A request sent again after 30 days runs as a new one. Clients retry within minutes. PostgreSQL reuses the freed space but does not shrink the files.

---

## ADR-083: Launcher exposes the POS through a filtering gateway and Cloudflare Tunnel

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** Guests should be able to order over mobile data, and an owner may want to open the POS from home, without port forwarding or a hand-written proxy. ADR-075 lists which paths are safe to publish but leaves enforcing that list to the operator. Cloudflare Tunnel can publish everything on the port it points at, and a 4-digit PIN is weak against the whole Internet.
* **Decision:**
* The launcher runs a small reverse proxy on `127.0.0.1:8790`, and `cloudflared` points only at it. By default it passes `/guest`, `/api/v1/guest` and `/media`; a separate switch, off by default, passes the staff POS too. `/api/v1/auth/bootstrap` and `/swagger` are never passed. Encoded separators and paths that change when cleaned are refused.
* The gateway replaces all forwarding headers and marks requests with `X-Open-POS-Tunnel: 1`. For marked requests the server uses separate sign-in counters (5 per 15 minutes and 20 per day for each login code), accepts only JSON sign-ins, and returns an empty identity list. Session unlock, Manager approval and Manager re-authentication share those counters, so a stolen cashier session cannot be used to guess a Manager's PIN. For marked requests arriving over loopback, the server takes the client address from the gateway without a `TRUSTED_PROXIES` entry (an exception to ADR-081), so each Internet guest has their own rate limit. Attempts from the Internet therefore cannot lock out staff on the LAN.
* `cloudflared` is pinned by version and SHA256, downloaded on first use, and runs in a Windows job so that it cannot outlive the launcher. The token is encrypted with DPAPI and never appears in arguments, environment variables, logs, `launcher.json` or backups.
* If a fixed hostname is configured but its token is missing or unreadable, the launcher reports an error. It never falls back to a temporary address.
* **Rejected:** filtering with `ingress` paths in `cloudflared.yml` (temporary addresses and dashboard-managed tunnels ignore that file, so the whole POS could be published); filtering inside the POS server (it would have to tell LAN and tunnel traffic apart on one port, and a mistake would expose the POS).
* **Consequences:** Internet access works only while the launcher is open, including minimized to the tray, except in a Service mode installation, where the background agent keeps it open (ADR-084). The launcher and server must be updated together before staff access is opened, because an older server ignores the marker header. A LAN client that forges the marker only moves itself to the stricter counters.

## ADR-084: A background agent service owns the tunnel, backups and updates in Service mode

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** Service mode starts PostgreSQL and the POS server before anyone signs in to Windows, but Internet access, scheduled backups and updates lived in the launcher window, so they stopped after a reboot until someone opened it.
* **Decision:**
* A third Windows service, `<Slug>-Agent`, runs the launcher program without a window. It has its own virtual account, `NT SERVICE\<Slug>-Agent`, and may only query, start and stop the other two services. They stay on `NetworkService`.
* Exactly one process does the background work: the agent when a Service mode installation has one, the launcher otherwise. Operating system file locks in `runtime\agent` enforce it (`owner.lock` for ownership, `jobs.lock` around a backup, restore or installation, `stage.lock` around a download), so a crashed process releases them. The launcher does not take over while an installed agent is stopped.
* The launcher writes `launcher.json` and the agent only reads it. The agent reports in `status.json`, which holds no secret. Turning Internet access or staff access off is reported as done only when the agent confirms the new settings, in a report written after the save, or Windows reports it stopped. The launcher does not queue it behind a long job of its own: after 10 seconds it says the setting was not saved.
* The launcher also runs crash recovery before it starts anything, and refuses to start the server while an uncommitted restore or update journal remains.
* The folders the agent runs from, reads secrets from or writes to stop inheriting permissions, so the POS server cannot replace the program the agent runs or read the tunnel token. The data folder root is not one of them.
* In Service mode the tunnel token is encrypted for the computer, not for one Windows user. Someone signed in at the PC could read it, as they already can the database password. Disabling Service mode converts it back.
* With automatic installation on, the agent installs a downloaded update only between 03:00 and 05:00 local time and only while no Shift is open or closing, checking both again after the safety backup. It makes one attempt per version per day.
* **Rejected:** running the agent as `NetworkService` or `LocalSystem` (the POS server would share its access, or a fault would have full control of the computer); doing the work inside the POS server (it would have to replace and restart itself); a scheduled task (it needs a stored Windows password to run before sign-in).
* **Consequences:** Turning on Service mode and updating its service program need one administrator prompt. An installation that already used Service mode keeps the background work in the launcher until the service program is updated. A network drive as the second backup folder is usually unreachable for the agent. The agent's real permissions and start before sign-in can only be checked by hand, with a reboot. Accepted limits: where the root's inherited permissions let the POS server account write, someone who controls that account can rewrite `launcher.json` and so open the staff POS to the Internet, turn the tunnel, backups or updates off, lower retention so the agent deletes old backups, redirect the second backup copy, or change ports and service names (the file names no program to run). A signed-in Windows user can replace the programs in `runtime\server` and `runtime\postgres`, which the services run. Protecting the data folder root is a possible follow-up and needs a manual check on Windows.

## ADR-085: A forgotten Manager PIN is reset by a command on the host, not over HTTP

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** When every Manager has forgotten their PIN, nobody can sign in to reset one.
* **Decision:**
* `open-pos.exe --list-managers` and `--reset-manager-pin` run once and exit. The launcher runs them and passes the new PIN on standard input only, never in arguments, environment variables or logs.
* Only an enabled Manager can be reset. All their sessions are revoked and an audit event records that the reset came from the host.
* There is no HTTP endpoint. Whoever can run the server program already controls the computer and its database.
* **Rejected:** an HTTP recovery endpoint limited to loopback (the tunnel gateway also connects over loopback, and one mistake would expose it); a recovery code set at first-run (one more secret for the shop to lose).
* **Consequences:** Resetting a PIN needs someone at the host computer. A server older than this command is reported as too old and must be updated first.

## ADR-086: Core POS reports live in a read-only `internal/reports` slice gated by `reports.view`

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** Managers needed unified business reporting (Overview & Cashflow, Menu/Products, Closed Shifts, Operations & Losses) and `.xlsx` export without contradicting Shift Reconciliation or Completed Sales, without coupling Core POS to the optional `inventory` extension, and without importing other vertical slices. Cashiers also needed to print shift handover slips without gaining access to store-wide business reports or other staff members' shifts.
* **Decision:**
* All Core POS report reads live in a dedicated read-only vertical slice, `apps/server/internal/reports`, backed by set-based SQL queries (`apps/server/sql/queries/reports.sql`) executing inside `REPEATABLE READ` read transactions via `command.ExecuteRead` / `ExecuteReadContext` (ADR-048), with zero cross-slice Go imports.
* Sales revenue (accrual on `completed_sales`) and actual cashflow (valid `payments` minus completed `refunds`) are calculated side by side from immutable facts: `net_revenue_vnd = gross_sales_vnd - comp_vnd`. Refunds are not subtracted from `net_revenue_vnd` because every Refund is allocated against a `CANCELLATION`, `COMP`, or `WITHDRAWAL` `charge_adjustment`, avoiding double-deduction while keeping cashflow exact. Active unpaid sessions appear only as an informational indicator when the window includes `now` and never enter revenue.
* A new `reports.view` capability on the `MANAGER` role gates `/api/v1/reports/overview`, `/products`, `/shifts`, `/operations`, and `/export.xlsx`. `internal/reports` sets `AuditReadDenials: true` with `DenialEventType: "reports.authorization_denied"`, mapped to the `staff` area in `apps/server/internal/audit/areas.go` (matching ADR-073).
* `GET /api/v1/reports/shifts/:shiftId/handover` uses dual-path authorization inside the read snapshot: Managers (`reports.view`) may read any `CLOSING` or `CLOSED` shift (returning `404` if missing), while Cashiers (`sales_shift.operate`) may read only a `CLOSING` or `CLOSED` shift they opened, started reconciling, or closed, receiving `403 FORBIDDEN` on missing or unauthorized shift UUIDs without disclosing existence.
* **Rejected:** Scattering report endpoints across `internal/sales`, `internal/shift`, and `internal/preparation` (fragments ownership and breaks cross-domain summaries); maintaining pre-aggregated rollup tables (unnecessary at single-cafe scale and error-prone across voids, refunds, and future post-shift corrections); reusing `reports.view` for shift handover (would block Cashiers from printing their own handover slip).
* **Consequences:** Core POS reporting remains independent of `internal/inventory`, stays consistent across multi-day and per-shift views, and shares `/manage/reports` with future Wave 2 Inventory Reports. Any new post-shift correction phase (Phase 09b) only needs to keep appending immutable facts that the set-based SQL queries read.

## ADR-087: Excel `.xlsx` exports use a zero-dependency pure-Go OOXML writer (`internal/platform/xlsx`)

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** Managers require formatted multi-sheet Excel `.xlsx` exports (`GET /api/v1/reports/export.xlsx`) rather than raw CSV. Adding a full spreadsheet library such as `github.com/xuri/excelize/v2` inflates the single binary and memory footprint against ADR-076's `< 30 MB` RSS budget, while generating workbooks client-side would bloat the frontend bundle and duplicate aggregation logic.
* **Decision:**
* `apps/server/internal/platform/xlsx` implements a zero-dependency OOXML `.xlsx` encoder using only the Go standard library (`archive/zip`, `encoding/xml`), writing inline strings (`t="inlineStr"`) without a shared-string table.
* It provides fixed predefined styles (`#,##0` for whole VND and whole quantities, `#,##0.###` for fractional quantities, `0.0%` for percentages, titles, metadata, headers, and totals), freeze panes, automatic column widths, OOXML sheet-name sanitization (31-character limit and forbidden character stripping), and formula-injection neutralization via OOXML `quotePrefix="1"` cell styles on text starting with `=`, `+`, `-`, `@`, `\t`, or `\r` (avoiding visible leading apostrophes on labels such as `"+ Trân châu"`).
* **Rejected:** Importing `excelize` (adds significant binary size and RAM overhead for charting/parsing features POS exports do not need); generating workbooks in `apps/web` (splits calculation authority and increases bundle size); exporting CSV (loses multi-sheet structure, VND number formatting, and Vietnamese encoding safety in Excel).
* **Consequences:** Binary size and memory growth remain negligible under ADR-076, every exported number matches server queries verbatim, and Wave 2 Inventory Reports reuse `internal/platform/xlsx` directly. Adding charts or reading existing `.xlsx` files later would require either extending this package or adopting a library.

## ADR-088: Frontend printing is decoupled into pure `PrintDocument` AST builders and swappable `PrintTransport` adapters

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** Wave 1 adds A4 business report printing in `/manage/reports*` and 80mm/A4 shift handover slip printing in `/shift` and `/manage/reports/shifts`, while thermal network (TCP/IP port 9100 ESC/POS) and Bluetooth printers are planned follow-ups. Rendering JSX directly inside `@media print` components would couple business formatting to browser CSS and require rewriting templates for non-browser transports.
* **Decision:**
* Printing lives in `apps/web/src/lib/printing/` as three layers: typed `PrintDocument` block AST definitions (`types.ts`), pure builder functions (`builders/business-report.ts`, `builders/shift-handover.ts`) that convert API DTOs into transport-agnostic blocks (`header`, `meta`, `divider`, `section`, `kv`, `table`, `note`, `signatures`, `footer`), and a `PrintService` (`service.ts`) dispatching to registered `PrintTransport` adapters.
* Wave 1 ships `BrowserPrintTransport` (`transports/browser-print.ts` + `print.css`) supporting `"80mm"` and `"a4"` via isolated print-root injection, `@page` size rules, and `window.print()`, with handover paper size persisted in `localStorage`.
* **Rejected:** Screen-coupled React JSX print views (cannot target ESC/POS or Bluetooth without rebuilding every layout); coupling report/shift pages directly to `window.print()`.
* **Consequences:** Document builders are pure functions unit-tested without DOM or printer hardware, and future ESC/POS TCP/IP, Bluetooth, or customer receipt templates plug into `PrintService` and `builders/` without changing report or shift UI components.

## ADR-089: Inventory Reports live inside the Inventory Extension and value stock and adjustments at current unit cost

* **Decision Date:** 2026-12-26
* **Status:** Accepted
* **Context:** Wave 2 adds four business reports for the optional Inventory Extension — Stock Movement (`Nhập – Xuất – Tồn`), Gross Profit & COGS (`Lãi gộp & Giá vốn`), Purchasing Cost (`Chi phí nhập hàng`), and Shrinkage & Audits (`Hao hụt & Kiểm kê`) — plus formatted 5-sheet `.xlsx` export and A4 printing inside `/manage/reports`. Inventory is an optional store feature (`inventory`), Core POS packages must never import `internal/inventory`, and historical unit-cost snapshots are not recorded per stock adjustment or period boundary.
* **Decision:**
* All Wave 2 endpoints (`/api/v1/inventory/reports/stock-movement`, `/gross-profit`, `/purchasing`, `/shrinkage`, `/export.xlsx`) live inside `apps/server/internal/inventory`, gated by `features.RequireEnabled("inventory")` and `inventory.view_costs` (re-verified inside `REPEATABLE READ` transactions), and reuse `internal/platform/xlsx` (extended with `StyleDecimal` / `StyleTotalDecimal` `#,##0.###`). `internal/reports` remains strictly decoupled from `internal/inventory`.
* Opening/closing stock values in Stock Movement and adjustment write-offs/gains in Shrinkage are valued using each ingredient's current latest `Book.UnitCost` (matching `/manage/stock` — only positive stock is valued; negative stock returns `nil`), with an explicit UI/Excel/A4 disclosure note. Receipt spend uses exact recorded `inventory_stock_receipt_lines.amount_vnd`, and sales COGS and brew waste (`WASTED`) use exact recorded `inventory_consumption_lines.line_cost_vnd`.
* In `apps/web`, the four Inventory report tabs appear under the `"Báo cáo"` sidebar group only when the `inventory` store feature is enabled and the user holds `inventory.view_costs`; `/manage/recipes?view=report` redirects permanently to `/manage/reports/gross-profit` so `/manage/recipes` focuses exclusively on recipe costing, while all four screens emit pure `PrintDocument` ASTs (ADR-088).
* **Rejected:** Placing Inventory Reports inside `internal/reports` (violates the Core POS ↔ Inventory boundary tested by `TestCoreDoesNotImportInventory`); introducing FIFO/weighted-average historical cost layers for Wave 2 (adds schema and backfill complexity out of proportion to cafe operations where `Book.UnitCost` is already the store's valuation basis); keeping Gross Profit duplicated under `/manage/recipes` (splits reporting navigation).
* **Consequences:** Stores with `inventory` disabled see zero inventory report endpoints, tabs, or errors; stores with `inventory` enabled get a unified `/manage/reports` hub with consistent `.xlsx` export and A4 printing. If FIFO or historical cost-layer valuation is added in a later phase, only the Stock Movement and Shrinkage valuation helpers need updating.

## ADR-090: Preparation Stations (`BA-3`) live in `internal/catalog` with immutable routing snapshots and batch `PrintDocument` printing

* **Decision Date:** 2026-12-27
* **Status:** Accepted
* **Context:** Cafes with multiple preparation areas (e.g., coffee bar, juice bar, kitchen) or paper-based ticket/sticker workflows need Preparation Stations (`BA-3`), split or combined Kitchen Tickets (`80mm`/`58mm`), and per-unit Cup Label stickers (`50×30mm`/`40×30mm`), while single-station or screen-only cafes must remain completely unaffected. Printing must also stay non-blocking over `window.print()` today while preserving a clean upgrade path to native Wails/Android or direct ESC/POS transports without rewriting ticket/label builders or leaking monetary data into the Preparation Queue (`ADR-024`).
* **Decision:**
* **Catalog ownership and feature gating:** Preparation Stations (`preparation_stations` table) and category-level routing flags (`menu_categories.preparation_station_id`, `skip_kitchen_ticket`, `print_label`) live inside `apps/server/internal/catalog` (migration `000032_add_preparation_stations_and_print_routing.sql`) with CRUD/retirement routes (`/api/v1/catalog/stations*`), `PATCH /api/v1/catalog/categories/:category_id/routing`, `GET /api/v1/catalog/menu/manage` (exposing `preparation_station_id`, `station_name`, `skip_kitchen_ticket`, and `print_label` on `ManagementCategoryResponse`), and dotted catalog audit events (`catalog.station.created`, `catalog.station.updated`, `catalog.station.retired`, `catalog.category.routing_changed`). Rollout is controlled by three independent Store Features — `preparation_stations`, `kitchen_ticket_printing`, and `cup_label_printing` — all disabled by default; disabling any switch hides its UI and behavior while preserving stored stations and category flags.
* **Immutable operational snapshots and ADR-024 boundary:** At `Commit` (`internal/sales`), the active station name (`station_name`) and category flags (`skip_kitchen_ticket`, `print_label`) are snapshotted onto `committed_items`, copied verbatim onto `preparation_units` at `Submit` (`internal/sales`), and preserved on replacement units at `Remake` (`internal/preparation`). Renaming, moving, or retiring a station never rewrites historical or in-flight tickets. `preparation_units` and `GET /api/v1/preparation/queue` (extended with `?station=` including `?station=__unassigned__`) carry zero monetary columns per ADR-024; optional price display on cup labels is resolved strictly on the POS from `Check.charge_allocations` and omitted on KDS reprints.
* **Hardware-agnostic batch printing (`ADR-088` extension):** `apps/web/src/lib/printing/` extends `PrintTransport` with `printBatch(docs, options)`, adds JSON-serializable routing metadata to `PrintDocument` (`kind`, `stationName`, `cutAfter`), expands `PrintPaperSize` with `"58mm"`, `"label_50x30"`, and `"label_40x30"`, and introduces `banner`, `ticket-items`, and `cup-label` AST blocks backed by pure builders (`builders/kitchen-ticket.ts`, `builders/cup-label.ts`). `BrowserPrintTransport` renders batches in a single `window.print()` call with thermal cut separators and exact sticker `@page` boxes. Per-device print preferences live in `localStorage` under `/settings` with `kitchenAutoPrint` defaulting to `"off"` so secondary LAN devices never receive unexpected print dialogs, and print errors never block or roll back sales/preparation mutations.
* **Rejected:** Creating a separate `internal/stations` slice (adds cross-slice coordination for a catalog taxonomy attribute); live-joining `menu_categories` / `preparation_stations` on queue reads or reprints (causes historical tickets and active KDS filters to drift after catalog edits); storing `unit_price_vnd` on `preparation_units` (violates ADR-024); coupling kitchen/label layouts to React print JSX or requiring physical ESC/POS drivers before shipping browser printing.
* **Consequences:** Single-bar cafes keep all three switches off with zero UI clutter; multi-station cafes gain KDS station filtering (`BA-3`), split kitchen tickets, and cup labels without extra pre-print HTTP round-trips. Future Wails, Android, or TCP/IP ESC/POS transports only need to implement `PrintTransport.printBatch` reading `doc.kind`, `doc.stationName`, and `doc.cutAfter`, while Customer Bills and Receipts follow in Operational Printing Spec 2 on the same `PrintDocument` pipeline.

## ADR-091: Customer Pre-check and Payment Receipts ship as non-fiscal client-derived `PrintDocument` views (`Spec 2`)

* **Decision Date:** 2026-12-27
* **Status:** Accepted
* **Context:** Customers need printed Pre-check slips (*Phiếu tạm tính*, optionally with a VietQR payment code) before paying and Payment Receipts (*Phiếu thanh toán*, with `[IN LẠI]` reprints on POS and `/history`) after paying, while [`docs/backlog/open-questions.md`](../docs/backlog/open-questions.md) keeps Vietnamese registered fiscal e-invoicing (`issues/13` and `issues/14`) deferred until the cafe confirms its fiscal identity and provider. Generating receipts must not duplicate financial truth, introduce a second numbering/audit authority, leak store Wi-Fi/footer metadata onto unauthenticated endpoints, or trigger two browser print dialogs on Takeaway pay-and-submit flows.
* **Decision:**
* **Non-fiscal client-derived views without feature gating:** Customer Pre-checks (`kind: "pre_check"`) and Payment Receipts (`kind: "payment_receipt"`) are pure client-derived views built by `apps/web/src/lib/printing/builders/customer-bill.ts` from existing `SalesServiceSessionResponse`, `SalesCompletedSaleResponse`, and `StoreProfileResponse` DTOs over `ADR-088`'s `PrintDocument` pipeline (`80mm` and `58mm`). They are always available store-wide without a `store_features` toggle, add no server `receipts` table, sequential receipt numbering, or print Audit Events, and never gate checkout or sale closure on print completion.
* **Explicit non-fiscal boundary:** Customer slips carry the disclaimer `"Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT"` and strictly forbid VAT/fiscal invoice titles (`Hóa đơn GTGT`, `Hóa đơn điện tử`, `Biên lai thuế`) or tax IDs (`MST` / `Mã số thuế`). Registered fiscal e-invoicing remains an independent future subsystem.
* **`StoreProfile` receipt customization (`000033`):** `apps/server/internal/store` adds `wifi_info` (single line, max 120 runes) and `receipt_footer` (max 200 runes, max 3 lines) via `apps/server/internal/platform/database/migrations/000033_add_store_profile_receipt_fields.sql` and `PUT /api/v1/store/profile`, while keeping both fields strictly excluded from unauthenticated `GET /api/v1/store/public-profile`.
* **AST blocks and Takeaway single-batch coordination:** `apps/web/src/lib/printing/types.ts` adds `receipt-items` (`PrintReceiptItemsBlock`, 2-tier row layout safe for `80mm`/`58mm`) and `qr` (`PrintQrBlock` carrying an ESC/POS-ready VietQR `payload`). `BrowserPrintTransport` renders `qr` as an offline black-on-white inline SVG via `qrcode.react` (`level: "M"`, `marginSize: 4`) with zero external image requests. In `useCustomerBillPrint`, Takeaway pay-and-submit coordinates with `ADR-090` (`useOperationalPrint`) into one `[...receiptDocs, ...kitchenDocs]` `printBatch` call whenever `receiptAutoPrint` is enabled, `kitchenAutoPrint === "kitchen"`, and `receiptPaper === kitchenPaper`.
* **Rejected:** Persisting server-side receipt tables or sequential receipt numbers (creates duplicate commercial authority and suggests fiscal invoice numbering); gating customer receipts behind a Store Feature flag (receipts are universal POS output); including `wifi_info` on `GET /api/v1/store/public-profile` (leaks store Wi-Fi credentials before sign-in); firing separate `window.print()` dialogs for receipt and kitchen tickets on Takeaway checkout (breaks cashier throughput).
* **Consequences:** Cashiers and Managers can print Pre-checks, Payment Receipts, and `[IN LẠI]` reprints across Dine-in, Takeaway, and `/history` with zero new sales tables or audit noise, and future ESC/POS or Bluetooth transports only need to implement `receipt-items` and `qr` over `PrintTransport.printBatch`. When the cafe later selects a fiscal e-invoice provider, it integrates beside this non-fiscal receipt layer without replacing it.

## ADR-092: Promotion campaigns allocate discounts in a shared `internal/discount` leaf, evaluated at fixed moments and locked at first Payment

* **Decision Date:** 2026-12-27
* **Status:** Accepted
* **Context:** Managers needed automatic percentage or fixed-amount Promotions grouped under Campaigns, applying to items or whole bills under date, weekly time-window, and bill-total conditions. `docs/domain-rationale/02` previously excluded discounts from the MVP. Discounts must remain exact through commit, split, merge, session merge, cancellation, comp, withdrawal, payment void, refund, and reporting without mutating Committed Item prices, without misusing Comp, and without client-side money math (ADR-053).
* **Decision:**
* **Allocated discount schema (migration `000034_add_promotion_campaigns.sql`, preserving `000033` for the receipt branch):** Definitions live in `promotion_campaigns`, `promotions`, `promotion_target_categories`, `promotion_target_items`, and `promotion_windows` (archived, never hard-deleted). Applied discounts are stored as immutable snapshots on the Check in `check_discounts` (Campaign/Promotion names, scope, kind, value, cap) and `check_discount_allocations` (exact whole-VND share per `charge_allocation`). After locking, corrections record consumed discount shares in `discount_releases`. `checks` gains `discount_evaluated_at` and `discounts_locked_at`; `committed_items` gains `menu_category_id` and `promotion_eligible_at`. `charge_adjustments.amount_vnd` becomes non-negative (`>= 0`) so net-zero corrections on fully discounted units are legal. The Check equation becomes `charge = menu-price allocations − discount allocations − live adjustments` in every phase and invariant check.
* **Shared leaf package and slice boundary:** `apps/server/internal/discount` is a leaf package holding pure calculation (`engine.go`, `schedule.go`, `round.go`) and the only database code that writes discount rows and releases (`load.go`, `recalculate.go`, `release.go`). `internal/sales` and `internal/preparation` import `internal/discount` while holding the Check lock; neither may import `internal/promotions`. `internal/promotions` is a standard management slice gated by Manager-only capability `promotions.administer` with no Store Feature switch (having no Campaign means having no discounts) and audits create, edit, enable/disable, and archive actions. Core packages still do not import `internal/inventory`.
* **Selection, rounding, and allocation:** One `ITEM` Promotion per line, then one `BILL` Promotion per Check. Largest discount wins; ties go to earliest `created_at`, then lowest `id`. Bill-total bounds test Subtotal (menu-price total including modifier surcharges and comped units, excluding cancelled and withdrawn units). Percent discounts **round up to the next 1.000đ** — per unit for `ITEM`, once on the total for `BILL` — so customers never receive less than the advertised percentage and totals stay cash-payable; caps, unit price, and Net limit the result after rounding. Fixed amounts are not rounded. Bill discounts allocate across lines in proportion to Net using largest remainder with stable `(created_at, id)` tie-break.
* **Evaluation moments (fixed UTC+7):** All dates (inclusive both ends) and weekly windows (`[start, end)`, end up to `24:00`, no midnight crossing) are evaluated at fixed UTC+7 on the server; client offsets are ignored. `ITEM` Promotions use `committed_items.promotion_eligible_at` (commit time, or guest QR submission time) and `committed_items.menu_category_id` captured at commit. `BILL` Promotions use `checks.discount_evaluated_at` (Check opening time, or guest QR submission time when accepting opens the Check; split inherits source; merge takes the earliest among sources).
* **Recalculate, then lock at first Payment:** Before locking, every charge-changing command (commit, cancellation, comp, withdrawal, split, merge, session merge) recalculates the whole Check against current Promotion definitions and stored moments; cancelling an item may drop a bill below its minimum and raise its charge. Editing a Promotion does not touch open Checks, and recording a Payment never recalculates, so the amount shown matches the amount collected. The first Payment (or zero-balance settlement) sets `discounts_locked_at` permanently, even if that Payment is later voided. New items committed to a locked open Check may receive `ITEM` discounts via `AddToLocked` / `EvaluateItems` (testing bill bounds against Subtotal including the new lines), leaving existing discounts and the `BILL` discount unchanged. A session merge folding any locked Check moves discounts unchanged and locks the result. If discounts bring a Check to zero, it settles in the same transaction under the existing zero-balance rule.
* **Net corrections and reporting:** Before lock, corrections adjust at menu price and recalculate remaining discounts. After lock, discount rows never change: `PlanUnit` / `PlanAllocation` adjust at net price (`menu price − share`), releasing `div(remaining_discount, remaining_qty)` rounded down with the last unit taking the remainder into `discount_releases`. Post-sale Comp follows the after-lock rule, Refund capacity derives from net adjustment, and Remakes stay free with no discount. `effective_check_discounts` keeps comped units' discounts counted as discount (Comp holds the net remainder) while excluding `CANCELLATION` and `WITHDRAWAL` releases; `preparation_unit_discounts(committed_item_ids UUID[])` computes per-unit discounts scoped to the items being read so reports avoid scanning all history.
* **Lock order preserved:** Check(s), Session, Shift for Check commands; Session, Draft, Checks for Submit. Promotion definitions are read without locking. Draft previews and guest bills show server-calculated estimates/discounts only (never client-computed); guest carts and unaccepted guest orders remain labelled before discounts.
* **Rejected:**
  * *One discount total on the Check:* requires re-dividing on item cancellations and refunds and misstates per-item profit.
  * *Writing discounted prices into `committed_items`:* loses menu price, breaks snapshot immutability, and cannot represent bill discounts across split/merge.
  * *Rounding percent discounts down or using exact VND:* rounding down can give cheap items 0đ discount; exact VND produces totals like 24.650đ that cannot be paid in cash.
  * *Client-side discount calculation:* violates ADR-053.
  * *Using Comp to represent discounts:* conflates commercial campaigns with service-failure waivers.
  * *Importing `internal/promotions` from `sales` or `preparation`:* couples core transaction paths to management endpoints instead of sharing a leaf package.
  * *Live-joining `menu_items.category_id` during recalculation:* lets later menu reorganizations retroactively change open Checks.
  * *Recalculating open Checks on Promotion edit or at Payment time:* causes the collected amount to diverge from the amount shown.
* **Consequences:** Menu prices, kitchen tickets, and cup labels stay unchanged. Every charge-changing path, report, `.xlsx` export, handover slip, and Inventory gross-profit calculation reconciles to `net_revenue = gross − discount − comp`. Single-unit refunds on unevenly discounted lines can still differ by 1đ across units, summing exactly to the line's net charge. Customer Pre-checks and Payment Receipts (`ADR-091`) print the stored discount lines under each item and in the totals.

---

## ADR-093: One Check ledger leaf owns every write to what a Check owes

* **Decision Date:** 2026-12-27
* **Status:** Accepted
* **Context:** The Check equation, the settlement write, the `CHECK_SETTLED` audit, and the choice between recalculating and keeping discounts were repeated across Sales and Preparation. ADR-040 let Preparation write the live Charge Adjustment and Check charge itself, which required its own copy of the equation because slices do not import each other (ADR-024). The copies drifted: Withdraw Round rewrote a drifted charge without reporting it, while every other command refused. ADR-092 had already shown that a leaf both slices import can own shared money writes.
* **Decision:**
* `internal/checkledger` is a leaf that imports only `internal/discount` and the sqlc adapter. It is the only code that writes a live Check's charge, discounts, discount lock, Charge Adjustments, discount releases and settlement, and the only writer of `CHECK_SETTLED`. It holds the only Go implementation of the Check equation. Sales still inserts Checks and marks them MERGED or ABANDONED.
* This amends ADR-040. Preparation still owns the Cancellation: the command, state transition, fact, alert and their audits. It no longer writes the Charge Adjustment or Check charge itself; it asks the ledger to cancel a unit, in the same transaction. ADR-040's refusal of an event or orchestration package stands, because the ledger starts no transaction, takes no lock and calls no slice.
* This narrows ADR-092. `internal/discount` keeps the calculation and its loaders; the code that writes discount rows and releases moves to the ledger. The rules for evaluating, locking and releasing discounts do not change.
* Commands state intent (add lines, cancel, comp or withdraw, payment recorded or voided, rearrange) and call `SettleIfCovered` once, after their last change. The stored charge is always derived again from its facts, never stepped.
* `Open` verifies the stored charge before any change. A mismatch is a defect: it is logged with the Check id and fails the command.
* The caller locks the Check first and passes the open Shift it holds. The lock orders of ADR-030, ADR-031, ADR-066 and ADR-071 are therefore unchanged.
* `CHECK_SETTLED` has one shape: `check_id`, `sales_shift_id`, `charge_before_vnd`, `charge_after_vnd`, and when they apply `payment_id` and `charge_adjustment_ids`.
* **Rejected:**
  * *Growing `internal/discount` in place:* its importers include `promotions` and the draft estimate, which need the calculation and must not see payments or settlement.
  * *A ledger that takes the locks:* it would put Check first in commands that must lock it last.
  * *Settling automatically after each change:* a batch Cancellation would settle halfway, and Commit would need a Shift it does not require.
  * *One generic "remove charge" call with a kind field:* it allows combinations that mean nothing, such as a withdrawal with a Waste.
* **Consequences:** A new charge-changing command cannot settle without evidence and an audit, or skip the drift check. Withdraw Round now refuses a drifted Check. A test fails if another package calls the owning queries. Each cancelled unit on a locked Check costs one more read and write.

---

## ADR-094: Current Stock is read from daily Stock Snapshots, which are a disposable cache

* **Decision Date:** 2026-12-27
* **Status:** Accepted
* **Context:** Current Stock is derived from the movement ledger and never stored, so every stock read summed the whole sales history: on a development machine with 83 Ingredients, `GET /api/v1/inventory/stock` took 106.19 ms at 90 days and 447.51 ms at 365 days, and a 1-day stock movement report took 147.14 ms at 90 days and 575.37 ms at 365 days.
* **Decision:**
* `inventory_stock_snapshots` stores each Ingredient's stock state at every local midnight (UTC+7). A read takes the latest snapshot at or before its instant and adds the movements since. The ledger stays the only authority: deleting snapshots changes the speed, never a result.
* The server writes missing snapshots one minute after it starts and then every 10 minutes, one short transaction per day.
* Every transaction that adds or voids a movement calls `InvalidateStockSnapshots`, which deletes all snapshots after that movement. It holds a shared advisory lock until it ends; the snapshot writer only tries for the exclusive lock, so it never queues in front of a sale.
* The read is a `STABLE` plpgsql function planned with its actual arguments, because a cached generic plan reads the whole history again.
* `InventoryListCurrentCosts` looks up each Ingredient's latest non-voided cost via `CROSS JOIN LATERAL` over `inventory_cost_current_index`, so it no longer sorts the full cost history.
* **Rejected:** summing only after the latest count (never-counted Ingredients stay unbounded); a stored running balance or daily totals (sales would block each other); only the latest snapshot (reports on older days stay slow); correcting snapshots in place (baseline rules make it easy to get wrong).
* **Consequences:** With snapshots populated, `GET /api/v1/inventory/stock` stays at 10.00 ms at both 90 and 365 days (1.00×), and a 1-day stock movement report stays at 13.07 ms / 14.51 ms (1.11× for yesterday, 13.04 ms / 14.00 ms = 1.07× for 60 days ago). New code that writes a stock movement must call `InvalidateStockSnapshots`, and a manual SQL fix must delete later snapshots. After an old receipt or production is voided, stock reads are slower for up to about 10 minutes.

---

## ADR-095: Shared money facts are defined once as read-only PostgreSQL views

* **Decision Date:** 2026-12-27
* **Status:** Accepted. Clarifies ADR-046.
* **Context:** Four core money predicates were copied across `sql/queries/*.sql`: non-voided Payments (`NOT EXISTS` over `payment_voids`, 13 copies across 10 queries after #64 and #67), completed Refunds (`JOIN refund_completions`, 17 copies across 14 queries), billable Preparation Units (`priority <> 'REMAKE'` without `preparation_cancellations`, 7 copies in `reports.sql`), and the per-Check financial breakdown (3 full copies across `checkledger.sql`, `shift.sql`, and `sales.sql`). All copies agreed, but any future correction rule risked silent drift between slices. Issue #68 required measuring `EXPLAIN (ANALYZE, BUFFERS)` query plans on realistic 3-month and 1-year histories before adopting any view, because grouped or materialized views can block early filter pushdown.
* **Decision:**
* Migration `000036_create_shared_money_views.sql` defines four read-only views with explicit column lists beside `effective_check_discounts` and `preparation_unit_discounts` (`000034`): `valid_payments`, `completed_refunds`, `billable_preparation_units`, and `check_financials`.
* `check_financials` uses correlated scalar subqueries per `checks` row (delegating to `valid_payments` and `completed_refunds`) rather than `GROUP BY` subqueries or a set-returning function. PostgreSQL pulls the view up into the caller, pushes `check_id` and `service_session_id` filters onto `checks`, and prunes unreferenced subqueries (so `GetCheckLedger` never evaluates `valid_payment_vnd`, and `GetGlobalShiftClosureBlockers` / `ListCompletedSaleSummaries` never evaluate `mismatched_voids`).
* All 19 affected queries across `checkledger.sql`, `shift.sql`, `sales.sql`, `guestorder.sql`, and `reports.sql` adopt the applicable views where plans stay at parity. Partial received-money queries (`ListGuestSessionChecksSummary`, `GetSessionHeldMoney`, and `GetGlobalShiftClosureBlockers`'s `awaiting_submission_count`) adopt `valid_payments` and `completed_refunds` directly rather than `check_financials` to avoid redundant `checks` lookups; `GetShiftReconciliationTotals` keeps separate gross-payment and void sums for immutable Shift snapshots; `LEFT JOIN` presentation queries and pending-Refund checks stay on base tables.
* **Clarification of ADR-046:** `internal/shift` reading `valid_payments`, `completed_refunds`, and `check_financials` from its own `shift.sql` queries still satisfies ADR-046. The slice imports no Sales, Preparation, or Check Ledger Go package and still derives every reconciliation term and closure blocker in its own SQL; reading shared schema views crosses no slice boundary beyond the Sales-owned tables `shift.sql` already reads.
* **Rejected:**
  * *Grouped-join `check_financials` view (`LEFT JOIN (SELECT check_id, SUM(...) GROUP BY check_id)`):* PostgreSQL cannot push correlated join keys into grouped subqueries; on `ListCompletedSaleSummaries` (page of 20) it fell back to full-table sequential scans and ran **75.9× slower at 90 days** (`77.98 ms` vs `1.03 ms`) and **370.5× slower at 365 days** (`356.00 ms` vs `0.96 ms`).
  * *Set-returning SQL function `check_financials(check_ids UUID[])`:* faster on `GetGlobalShiftClosureBlockers` at 365 days (`32.02 ms` vs `81.04 ms`), but **2.8× slower on `ListCompletedSaleSummaries`** (`2.72 ms` vs `0.96 ms` with method filter; `2.31 ms` vs `0.83 ms` without) because a multi-CTE function cannot prune unused CTEs and adds per-call custom planning overhead. Adopting one definition across all three full per-Check sites favors the correlated view so no hot read regresses.
  * *4-table `billable_preparation_units` view joining `orders`, `order_items`, and `committed_items`:* identical query plans and buffers to the 1-table view, while shadowing snapshot column names and forcing extra joins on narrower callers.
* **Consequences:** At 365 days (36,500 sales, 38,346 checks, 78,800 units, 38,457 payments), every `valid_payments`, `completed_refunds`, and `billable_preparation_units` adoption produces identical query plans and buffer counts; `GetCheckLedger` stays at `0.29 ms` / `42` buffers (`0.97×`); measured on the shipped code, `GetGlobalShiftClosureBlockers` moves from `11.35 ms` to `13.23 ms` (`+2,213` buffers) and `ListCompletedSaleSummaries` uses `9.4%` to `11.5%` fewer buffers. Edge cases for Void, Refund, Cancellation, Waste, Comp, and Remake are pinned once per view in `internal/platform/database/money_views_integration_test.go`, and a static test in `money_views_guard_test.go` blocks re-introducing raw copies in `sql/queries/*.sql`.

---

## ADR-096: One pure leaf decides whether an item can be ordered

* **Decision Date:** 2026-12-27
* **Status:** Accepted. Amends ADR-012. Amended by ADR-098 and ADR-099.
* **Context:** Catalog, guest ordering and Sales each interpreted Availability, Retirement and Modifier Group rules. The copies drifted: the staff menu offered items whose required Modifier Group was retired while the guest menu hid them and Commit refused them (#63). ADR-012 avoided importing another slice by expressing group resolution in SQL, but the rules applied to the resolved groups were still written by hand in each slice.
* **Decision:**
* `internal/orderability` is a leaf importing only the standard library and `uuid`. It resolves effective groups, reports whether an item can be ordered and why not, and validates and prices one selection. It reads no database and takes no locks.
* The staff menu, guest menu, guest submission and Commit use it. Each caller loads and locks its own facts and translates the module's reasons into its own error codes; reasons never appear in a response.
* ADR-012 stands for loading: Sales resolves effective groups in its own SQL, under ADR-015's locks, and a test pins that SQL to `orderability.EffectiveGroupIDs`. What changes is that Commit's validation and unit price come from the leaf.
* Draft edits keep their own shallower checks, because a draft may be incomplete.
* **Retired Category rule (owner decision, 2026-12-27):** When a Category is retired, items already on open drafts and pending guest rounds may still go through (Commit and draft acceptance continue to accept them). Staff and guest menus and new guest submits keep refusing them.
* **Rejected:**
  * *Sales or guest ordering importing `internal/catalog`:* breaks slice isolation.
  * *Moving Sales' group resolution to Go:* more queries on the Commit path for no gain.
  * *Leaving Commit out:* keeps two copies of the rule that fixes money.
  * *A module that loads its own facts:* callers need different locks and row sets.
* **Consequences:** A rule change is made once and tested without a database. Two menus may still present the same refusal differently (absent, or shown as sold out). The SQL group resolution remains a second expression of one function, held by its test. Commit does not load Category retirement; `TestCommitAcceptsItemInRetiredCategory` pins that behaviour.

---

## ADR-097: Report reads authorize before they parse, and the read pipeline audits every denial

* **Decision Date:** 2026-12-27
* **Status:** Accepted. Strengthens ADR-048; replaces the `ExecuteReadContext` mechanism named in ADR-086.
* **Context:** A malformed report period from an unauthorized caller must be denied and audited, not answered with a 400. Fifteen handler branches in `internal/reports` and `internal/inventory` each enforced that order with an extra read transaction, over four copies of the period parser and two validators. `command.ExecuteRead` did not audit a denial returned by a read body, so Reports rebuilt denial auditing for the shift handover.
* **Decision:**
* A report read receives its period unparsed (`period.Raw`) and runs through `period.ExecuteRead` in `internal/platform/period`, which reloads authority, verifies the capability, parses and validates the period, and only then runs the body, all in one snapshot. Handlers never parse a period.
* Other report input that can be malformed (export section, shift ID) is passed raw and parsed in the body after authorization.
* `internal/platform/period` owns the only report period parser and validator: RFC 3339 `[from, to)`, at most 366 days, and an optional `tz_offset_minutes` in [-720, 840]. Slices alias its error and map it to `400 INVALID_PERIOD`.
* `command.ExecuteRead` treats a security denial returned by the body like one from the authority reload or the required capability: under `AuditReadDenials` it writes exactly one denial event. A body returns the denial, never audits it, and never starts another pipeline read.
* **Rejected:** Keeping a pre-check per handler (each new endpoint must remember it); authorizing reports in HTTP middleware (ADR-048, and those denials are not audited); a validation hook on `ReadSpec` (report concepts in every slice's pipeline); folding in the 31-day audit, shift and sales history windows (different names, limits and error codes).
* **Consequences:** A malformed request costs one transaction instead of two. A period fault is reported before an unknown export section. Inventory's two differently worded period messages take the shared wording; codes and statuses are unchanged. A new read that decides ownership inside its body is audited without extra code. Routes behind `RequireCapability` still refuse with an unaudited 403 before any read begins.

---

## ADR-098: Draft line orderability and required-group add guards come from `internal/orderability`

* **Decision Date:** 2026-12-27
* **Status:** Accepted. Amends ADR-096.
* **Context:** ADR-096 left draft-line `available` computed in SQL (item and chosen Size only) and left `AddDraftItem` without Modifier Group checks. Retiring a required Modifier Group left open draft lines with no warning until Commit refused them, and allowed stale POS screens to add an uncommittable item (#80).
* **Decision:**
* `internal/orderability` exports `CheckGroups`, `CheckDraftGroups` and `CheckDraftLine` as pure, additive functions alongside `Check` and `Select`. On a draft line, causes that only removal can fix come first: a retired Menu Item, then a retired required group, then everything a restock or an edit can put right.
* Service Session reads (single and batched list) load raw item, size and selected-option flags in their existing queries, reuse ADR-012's batched `ListEffectiveModifierGroupsForCommit`, and run one conditional batched `ListModifierOptionsByGroupIDs` query when any active required group is present. `loadDraftItems` evaluates `CheckDraftLine` in Go, sets `available = (reason == OK)`, and translates the reason into Sales' own stable `unavailable_reason` wire codes (never exposing `orderability.Reason` directly). The SQL copies of `available` are removed.
* `AddDraftItem` and `AcceptGuestOrderRound` check effective required groups through `CheckDraftGroups` and refuse a retired required group with `409 MODIFIER_GROUP_RETIRED`, and an active one with fewer orderable options than `min_selections` with `409 MODIFIER_GROUP_UNAVAILABLE`, consistent with the Availability rule in `CONTEXT.md` and the existing `*_UNAVAILABLE` add refusals. They take no new row locks, so ADR-015's lock order is unchanged.
* Reopening a draft line, the picker leaves out Sizes and options the sellable menu no longer offers and names them, so the edit can be saved. Because that menu omits retired and switched-off choices alike, draft lines also report which chosen ones are only temporarily unavailable.
* Unfinished selections stay allowed, draft edits (quantity, size, note, modifiers) keep their shallow checks, and items of a retired Category keep ADR-096's no-blocking rule.
* **Rejected:**
  * *Extending SQL `available` with a third copy of the group algebra:* duplicates ADR-012's SQL and still cannot distinguish retirement from temporary unavailability.
  * *Allowing `AddDraftItem` when a required group is short of options only temporarily:* an item is not sellable while a required group has no valid available selection, and `AddDraftItem` already refuses `MENU_ITEM_UNAVAILABLE`, `SIZE_UNAVAILABLE` and `MODIFIER_OPTION_UNAVAILABLE`.
  * *Exposing `orderability.Reason` in JSON:* breaks ADR-096's boundary between the leaf module and slice contracts.
* **Consequences:** Single and list Session reads run one more query when drafts hold items (two more when any active required group is present) and one fewer when drafts are empty, independent of the number of sessions or lines. The POS warns staff on the realtime `catalog` refresh with the reason and, where only removal helps, a prominent remove action. A line breaking several rules reports the first one only.

---

## ADR-099: Management catalog reads expose orderability reasons, and retiring a required Modifier Group warns without blocking

* **Decision Date:** 2026-12-27
* **Status:** Accepted. Amends ADR-096.
* **Context:** ADR-096 centralized orderability rules in `internal/orderability` and kept its reasons out of HTTP responses. That left managers without an explanation when an active Menu Item disappeared from the staff menu because a required Modifier Group was retired or ran out of options, or because all Sizes were retired: the availability board copied a partial rule in TypeScript (blind to retired groups and retired Sizes), and catalog administration showed no status and stripped retired group assignments so Managers could not detach them. Retiring a required Modifier Group also gave no advance notice of the affected items.
* **Decision:**
* `internal/orderability` adds `CheckDetail(Menu) CheckResult`, returning the existing `Reason` plus the offending `GroupID` when a Modifier Group caused it; `Check(Menu) Reason` delegates to it.
* `GET /catalog/menu/availability` and `GET /catalog/menu/manage` include an optional `unorderable` object (`reason`, `group_id`, `group_name`) on each item, computed in bulk from `catalogSnapshot` with effective groups ordered by `(normalized_name, id)`. `internal/catalog` maps `orderability.Reason` explicitly into its own response strings. Error responses stay translated per caller, as in ADR-096.
* The web availability board reads `unorderable` from the API instead of re-implementing orderability rules.
* Retiring a Modifier Group that active items still require remains allowed. The retirement confirmation warns the Manager with the number of affected items, by effective-group rules (Category inheritance minus exclusions plus direct assignments), and up to three item names.
* **Rejected:**
  * *Refusing Modifier Group retirement while assigned:* forces a Manager to hunt down every Category and item before retiring a discontinued group.
  * *Returning every failing group per item:* duplicates the rule walk for little gain; fixing the first blocker reveals the next.
  * *Adding impact queries to `GET /catalog/modifier-groups`:* the admin screens already load `GET /catalog/menu/manage` in bulk.
* **Consequences:** The availability and catalog administration screens agree with the staff menu on why an item cannot be ordered, with no extra queries and one rule source. Managers detach retired groups from the item or category editor with the existing replace-set commands (ADR-059), and ordinary saves keep the retired attachments they do not touch.

---

## ADR-100: `preparation_unit_discounts(UUID[])` forces custom planning on PostgreSQL 18

* **Decision Date:** 2026-12-27
* **Status:** Accepted
* **Context:** PostgreSQL 18 caches query plans inside `LANGUAGE sql` functions as well as caller prepared statements (`pgx`'s default statement cache). Reproducing issue #82 on a single connection with `EXPLAIN (ANALYZE, BUFFERS)` showed that both the caller and `preparation_unit_discounts(UUID[])` (`000034`) switch from custom to generic plans after five executions:
  * In the caller (`ReportsGetOverviewTotals`, 90d), `sold_units` switched from a Hash Join (`1,092` buffers, `9.7 ms`) to a Nested Loop (`39,986` buffers, `15.3 ms`) — only `+5.6 ms`.
  * Inside `preparation_unit_discounts(UUID[])`, the generic plan estimated `committed_item_id = ANY($1)` as `10` rows instead of `4,720`, causing a nested loop between `check_discount_allocations` and the `ranges` CTE (`23,096` -> `73,121` buffers on 90d, `19,690` -> `73,111` buffers on 365d; `~92 ms` -> `~718 ms` on 90d). That accounted for over 90% of the regression on every 30-day report query.
* **Decision:**
  * Migration `000037_force_custom_plan_preparation_unit_discounts.sql` runs `ALTER FUNCTION preparation_unit_discounts(UUID[]) SET plan_cache_mode = force_custom_plan;`, keeping `LANGUAGE sql STABLE` and leaving the function body from `000034` unchanged.
  * The setting is scoped to the function, so callers continue to use `plan_cache_mode = auto` (including `ReportsGetShiftSalesSummary`, which reads a single shift).
  * Because `CREATE OR REPLACE FUNCTION` replaces `proconfig`, `TestPreparationCorrectionsSchemaBackfillsStandardPriority` replays `000037` after `000034` and `000036`, and any future migration replacing `preparation_unit_discounts` must preserve `SET plan_cache_mode = force_custom_plan`.
* **Rejected:**
  * *Rewriting `preparation_unit_discounts` to `LANGUAGE plpgsql` (as ADR-094 did for `inventory_stock_as_of`):* produces identical timings on 365d (`ReportsGetOverviewTotals` call 10: `56.68 ms` vs `57.33 ms`, `InventoryListGrossProfitUnits` call 10: `88.53 ms` vs `92.18 ms`), while duplicating the entire 40-line function body and needing `#variable_conflict use_column`. Because PostgreSQL 18 (required by `000028` for `uuidv7()`) caches and honors `plan_cache_mode` directly on `LANGUAGE sql` functions, `ALTER FUNCTION` is smaller and easier to verify.
  * *Setting `plan_cache_mode = force_custom_plan` on the pooled session:* forces custom planning on every query in the server (including single-row OLTP reads and `ReportsGetShiftSalesSummary`), adding unnecessary planning overhead.
  * *Rewriting `remaining_discounts` (`SubPlan 6` seq-scan of `discount_releases` on small 90d datasets):* unrelated to the generic-plan cliff; on 365d PostgreSQL already switches to `discount_release_allocation_index`, so custom 365d runs are already faster than 90d (`~57 ms` vs `~101 ms`).
* **Consequences:** All 7 callers return byte-for-byte identical result sets (verified by SHA-256 hashes of every row/column on both datasets). 1st vs 10th call medians on one `pgx` connection (warm cache, 30-day window except single-shift `ReportsGetShiftSalesSummary`; 90d: 9,000 sales, 4,500 check discounts, 335 discount releases, 5 repeats; 365d: 36,500 sales, 18,252 check discounts, 1,355 discount releases, 3 repeats before / 5 repeats after):

  | Query | 90d Before (c1 / c10) | 90d After (c1 / c10) | 365d Before (c1 / c10) | 365d After (c1 / c10) |
  |---|---:|---:|---:|---:|
  | `ReportsGetOverviewTotals` | 109.45 / 742.53 ms | 115.51 / 103.39 ms | 77.99 / 734.83 ms | 83.08 / 57.33 ms |
  | `ReportsGetServiceModeTotals` | 107.90 / 733.47 ms | 111.34 / 100.00 ms | 75.54 / 726.14 ms | 74.85 / 56.94 ms |
  | `ReportsGetOverviewDaily` | 113.21 / 860.69 ms | 112.93 / 100.04 ms | 77.23 / 717.65 ms | 80.83 / 58.54 ms |
  | `ReportsGetOverviewHourly` | 107.42 / 742.39 ms | 110.24 / 97.79 ms | 71.32 / 725.31 ms | 71.82 / 57.52 ms |
  | `ReportsGetProductUnitsBySize` | 109.95 / 744.79 ms | 111.71 / 101.96 ms | 73.31 / 716.78 ms | 75.05 / 59.81 ms |
  | `ReportsGetShiftSalesSummary` | 25.56 / 3.53 ms | 25.05 / 5.01 ms | 24.09 / 3.00 ms | 28.05 / 5.16 ms |
  | `InventoryListGrossProfitUnits` | 133.14 / 766.15 ms | 133.78 / 127.52 ms | 105.25 / 764.68 ms | 120.79 / 92.18 ms |

  On 90d, `ReportsGetShiftSalesSummary` call 10 rises slightly from `3.53 ms` to `5.01 ms` (`3.00 ms` to `5.16 ms` on 365d) from custom-planning the small single-shift array. `TestPreparationUnitDiscountsForcesCustomPlan` in `internal/platform/database/preparation_unit_discounts_integration_test.go` pins both `pg_proc.proconfig` and buffer-count equality across calls 2 and 8 on one connection without relying on wall-clock time.

---

## ADR-101: A dine-in Session may have no Table, and a draft may change mode

* **Decision Date:** 2026-12-27
* **Status:** Accepted.
* **Context:** Counter-service dine-in guests often order and pay later before choosing a seat, or sit at temporary tables that do not exist on the floor plan. Previously `StartDineInSessionHandler` required at least one Table (`ErrTableSelectionRequired`), takeaway required full payment before bar submission, and tapping the dine-in switch on a drafted takeaway navigated away to `/tables` and abandoned the in-progress items to "Đơn chờ". Meanwhile, the bar queue omitted `service_mode`, forcing KDS and printing to guess dine-in vs. takeaway from whether `table_names` was non-empty.
* **Decision:**
* Dine-in Service Sessions may start, submit unpaid rounds, collect payment, and close with zero Table assignments (`table_ids: []`). `ErrTableSelectionRequired` / `DINE_IN_TABLE_SELECTION_REQUIRED` is removed; empty lists remain `[]` in responses, fingerprints, and audit details. Tables can be assigned or changed at any time while the Session is active.
* `PUT /sales/service-sessions/{id}/service-mode` (`SetServiceModeHandler`, capability `sales.operate`) switches an active Session between `DINE_IN` and `TAKEAWAY` while it has no Check (in any state) and no Order, preserving Service Number, draft items, quantities, notes, and discounts. Switching to `TAKEAWAY` releases any held Table assignments. Once any Check or Order exists, mode changes are refused with `409 SERVICE_MODE_LOCKED` (`ErrServiceModeLocked`), because Check settlement rules, bar submission preconditions (takeaway must settle before submit; dine-in may submit unpaid), and Order/Preparation state depend on a fixed mode.
* Setting the same mode is an idempotent no-op returning `200` with no audit event.
* `QueueUnitResponse` carries `service_mode` from `service_sessions.service_mode`, and KDS/printing read `service_mode` directly instead of inferring it from `table_names`. On the POS, the mode switch acts on the current order in place, Table selection is an optional picker on dine-in orders with a warning reminder, and the floor view surfaces active tableless dine-in Sessions oldest first. Mode names in Vietnamese copy are unified to "Tại chỗ" and "Mang về".
* **Rejected:** Adding a separate "Khách chưa có bàn" floor button plus a takeaway-conversion dialog (adds two entry points for one concept); requiring a Table before payment or introducing a "temporary table" entity (too late or forces a false choice for overflow seating); allowing mode changes after a Check or Order exists (would let committed Checks bypass takeaway pre-payment or leave bar tickets contradicting the Session's mode).
* **Consequences:** Staff never pick a false Table or retype an order when guests sit after ordering or use temporary seating. Because a tableless dine-in Session leaves physical Tables free on the floor plan, guest QR orders at a later-chosen Table remain separate Sessions until staff assign the Table or merge them, so the floor view keeps a reminder strip for tableless dine-in orders.

---

## ADR-102: Manual discounts extend the Check discount pipeline, and Service Sessions carry a single Order Note

* **Decision Date:** 2026-12-28
* **Status:** Accepted. Extends ADR-092 and ADR-093.
* **Context:** Cashiers needed to apply ad-hoc line and bill discounts at the counter (for example, hospitality discounts for regulars or friends of the owner) without creating a Promotion Campaign, and to attach a whole-order note to a Service Session. The Promotion Campaigns design (`2026-12-27-promotion-campaigns-design.md`) had originally deferred manual cashier discounts as a non-goal. Building a parallel adjustment system or mutating Menu Prices would duplicate split/merge/cancellation/comp/refund logic and lose menu-price truth (ADR-053, ADR-092, ADR-093).
* **Decision:**
* **Extend `check_discounts`, `check_discount_allocations`, and `discount_releases`:** Rather than adding a parallel adjustment mechanism or mutating Menu Prices, manual discounts reuse the existing discount allocation pipeline (ADR-092) and keep `internal/checkledger` as the sole writer of Check charges, discount rows, lock timestamps, adjustments, releases, and settlements (ADR-093).
* **Four-step stacking order in `internal/discount`:** Discounts evaluate in fixed order: (1) best eligible automatic `ITEM` Promotion, (2) manual line discount on the line's per-unit remainder, (3) best eligible automatic `BILL` Promotion (with bill-total bounds still tested on menu-price Subtotal so manual discounts cannot disqualify a Promotion), and (4) manual bill discount(s) on the bill remainder. Percentage discounts round up to the next 1.000đ (per unit for lines, once for the bill), fixed amounts are unrounded (per unit for lines), and every step is capped at the remaining amount.
* **Intent vs. snapshot storage (migration `000040_add_manual_discounts.sql`):** `manual_discounts` stores mutable/durable intent targeting exactly one of `draft_item_id`, `order_draft_id`, `committed_item_id`, or `check_id` (`num_nonnulls = 1`, unique partial indexes on the first three, non-unique index on `check_id` so merged Checks can retain multiple bill rows). Attaching line intent to `committed_items` preserves it through Check split and merge. `check_discounts` adds `source` (`PROMOTION` / `MANUAL`), allows null `promotion_id` and `campaign_id` when `source = 'MANUAL'`, and snapshots `reason`, `staff_identity_id`, and `entered_at` with a mutual-exclusivity `CHECK` constraint so reports and history read `check_discounts` only. `order_draft_items` adds `discount_key` to the composition unique index so lines carrying a manual discount never silently merge with undiscounted or differently discounted identical items.
* **Fixed customer-facing display names and privacy:** `check_discounts.promotion_name` stores the fixed display names `"Giảm giá"` (line) and `"Chiết khấu đơn"` (bill). `reason` is stored in a separate column and is never printed on customer pre-checks/receipts or returned by Guest QR endpoints. The POS cashier UI displays `"Giảm tay"` / `"Chiết khấu đơn"` with full edit controls.
* **Authorization, reason, locking, and zero-Check settlement:** Manual discount commands require `sales.operate` only (no Manager PIN, cap, or approval gate). Setting a manual discount requires a trimmed 1–200 character `reason` (clearing requires none). Discounts are editable on drafts and unlocked Checks (including submitted dine-in items); the Check locks permanently at the first Payment or zero-balance settlement (`409 CHECK_DISCOUNTS_LOCKED`). Items committed onto an already-locked Check may still carry a line discount entered on the draft. Any manual discount that reduces an open Check to 0đ settles and locks it permanently (cannot reopen) and therefore requires `confirm_zero: true` (`409 DISCOUNT_ZERO_UNCONFIRMED`); it is also refused while an Order Draft still targets that Check (`409 DISCOUNT_WOULD_CLOSE_PENDING_BILL`). A draft targeting an open Check refuses draft-level bill discounts (`409 DRAFT_DISCOUNT_TARGETS_CHECK`); a draft bill discount conflicting with the target Check at Commit fails with `409 DRAFT_DISCOUNT_CONFLICT`.
* **Split and merge total-VND invariance:** In `internal/checkledger` (`ShareBillDiscounts` / `AbsorbBillDiscounts`), manual line discounts move with their Committed Item. Splitting to `NEW_CHECK` copies `PERCENT` bill discounts to both Checks; every other split (any `FIXED` row, or splitting into an existing Check) shares the pre-split applied VND amount as `FIXED`, in proportion to each side's value after every other discount so neither share can exceed what that side has left (remainder stays on source) and freezes pre-existing destination bill discounts to `FIXED`. Merging Checks or Sessions (unlocked) preserves every bill discount row as `FIXED` equal to its pre-merge applied VND amount, keeping each row's original `reason`, `staff_identity_id`, and `entered_at`. Locked Session merges copy discount rows unchanged.
* **Audit and reporting:** Manual discount mutations emit `MANUAL_DISCOUNT_SET` and `MANUAL_DISCOUNT_REMOVED` with actor, old/new values, and reason. Revenue, shift, gross profit, and Excel reports count manual discounts inside total discount so `net = gross − discount − comp` stays unchanged. `GET /api/v1/reports/promotions` and `GET /api/v1/reports/shifts/:shiftId/detail` add a `manual_discounts` section grouped by `check_discounts.staff_identity_id` (the staff member who entered the discount, not the cashier who collected Payment), reporting completed `bill_count` and net `discount_vnd` after cancelled-unit releases. Promotion totals and `no_promotion_*` summaries consider `source = 'PROMOTION'` only.
* **Order Note on `service_sessions` (migration `000041_add_service_session_order_note.sql`):** `service_sessions.order_note` stores an optional trimmed 1–200 rune note edited via `PUT /api/v1/sales/service-sessions/:id/note` (`ORDER_NOTE_SET` audit event, blank clears to `NULL`). It remains editable until the Session closes, including after Payment, does not auto-reprint kitchen tickets, and concatenates survivor-first (truncated to 200 runes) on Session Merge. It appears on POS, pending orders, KDS (queue read from `service_sessions`), kitchen tickets, and Completed Sale history, and is excluded from customer pre-checks/receipts and Guest QR.
* **Rejected:**
  * *Parallel manual-adjustment table and pipeline:* would duplicate split, merge, cancellation, comp, and refund math already centralized in `internal/discount` and `internal/checkledger`.
  * *Mutating Menu Prices:* loses menu-price truth and breaks snapshot immutability (ADR-092).
  * *Manager PIN / cap / separate discount permission:* explicitly excluded by the owner; `sales.operate` with mandatory reason and staff-attributed audit/reporting provides accountability without slowing counter service.
  * *Printing `reason` or `order_note` on customer slips or exposing them to Guest QR:* both are internal operational/staff notes.
  * *Reporting manual discounts under the collecting cashier or mixing them into Promotion totals:* misattributes who granted the discount and obscures Campaign ROI.
* **Consequences:** All existing charge invariants, net refund rules, and lock orders (`Check → Session → Shift` for Check commands; `Session → Draft → Checks` for Commit) remain intact. Merging Checks can produce multiple bill rows on one Check, each attributed to its original staff member and reason; entering a new bill discount on that Check replaces all of them. Staff-facing and customer-facing views cleanly separate internal reasons/notes from printed labels (`"Giảm giá"`, `"Chiết khấu đơn"`).

---

## ADR-103: A native Android client for the cashier

* **Decision Date:** 2026-12-28
* **Status:** Accepted.
* **Context:** The cafe intends to use an Android tablet as its cashier POS station. The web app already covers every screen and runs in a tablet browser, but a browser engine consumes significant RAM on low-cost tablets and is less reliable for talking to local peripherals such as thermal printers and cash drawers.
* **Decision:**
* Build a native Android POS client (`apps/android`, Kotlin + Jetpack Compose + Material 3, `minSdk 24`, `targetSdk 37`, no Google Play Services) scoped to the cashier station only. Part 1 covers server connection, PIN sign-in and lock, takeaway orders, cash payment, and pending takeaway orders; dine-in/VietQR (Part 2), Sales Shift management (Part 3), and peripherals (Part 4) follow in separate specs.
* Keep the Core POS server authoritative with no offline write queue: every mutation carries a UUIDv7 `request_id`, retries only cover idempotent requests, and no sale state machine lives on the device.
* Make **no server changes** for Part 1; the app consumes the existing `/api/v1` endpoints, `/health`, and `/media/catalog/`.
* Keep the web app as the permanent home for everything outside cashier checkout: menu, staff and promotion management, inventory and recipes, reports, the KDS (Preparation Queue), sales history, and audit.
* Widen the `CONTEXT.md` definition of Supported POS Client to include the native Android POS app while preserving individual PIN authentication, no device trust, and no offline transaction queue.
* **Rejected:** Wrapping the web app in a WebView shell (would reuse every screen, but still runs a browser engine on low-RAM hardware, defeating the primary reason for a dedicated Android app).
* **Consequences:** The cashier station can run within a tight RAM budget (target PSS < 250 MB) and is ready for direct peripheral integration in Part 4 without maintaining a second full admin/KDS client. Features must stay strictly in sync with server projections and error codes, and every dependency must remain compatible with `minSdk 24` and AOSP without Google Services.
