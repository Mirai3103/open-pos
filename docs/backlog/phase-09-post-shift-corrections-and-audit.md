# Phase 09: Post-Shift corrections and Audit history

**Status:** 09a delivered (2026-12-13), UAT passed (2026-12-13); 09b ready-for-design
**Blocked by:** none
**Source:** cafe-pos `.scratch/opening-day-pos-v0/issues/14-record-post-shift-corrections-and-audit.md`

**What to build:** Let a Manager append bookkeeping corrections after Shift closure
and inspect the complete business audit trail without rewriting the Shift, Completed
Sale, original Payment, or role-based privacy rules.

The phase is split. **09a**, the two read surfaces, is delivered; its design is
[the 09a spec](../superpowers/specs/2026-12-13-phase-09a-sales-history-and-audit-design.md).
**09b**, the Post-Shift Payment Correction record, its reason catalog and Manager
Approval, is ready for design and keeps this ticket open. Phase 10 stays blocked by
09b.

## Already present in Go

- **`audit_events` exists and every mutation already writes to it** in the same
  transaction as its business effect. This phase adds a read surface over facts that
  are already being recorded, not a new recording mechanism.
- **Post-sale corrections already exist and are already additive.** Phase 6C
  introduced `POST_SALE` charge adjustments linked to a Completed Sale, and ADR-041
  fixes the rule that a Completed Sale snapshot is never rewritten. That is the same
  principle this phase extends to Payments.
- **Refund already reaches post-sale capacity.** A Manager-approved Refund can
  already allocate against post-sale correction capacity without reopening a Service
  Session (ADR-042).
- **Role-based projection discipline is established.** The Preparation Queue is
  already proven free of financial leakage, and Phase 6C routes already keep
  credentials out of persistence, responses, audits, and logs. The privacy criteria
  below extend an enforced pattern.
- **Single-action Manager Approval** (ADR-009) supplies the approval mechanism.

## 09a (delivered): Sales history and Audit history

Design: [Phase 09a spec](../superpowers/specs/2026-12-13-phase-09a-sales-history-and-audit-design.md);
recorded in ADR-073. UAT passed 2026-12-13:
[report](../reports/phase-09a-uat-report.md).

- [x] A Manager can inspect complete authorized Audit Events by business identity
      (the sale's Service Number), actor, time, event type and area, and open a
      sale's whole Session history including any Session merged into it. The related
      correction chain arrives with 09b.
- [x] Cashier and Barista history queries return only the operational and
      current-Shift information allowed by their capabilities. A Cashier reads the
      current-Shift Completed Sales list; a Barista's operational history is the KDS.
- [x] PIN values, QR sender identity, and financial fields forbidden to Barista never
      appear in audit responses for those callers. The audit read is Manager-only and
      returns `details` verbatim, which ADR-048 and ADR-070 keep free of PINs and
      credentials; the Completed Sales and KDS projections carry no credential.
- [x] Integration tests demonstrate authorization, filtering and role-specific
      projections: `internal/audit` (capability refusal, window rules, actor, area
      and event-type filters, Session scope across merges, keyset cursor) and
      `internal/sales` (Manager window, Cashier current-Shift scope, Barista denial).
      Correction chains and immutable prior correction records are 09b's tests.
- [x] Manager history interface demonstrates the same: `/history` with "Đơn đã bán"
      and "Nhật ký", the sale detail's "Xem nhật ký của đơn này", and no "Lịch sử"
      entry for a Barista, with `/history` redirecting to `/no-access`.

## 09b (ready-for-design): Post-Shift Payment Correction

- [ ] A Manager can append a Post-Shift Payment Correction that links the erroneous
      Payment, its replacement when applicable, and any unresolved difference.
- [ ] A Post-Shift Payment Correction does not reopen or rewrite the original Sales
      Shift and does not pretend to move money in the current Shift.
- [ ] Later Refunds and corrections link to the immutable Completed Sale and source
      Payment without reopening the Service Session.
- [ ] Manager Approval and one immutable Post-Shift Payment Correction reason —
      `DUPLICATE_PAYMENT`, `WRONG_AMOUNT`, `WRONG_METHOD`,
      `PAYMENT_RECORDED_IN_ERROR`, or `OTHER` — are required for each correction;
      `OTHER` requires a note.
- [ ] Audit Events preserve actor, target, business meaning, correction reasons,
      before and after facts, initiator, and approver where applicable.
- [ ] Concurrent or repeated correction requests cannot duplicate replacement effect
      or mutate a closed snapshot.
- [ ] Integration tests demonstrate correction chains and immutable prior records.
- [ ] The Manager history interface shows a correction and the chain it links.

## Design notes carried from the source

Phase 6C deliberately excluded "Payment Void after Service Session closure, even
when the original Shift remains open," on the grounds that it needs a post-sale
replacement-Payment design. That design belongs to 09b.

The audit read surface is the first query in the system whose result shape depends
on the caller's role rather than only on authorization pass or fail. The
specification had to fix whether that is one projection with fields elided or
distinct per-role projections, because a leak here is a privacy defect rather than a
bug. ADR-073 answers it: the audit read has one caller role and one projection, and
each other role has its own already-scoped operational surface.

## Read first

[`docs/domain-rationale/06-define-payments-shifts-and-reconciliation.md`](../domain-rationale/06-define-payments-shifts-and-reconciliation.md)
draws the boundary this phase implements: a real current-Shift Payment, Refund, or
Cash Movement affects that Shift's reconciliation, while a bookkeeping-only
post-Shift correction does not. It also places a later exceptional Refund in the
currently open Shift while linking the Payment and Completed Sale from the earlier
one. [`08-define-staff-permissions-and-audit.md`](../domain-rationale/08-define-staff-permissions-and-audit.md)
covers the audit trail and per-role visibility.

## Open questions

None blocking.
