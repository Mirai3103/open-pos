# Design Specification: Service Session operations (BA-5)

**Status:** approved (2026-12-12)
**Ticket:** [Backend alignment, BA-5](../../backlog/backend-alignment.md)
**Packages:** `internal/sales`, one migration, `sql/queries/sales.sql`,
`web/src/features/tables`, `web/src/features/pos`, `CONTEXT.md`, `spec/decisions.md`

---

## 1. Purpose

Three things staff cannot do today.

1. **Gộp bàn.** A large group does not fit one table, so they sit across several. Often
   the first few arrive, sit at Bàn 3 and order; the rest arrive, sit at Bàn 4, staff
   open a second Session and that table orders too; then the tables are pushed together
   and the group wants one bill. Opening one Session on several Tables already works
   (`PUT /sales/service-sessions/{id}/tables`), but nothing joins two Sessions that both
   have rounds, Orders and a Check.
2. **Hủy đơn.** The POS button is disabled (`draft-panel.tsx`); staff delete items one by
   one, and an unwanted takeaway Session has no way to end from the POS.
3. **A stuck extra round.** A Session that already has an Order can hold a committed
   round whose Submit keeps failing. Phase 08 deliberately left it out (its non-goal,
   recorded for BA-5): Cancel Awaiting Submission and Abandon only handle a Session
   with no Order.

### Goals

1. **Session Merge:** absorb one active dine-in Service Session into another. Everything
   the absorbed Session ordered, sent to the bar and owes continues under the surviving
   Session, its Tables join the survivor, and the group pays one bill.
2. **Hủy đơn** on the POS in one action: end an unwanted takeaway, or empty a seated
   table's current round without losing the table. A separate **Hủy bàn** ends a seated
   table that has sent nothing and paid nothing.
3. **Withdraw an unsubmitted round** from a Session that has an Order, recording why, so
   the Session can order again and close.

### Non-goals

- **Tách món** (moving Committed Items to another Table's Session). Dropped
  2026-12-12: the cafe has no real case for it.
- **Undoing a Session Merge** or splitting a Session in two. A mistaken merge leaves the
  money exact; the group simply pays one bill. The confirmation step (§7.1) is the guard.
  Revisit only if mistaken merges turn out to be common.
- Merging takeaway Sessions, or a takeaway into a dine-in Session.
- Merging three or more Sessions in one command. Merge twice.
- Combining two editable drafts. The absorbed table's unsent items are sent or cleared
  first (§4.2).
- A POS flow for a Session that holds money but has no Order (Phase 08's Cancel → Refund
  → Abandon). Hủy đơn stays disabled there (§5).
- Rewriting the Service Number stored on existing Preparation Units (§4.4).

### Anti-goals

The work fails, even if it runs, if any of these happens:

- The merged bill differs by a single dong from what the two Sessions owed.
- A Payment, Committed Item, price, Charge Adjustment amount or Refund is edited.
- Work already on the KDS disappears, is duplicated, or stops counting toward closure.
- A merged Session blocks Shift closure, or the absorbed Session can still take orders
  or payments.
- After a normal merge the POS shows two open Checks and refuses to collect.

---

## 2. Approaches considered

1. **Reparent into the surviving Session (chosen).** In one transaction, the absorbed
   Session's drafts, Orders and Checks change their `service_session_id` to the
   survivor; its open Check folds into the survivor's open Check; its Tables move over;
   it ends as `MERGED`, and an append-only Session Merge record keeps what came from
   where. Every existing reader (Session projection, KDS, Session closure, Completed
   Sale, pending orders, Shift blockers) works unchanged. The cost is that the "which
   Session" column on old Orders and Checks is rewritten, so their origin lives in the
   Session Merge record. No money fact changes, and 5C's Check merge already moves
   Charge Allocations between Checks.
2. **Link without moving.** The absorbed Session points at the survivor and no row
   changes. Every reader, now and in every later feature, has to learn "this Session
   plus the Sessions merged into it": projection, KDS (another slice), closure,
   Completed Sale, reports. Many times the work and easy to get wrong.
3. **Merge only the bills.** Move the absorbed Check's charges to the survivor and leave
   two Sessions. The absorbed table still shows as a separate party and ends as a 0đ
   sale. It does not match "one group". Dropped.

The user chose approach 1 on 2026-12-12.

---

## 3. Domain language

Add to `CONTEXT.md`:

> **Session Merge**:
> The recorded absorption of one active dine-in Service Session into another when two
> parties become one: the absorbed Session's rounds, Orders, Checks and Tables continue
> under the surviving Session, and the absorbed Session ends without a Completed Sale.
> _Avoid_: Check merge, Cancellation, Abandoned Checkout, moving items between tables

Amend **Service Session**: "…until staff explicitly close it, or until a Session Merge
absorbs it into another."

"Hủy đơn" is a UI label, not a domain term: it maps to Abandon Checkout or to clearing
the Order Draft (§5).

---

## 4. Session Merge

### 4.1 Command

`POST /sales/service-sessions/{id}/merge`

```json
{ "request_id": "uuid", "into_service_session_id": "uuid" }
```

`{id}` is the **absorbed** Session (Bàn 4), `into_service_session_id` the **surviving**
one (Bàn 3). It requires `sales.operate` and no Manager Approval: no amount changes.
Idempotent on `request_id`; the fingerprint is the two Session ids. It returns the
surviving Session's projection.

### 4.2 Preconditions

Checked on locked rows, in this order of reporting:

| Rule | Error code |
| --- | --- |
| Both Sessions exist | `SERVICE_SESSION_NOT_FOUND` (existing) |
| The two ids differ | `SESSION_MERGE_SAME_SESSION` |
| Both are `ACTIVE` | `SERVICE_SESSION_CLOSED` (existing) |
| Both are dine-in | `SESSION_MERGE_DINE_IN_ONLY` |
| Both belong to the open Sales Shift | `OPEN_SHIFT_REQUIRED` (existing) |
| The absorbed Session's editable draft has no items | `SESSION_MERGE_DRAFT_PENDING` |
| The absorbed Session has no committed round without an Order | `SESSION_MERGE_ROUND_UNSUBMITTED` |
| Neither Session is in Phase 08 recovery: no Order, and either Awaiting Submission or holding a `CANCELLED` draft | `SESSION_MERGE_RECOVERY_PENDING` |
| Neither Session's **open** Check carries a Payment | `SESSION_MERGE_OPEN_CHECK_PAID` |

A `CANCELLED` draft in a Session that has an Order is a withdrawn round (§6). It is
harmless and does not block a merge; it is reparented like any other draft. The recovery
rule applies to **both** Sessions. Merging would give an orderless Session in recovery an
Order, and that would silently move it from ADR-066's rules (refund, then Abandon) to
ADR-072's. Staff finish the recovery first.

The surviving Session may hold an editable draft or an unsent round of its own: those
are untouched. A paid open Check is reachable only after a Payment Void reopens one (the
web collects the full balance), so refusing it costs little and keeps a partly paid
Check from silently growing. Settled Checks are fine (§4.3).

### 4.3 Effects

One transaction:

1. **Drafts.** The absorbed Session's empty editable draft, if any, is deleted. It has
   no Committed Items, and keeping it would collide with the survivor's
   one-editable-draft-per-Session index. Every other draft of the absorbed Session
   (committed, with its Order) is reparented to the survivor.
2. **Orders.** Reparented to the survivor. Their Preparation Units and Order Items
   follow through the Order.
3. **Checks.** Every absorbed Check is reparented. Then each absorbed `OPEN` Check folds
   into the survivor's current open Check (the one `CURRENT_UNPAID` would pick):
   - its Charge Allocations move by id. They never combine, because the two Sessions'
     Committed Items are disjoint;
   - its `LIVE_CHECK` Charge Adjustments (Cancellation, Comp, Withdrawal) are repointed
     to the survivor Check together with the allocations they name, so a Bàn 4 that
     already cancelled a drink can still merge;
   - the survivor's stored charge rises by the absorbed Check's stored (net) charge;
   - the absorbed Check becomes `MERGED` with `merged_into_check_id`, exactly as 5C's
     Check merge leaves one.

   If the survivor has no open Check, the absorbed Session's most recent open Check
   simply stays open under the survivor, and any other absorbed open Checks fold into
   it. Settled, merged and abandoned Checks are reparented unchanged, Payments and
   Refunds included. The result: at most one open Check from the merge, and the totals
   add up exactly.
4. **Tables.** The absorbed Session's held Table Assignments are released, and those
   Tables are assigned to the survivor, unless the survivor already holds them, with
   sequences continuing. The usual per-Table `TABLE_ASSIGNMENT_RELEASED` and
   `TABLE_ASSIGNMENT_CREATED` events are written. Availability is not rechecked: the
   Tables are already occupied by this party.
5. **Absorbed Session.** State becomes `MERGED` (a new terminal state; the
   `service_session_state_valid` constraint gains it), with
   `merged_into_service_session_id`.
6. **Session Merge record.** One append-only row: absorbed and surviving Session ids,
   the absorbed Session's Service Number, Sales Shift, actor, Staff Access Session,
   occurred-at, and the ids of the moved drafts, Orders and Checks and of the folded
   Checks. This record is what Phase 09 history reads to know an Order's original
   table.
7. **Audit Event** `SERVICE_SESSION_MERGED`, with the two Session ids, the Session Merge
   id, the folded and moved Check ids, the moved Order ids and the survivor's open-Check
   charge after the merge.

### 4.4 What changes for everything else

- **KDS.** Units of Bàn 4's Orders now show the survivor's Tables ("Bàn 3, 4"), which
  the preparation queries already read through the Order's Session. They keep the
  Service Number stored on the unit at Submit. It is a snapshot owned by
  `internal/preparation` (ADR-024), and the table label is what staff go by for dine-in.
- **Session closure** of the survivor requires the absorbed work too, unchanged rules.
  The survivor closes into one Completed Sale.
- **Shift closure.** `MERGED` is terminal and blocks nothing.
- **The absorbed Session** rejects every later command with `SERVICE_SESSION_CLOSED`.
  Its projection shows `state: "MERGED"` and `merged_into_service_session_id`, so a
  device still showing Bàn 4 can follow it.
- **Transfer Reference.** The folded Check's reference retires with it. The survivor's
  open Check keeps its own, which is what the payment sheet shows.

### 4.5 Locking

The command touches two Sessions and their Checks. It takes the Shift, then both
Sessions in sorted id order, then drafts, then Checks, following ADR-031's window as
Abandon does. The builder must prove it against a concurrent Payment, Commit and
Cancellation on either Session: the expected outcome is the usual 40P01-and-clean-retry
contract, never a partial merge.

---

## 5. Hủy đơn

Two buttons, so that on a seated table "Hủy đơn" never loses the table (decided with the
user 2026-12-12):

| Screen | Button | What it does | Command |
| --- | --- | --- | --- |
| Takeaway, drafting (`DraftPanel`) | **Hủy đơn** | ends the takeaway Session | existing Abandon Checkout, reason `CUSTOMER_REQUEST` |
| Takeaway, committed but unpaid (`CheckPanel`, customer walked away) | **Hủy đơn** | ends the takeaway Session and abandons its open Check | existing Abandon Checkout, reason `CUSTOMER_LEFT` |
| Dine-in, drafting (`DraftPanel` in dine-in mode) | **Hủy đơn** | empties the editable draft; the table stays open, sent rounds stay | new Clear Order Draft |
| Dine-in, no Order and no money (`DineInPanel`: wrong table, party changed its mind) | **Hủy bàn** (separate button) | ends the Session and frees its Tables | existing Abandon Checkout, reason `CUSTOMER_REQUEST` |

Takeaway Hủy đơn and dine-in Hủy bàn show only when the Session has no Order and holds
no money. "Holds no money" is what Abandon already enforces: valid Payments equal
completed Refunds and no Refund is pending. A takeaway that holds money without an Order
keeps the button disabled, with a tooltip to refund first (non-goal). Dine-in Hủy đơn
shows whenever the editable draft has items, whatever the Session's Orders.

**Clear Order Draft:** `POST /sales/service-sessions/{id}/draft/clear` with
`{ "request_id" }`, `sales.operate`. It removes every item, with its options, from the
Session's editable draft. The draft stays `EDITABLE` and empty, so it neither blocks nor
needs a new round. An already empty draft is a no-op that returns 200 and writes no
audit, as BA-6's no-op update does. Otherwise it writes one `ORDER_DRAFT_CLEARED` event
with the removed item ids and count. No editable draft returns the existing
draft-not-editable error.

Each action asks for confirmation once: "Hủy đơn #007?" for takeaway, "Xóa các món
đang soạn?" for dine-in Hủy đơn, and "Hủy bàn 4? Bàn sẽ được trả trống." for Hủy bàn.

---

## 6. Withdraw an unsubmitted round

`POST /sales/service-sessions/{id}/withdraw-round` with Phase 08's body
`{ request_id, reason, note }` and its reason catalog. `sales.operate`; no Manager
Approval, as with Cancel Awaiting Submission.

- **Precondition:** the Session is `ACTIVE`, has at least one Order, and holds a
  committed draft without an Order. Otherwise `NOTHING_TO_WITHDRAW`. A Session with no
  Order keeps using Phase 08's commands.
- **Effect:** the same as Cancel Awaiting Submission, paid or not. One Withdrawal Charge
  Adjustment per allocation of that draft, each Check's charge lowered and settled if
  now covered, and the draft marked `CANCELLED`. If the round was paid, the money is now
  owed back through the existing Refund. The builder should share the code with
  `applyCancelAwaitingSubmission` rather than copy it.
- **Two rules change** (new ADR, §8):
  - `FindBlockingDraft`: a `CANCELLED` draft blocks a new round only in a Session with
    no Order. ADR-066's reason (an orderless Session must be abandoned, not re-ordered)
    does not apply once an Order exists.
  - Session closure: Committed Items whose allocations were all withdrawn do not count
    as unsubmitted.
- **Audit Event** `ROUND_WITHDRAWN`, shaped like `AWAITING_SUBMISSION_CANCELLED`.

---

## 7. Web

### 7.1 Gộp bàn (POS dine-in header)

**Gộp bàn** sits beside **Đổi bàn** in the dine-in header on the POS. This changed from
"on the Table card" while planning, 2026-12-12. The cashier is already on Bàn 4's screen
when the party asks to join, Đổi bàn already lives there, and a Table card opens the POS
directly with no action menu. The dialog lists every other active dine-in Session by its
table label, round count (its Orders) and open-Check total:

```
Gộp Bàn 4 vào bàn nào?
 [Bàn 3 · 2 đợt · 185.000đ]   [Bàn 7 · 1 đợt · 60.000đ]
                       [Hủy]  [Xác nhận gộp]
```

Confirming shows the guard sentence, "Gộp **Bàn 4** (1 đợt · 60.000đ) vào **Bàn 3**
(2 đợt · 185.000đ)?". The server decides eligibility. Each §4.2 code gets a Vietnamese
message in `error-messages.ts`, for example `SESSION_MERGE_DRAFT_PENDING` → "Gửi bếp
hoặc xóa món đang soạn ở Bàn 4 trước".

### 7.2 POS

- **Hủy đơn** and **Hủy bàn** appear on the screens §5 names, and each calls its
  command.
- **Withdraw round:** when a dine-in round is committed but unsent and Submit has
  failed, the dine-in panel offers "Bỏ đợt chưa gửi bếp" beside the retry, with the
  reason picker. A paid round shows that a refund is now due.
- **Followed merge:** when the polled Session comes back `MERGED`, the POS switches to
  `merged_into_service_session_id` with a toast, "Bàn 4 đã gộp vào Bàn 3".

### 7.3 Client

Regenerate the Orval client after the backend lands.

---

## 8. Decision record

- **ADR-071: Session Merge reparents the absorbed Session's work.** Approach 1 and its
  trade-off; adjustments follow their allocations; one open Check after a merge; no
  undo; the Preparation Unit Service Number snapshot is not rewritten.
- **ADR-072: A withdrawn round blocks new rounds only in an orderless Session.** It
  narrows ADR-066's blocking consequence and states the closure rule for withdrawn
  Committed Items.

---

## 9. Tests

Integration tests against the PostgreSQL template:

- A merge of two sessions with rounds, Orders, units in mixed states and one open Check
  each leaves exactly one open Check whose charge is the exact sum, with every
  allocation and Order under the survivor, the absorbed Session `MERGED`, Tables moved,
  and one Session Merge row plus its Audit Events.
- An absorbed open Check with a Cancellation merges, and its adjustment follows its
  allocation.
- A settled absorbed Check moves unchanged with its Payments.
- Every §4.2 rejection, including recovery on the survivor side. A Session that
  withdrew a round still merges.
- Replay with the same `request_id` returns the same result; a new request against the
  absorbed Session is `SERVICE_SESSION_CLOSED`.
- The survivor then closes into one Completed Sale, and the Shift closes.
- Concurrency: merge against a Payment, a Commit and a Cancellation on either Session.
- Clear Order Draft: items removed, no-op on an empty draft, refused without an
  editable draft.
- Withdraw round: unpaid and paid, a new round opens afterwards, the Session closes, and
  an orderless Session is refused.

Web unit tests for which button shows on each §5 screen and which command it runs, the merge dialog, the error messages, and
following a `MERGED` Session.

---

## 10. Delivery

One branch and one pull request, one commit per task: the backend (migration, Session
Merge, Clear Order Draft, Withdraw Round, ADRs and `CONTEXT.md`), then the regenerated
client and the web. UAT on the dev stack: merge two ordered tables, pay once, close; Hủy
đơn on a takeaway and on a dine-in round; withdraw a stuck round.

---

## 11. Left to the builder

- The Session Merge record's exact shape: a row with id arrays, or a row plus child
  rows.
- Route and handler file names inside `internal/sales`.
- Whether Withdraw Round is a new handler over shared helpers or a widened Cancel
  Awaiting Submission, as long as the HTTP contract above holds.
- How to make a submit failure reproducible in the stuck-round test.
