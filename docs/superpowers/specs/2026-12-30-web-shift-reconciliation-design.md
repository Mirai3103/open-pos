# Web Shift Reconciliation Consolidation — Design Specification

- **Date:** 2026-12-30
- **Status:** Accepted (worker-delegated; issue #98)
- **Scope:** `apps/web/src/features/shift/**` and its tests. One unavoidable import-path update in `apps/web/src/features/reports/components/shift-detail-drawer.tsx` follows the deleted `discrepancy.ts`. No server, Android, guest, or other feature changes.
- **Constraints already settled:** ADR-053 (server state stays in React Query), ADR-086 (Manager vs Cashier handover authorization), ADR-088 (printing builders stay separate), no new dependencies, no backend changes.

---

## 1. Intent & Why

Shift Reconciliation rules are currently scattered across four tiny `lib/` files and five UI views, with unsafe casts around the untyped `ShiftCurrentShiftResponse`, inconsistent VND parsing, an inverted dialog import, and source-text tests that assert implementation details instead of behavior.

Re-verified at HEAD `684d3853`:

| Friction | Evidence at HEAD |
|---|---|
| Four ultra-shallow `lib/` modules | `shift-view-state.ts` (4L), `denomination.ts` (16L), `discrepancy.ts` (55L), `commands.ts` (83L) |
| Inverted dialog seam | `open-shift-dashboard.tsx` (657L) imports `CashCountEntrySection` and `useCashCountEntry` from sibling `cash-count-dialog.tsx` (451L); `cash-count-dialog.tsx` carries 8 `oxlint-disable react/only-export-components` directives |
| Untested closure & reconciliation rules | `close-shift-dialog.tsx` (320L, 0 tests) embeds `needsCashRecount`, `needsQRRecheck`, `OTHER` note validation, and non-`OTHER` note stripping inline; `closing-reconciliation-view.tsx` (232L) embeds `canPrintHandover` and latest-QR fallback inline |
| Unsafe casts & drifting VND parsing | 3 `rawShift as unknown as ...` casts at `open-shift-dashboard.tsx:509`, `closing-reconciliation-view.tsx:39`, `close-shift-dialog.tsx:38`; raw `parseInt` at `cash-movement-dialog.tsx:62`, `qr-observation-dialog.tsx:50-51`, `open-shift-dialog.tsx:38` without `Number.isSafeInteger` |
| Source-text tests | `readFileSync` assertions in `shift-components.test.ts:109-116`, `qr-observation-dialog.test.ts:10-32`, and `cash-count-dialog.test.tsx:143-153` |

The aim is one pure, in-process Shift Reconciliation module that owns the domain rules, plus a clean component seam for cash-count entry. The API/React Query layer is untouched (ADR-053).

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
- One deep, pure TypeScript module at `apps/web/src/features/shift/lib/shift-reconciliation.ts` owns:
  - `narrowShift` for the untyped `ShiftCurrentShiftResponse` payload;
  - safe `parseWholeVnd`;
  - denomination totals/formatting and cash-count state transitions;
  - discrepancy catalogue, `evaluateCloseReadiness`, and close-payload building;
  - reconciliation guidance and latest-QR prefill;
  - `canPrintShiftHandover`;
  - shift command payload builders.
- Extract `CashCountEntrySection` and `useCashCountEntry` into `apps/web/src/features/shift/components/cash-count-entry.tsx`, imported symmetrically by `OpenShiftDashboard` and `CashCountDialog` (never by the dashboard from `cash-count-dialog.tsx`).
- Remove all three `as unknown as` casts on `ShiftCurrentShiftResponse` and every raw `parseInt` VND input in `features/shift`.
- Consolidate and delete `shift-view-state.ts`, `denomination.ts`, `discrepancy.ts`, and `commands.ts` (and their split test files).
- Replace every `readFileSync` source-text assertion in `features/shift/**` with behavioral tests covering recount/recheck blocks, `OTHER` note rules, blind-to-guided transitions, and handover authorization.
- Preserve all current UI copy, validation order, and behavior; make only explicitly listed cleanup/dedup changes.

### Non-Goals
- No server, OpenAPI, Android, guest, or database changes.
- No new dependency (no DOM test harness or test renderer).
- No React Query state move or new client store (ADR-053 intact).
- No redesign of the shift UI layout or copy.
- No changes to `features/reports/**` beyond the one import path made unavoidable by deleting `discrepancy.ts`.
- No edits to `features/shift/api/use-shift.ts` (reserved for issue #100), `features/reports/components/print-handover-button.tsx` (reserved for issue #95), or `features/pos/**`.

### Anti-Goals
- Duplicating domain rules in components or leaving re-exports/shims for deleted files.
- Weakening or bypassing validation (e.g., accepting unsafe numbers, stripping `OTHER` notes, allowing close before recount/recheck).
- Changing the Manager/Cashier handover authorization rule beyond making the existing ADR-086 rule explicit and testable.
- Adding UI copy or behavior changes not justified by the issue.

---

## 3. Constraints & Architectural Alignment

- **ADR-053:** Sales Shift remains server state in React Query; the module is pure and stateless, with no cache/store/network access.
- **ADR-086:** Managers (`reports.view`) may print handover for any `CLOSING`/`CLOSED` shift. Cashiers (`sales_shift.operate`) may print only shifts they opened, started reconciling, or closed. `canPrintShiftHandover` makes this dual-path check explicit for the closing view.
- **Server mirror:** The server remains the authority for close acceptance (`internal/shift/close.go` validates missing evidence, sequence-2 recount/recheck, and reason/note pairing). The client module mirrors those checks only to render readiness and send a valid payload.
- **VND semantics:** `counted_cash_vnd` supports any exact safe integer VND value, including non-1,000 multiples; parsing must reject unsafe integers rather than silently approximating them.
- **Scope boundary:** `apps/web/src/features/shift/**`; the one-line `shift-detail-drawer.tsx` import update is the only unavoidable cross-feature edit.

---

## 4. Approaches Considered

### Approach A — Pure consolidated module + typed narrow boundary + extracted cash-count entry *(selected)*
- Create `features/shift/lib/shift-reconciliation.ts` as a pure, in-process module. Move existing pure helpers into it and add `narrowShift`, `evaluateCloseReadiness`, `buildCloseShiftPayload`, `canPrintShiftHandover`, guidance/prefill helpers.
- Narrow the untyped API payload once in `ShiftView`; downstream components receive `OpenShift` / `ClosingShift` types and never cast.
- Extract `CashCountEntrySection` + `useCashCountEntry` to `cash-count-entry.tsx`; the pure transitions stay in the module.
- Replace source-text tests with module behavior tests plus SSR component rendering tests (the repo has no DOM event renderer).
- **Trade-off:** `ShiftView` drops malformed/unknown-state payloads to the no-active-shift view instead of rendering a partially typed dashboard. For contract-valid payloads this is identical; for corrupt data it fails closed instead of silently displaying undefined fields.

### Approach B — One `useShiftReconciliation` hook owning UI state and rules
- Move everything into a React hook/context.
- **Rejected:** mixes pure domain math with React hook concerns, makes most rules untestable without a DOM/renderer, and trends toward client-side mirrored state contrary to ADR-053.

### Approach C — Fix the OpenAPI schema so `ShiftCurrentShiftResponse` is a generated union
- Change server annotations/generator and regenerate models.
- **Rejected by scope:** backend/OpenAPI changes are out of scope for #98 and would not remove the need for runtime narrowing of generated optional fields.

---

## 5. Interface & Decisions

### 5.1 Module location and purity **[call]**
- Path: `apps/web/src/features/shift/lib/shift-reconciliation.ts`.
- It may import only types from `@/api/generated/models` and pure utilities from `@/lib/utils` (if needed). No React, hooks, React Query, stores, sound, or DOM APIs. That makes every rule runnable in-process and testable without mounting components.
- Tests live beside it at `apps/web/src/features/shift/lib/shift-reconciliation.test.ts`.

### 5.2 Shift narrowing (`narrowShift`)

`ShiftCurrentShiftResponse` is generated as `{ [key: string]: unknown }` because the Go DTO uses a tagged union. The module defines the client-side narrowed shapes:

```ts
export interface ShiftStaffSummary {
  id?: string;
  display_name?: string;
  login_code?: string;
}

export interface ShiftMetadata {
  id: string;
  opened_at?: string;
  opener?: ShiftStaffSummary;
}

export interface ShiftCashCount {
  id?: string;
  sequence?: number;
  counted_cash_vnd?: number;
  counted_at?: string;
  counted_by?: ShiftStaffSummary;
}

export interface ShiftQRObservation {
  id?: string;
  sequence?: number;
  observed_received_vnd?: number;
  observed_refunded_vnd?: number;
  observed_at?: string;
  observed_by?: ShiftStaffSummary;
}

export interface ShiftReconciliationPreviewEntry {
  dimension: ShiftCloseDiscrepancyInputDimension;
  expected_vnd?: number;
  observed_vnd?: number | null;
  difference_vnd?: number | null;
  recheck_required?: boolean;
}

export interface ShiftReconciliationPreview {
  can_close?: boolean;
  dimensions?: ShiftReconciliationPreviewEntry[];
}

export interface ShiftReconciliation {
  starter?: ShiftStaffSummary;
  started_at?: string;
  opening_float_vnd?: number;
  pay_in_vnd?: number;
  pay_out_vnd?: number;
  expected_cash_vnd?: number;
  expected_manual_qr_received_vnd?: number;
  manual_qr_refund_vnd?: number;
  cash_counts?: ShiftCashCount[];
  qr_observations?: ShiftQRObservation[];
  preview?: ShiftReconciliationPreview;
}

export interface OpenShift extends ShiftMetadata {
  state: "OPEN";
}

export interface ClosingShift extends ShiftMetadata {
  state: "CLOSING";
  reconciliation: ShiftReconciliation;
}

export type NarrowedShift = OpenShift | ClosingShift | null;

export function narrowShift(raw: unknown): NarrowedShift;
```

Rules:
- Accept unknown input; return `null` for `null`/`undefined`, non-object values, non-string/empty `id`, states other than `"OPEN"`/`"CLOSING"`, or a `CLOSING` payload without a reconciliation object. `ShiftView` treats `null` as the no-active-shift path (same as the old fallback for unexpected states).
- Read every used field with runtime type checks (`string`, finite `number`, `boolean`, arrays, records); never use a type assertion. Unknown preview dimensions and non-record array entries are dropped.
- `OPEN` requires no reconciliation; `CLOSING` requires a reconciliation object. Unknown extra fields are ignored.
- `ShiftView` calls `narrowShift` once; `OpenShiftDashboard` accepts `OpenShift`, `ClosingReconciliationView` and `CloseShiftDialog` accept `ClosingShift`, and `OpenShiftDashboardPanel` accepts `ShiftMetadata`. All three production `rawShift as unknown as ...` casts disappear.

### 5.3 Safe VND parsing **[call]**

```ts
export function parseWholeVnd(raw: string): number;
```

- Exact existing semantics for the cash-count quick total: strip non-digits, empty → `0`, parse base-10, return the value only if `Number.isSafeInteger(parsed) && parsed >= 0`, otherwise `0`.
- Used by every VND text field in `features/shift`: cash-count quick total, VietQR received/refunded observations, cash-movement amount, and open-shift direct float. The denomination quantity input is a note count, not VND, and stays a quantity parser.
- The cash-movement VND parser is **not** a separate helper. **[call]** It uses `parseWholeVnd` directly. Same for the open-shift direct float and QR observations.
- `clampQuickFillVnd(value?: number | null): string` moves into the module (clamps to a non-negative finite whole-VND string) and is reused by quick-fill and cash-count quick-fill.

### 5.4 Cash-count transitions & entry extraction

Pure transitions move from `cash-count-dialog.tsx` into the module:

```ts
export type CashCountMode = "quick" | "denomination";
export interface CashCountFormState {
  countMode: CashCountMode;
  quickTotalInput: string;
  counts: DenominationCounts;
  countsDirty: boolean;
  error: string | null;
}

export type DenominationCounts = Record<number, number>;

export function calculateDenominationTotal(counts: DenominationCounts): number;
export function formatDenomination(denom: number): string;
export function createCashCountFormState(showGuided: boolean): CashCountFormState;
export function computeCountedCash(
  state: Pick<CashCountFormState, "countMode" | "quickTotalInput" | "counts">,
  showGuided: boolean,
): { effectiveMode: CashCountMode; countedCash: number };
export function applyGuidedChange(state: CashCountFormState, nextShowGuided: boolean): CashCountFormState;
export function applyCashCountModeChange(
  state: CashCountFormState,
  effectiveMode: CashCountMode,
  nextMode: CashCountMode,
): CashCountFormState;
export function applyCashCountQuickFill(state: CashCountFormState, expectedCashVnd: number): CashCountFormState;
```

- `apps/web/src/features/shift/components/cash-count-entry.tsx` exports `CashCountEntrySection` (plus its props type) and `useCashCountEntry` (plus its options type). It imports the pure transitions from the module. No other component owns these exports.
- `CashCountDialog` imports from `./cash-count-entry`; `OpenShiftDashboard` imports from `./cash-count-entry` (never from `./cash-count-dialog`). This removes the inverted seam.
- `CashCountMode` is exported from the module, not from the component file.
- All `oxlint-disable react/only-export-components` directives around moved pure helpers are removed; only any lint-required directive for the hook/component file remains, if the rule still requests one.
- `oxlint-disable` count should drop from 8 in `cash-count-dialog.tsx` to none (pure helpers moved out; `cash-count-entry.tsx` only if lint requires it).

### 5.5 Discrepancy catalogue, close readiness & payload building

Moved/labeled catalogue:

```ts
export type ShiftCloseDiscrepancyInputDimension =
  | "CASH" | "MANUAL_QR_RECEIVED" | "MANUAL_QR_REFUNDED";
export type ShiftCloseDiscrepancyInputReason =
  | "CASH_COUNT_DIFFERENCE" | "QR_OBSERVATION_DIFFERENCE" | "UNEXPLAINED" | "OTHER";

export const DIMENSION_LABELS: Record<ShiftCloseDiscrepancyInputDimension, string>;
export const REASON_LABELS: Record<ShiftCloseDiscrepancyInputReason, string>;
export function getReasonsForDimension(dimension: ShiftCloseDiscrepancyInputDimension): ShiftCloseDiscrepancyInputReason[];
export function getDefaultReasonForDimension(dimension: ShiftCloseDiscrepancyInputDimension): ShiftCloseDiscrepancyInputReason;
```

Readiness mirrors Android's consolidated `ShiftDiscrepancy.kt`:

```ts
export interface CloseReadiness {
  missingCashCount: boolean;
  missingQrObservation: boolean;
  latestCashCount?: ShiftCashCount;
  latestQrObservation?: ShiftQRObservation;
  nonZeroDimensions: ShiftReconciliationPreviewEntry[];
  hasDiscrepancy: boolean;
  hasCashDiscrepancy: boolean;
  hasQrDiscrepancy: boolean;
  needsCashRecount: boolean;
  needsQrRecheck: boolean;
  canProceed: boolean;
}

export function evaluateCloseReadiness(reconciliation: ShiftReconciliation): CloseReadiness;
```

- `nonZeroDimensions` keeps entries whose `difference_vnd` is neither `null`/`undefined` nor `0`.
- `missingCashCount = cash_counts.length === 0`; `missingQrObservation = qr_observations.length === 0`.
- `latest*` is the last array element (append order); sequence is `latest?.sequence ?? 0`.
- `needsCashRecount = !missingCashCount && hasCashDiscrepancy && (cash_counts.length < 2 || latest sequence < 2)`; `needsQrRecheck` is the symmetric QR rule. Sequence (`>= 2`) is authoritative even though the server preview sets `recheck_required` on every nonzero attempt.
- `canProceed = !missingCashCount && !missingQrObservation && !needsCashRecount && !needsQrRecheck`.

Close payload building:

```ts
export interface CloseShiftPayload {
  final_cash_count_id: string | undefined;
  final_qr_observation_id: string | undefined;
  discrepancies: ShiftCloseDiscrepancyInput[];
}

export type CloseShiftPayloadError =
  | { kind: "missingCashCount" }
  | { kind: "missingQrObservation" }
  | { kind: "cashRecountRequired" }
  | { kind: "qrRecheckRequired" }
  | { kind: "noteRequired"; dimension: ShiftCloseDiscrepancyInputDimension };

export type CloseShiftPayloadResult =
  | { ok: true; payload: CloseShiftPayload }
  | { ok: false; error: CloseShiftPayloadError };

export function initialDiscrepancyReasons(
  dimensions: readonly ShiftReconciliationPreviewEntry[],
): Record<string, ShiftCloseDiscrepancyInputReason>;

export function buildCloseShiftPayload(
  reconciliation: ShiftReconciliation,
  reasons?: Readonly<Record<string, ShiftCloseDiscrepancyInputReason>>,
  notes?: Readonly<Record<string, string>>,
): CloseShiftPayloadResult;
```

- Checks run in the dialog's existing order: missing cash count → missing QR observation → cash recount required → QR recheck required → `OTHER` note validation.
- For each nonzero dimension: `reason = reasons[dimension] ?? getDefaultReasonForDimension(dimension)`. If `reason === "OTHER"`, trim the note; blank/missing returns `noteRequired` for that dimension; otherwise `note` is the trimmed string. If `reason !== "OTHER"`, `note` is `undefined` even if a stale note exists in state.
- On success the function builds the payload through `closeShiftCommand` so request-id fingerprinting stays consistent; the dialog keeps approval/PIN outside the payload (fingerprint excludes them).
- `CloseShiftDialog` maps each `CloseShiftPayloadError` back to the exact existing Vietnamese error copy; no user-facing copy changes.

### 5.6 Reconciliation guidance & latest-QR prefill

```ts
export interface ReconciliationGuidance {
  guided: boolean;
  expectedCashVnd: number | null;
  expectedQrReceivedVnd: number | null;
  expectedQrRefundedVnd: number | null;
}
export function reconciliationGuidance(
  blindCountOn: boolean,
  reconciliation: ShiftReconciliation,
): ReconciliationGuidance;

export interface QrObservationPrefill {
  received: number;
  refunded: number;
}
export function qrObservationPrefill(reconciliation: ShiftReconciliation): QrObservationPrefill;
```

- `reconciliationGuidance` fails closed: when `blindCountOn` is `true`, `guided` is `false` and all expected amounts are `null`. When `false`, it returns `guided: true` with `reconciliation.expected_cash_vnd`, `expected_manual_qr_received_vnd`, and `manual_qr_refund_vnd` (or `null` when absent).
- `qrObservationPrefill` prefers each QR dimension's `observed_vnd` when defined (including `0`), then falls back to the latest QR observation's `observed_received_vnd` / `observed_refunded_vnd`, else `0`. This moves the inline latest-QR fallback out of `closing-reconciliation-view.tsx`.

### 5.7 Handover print eligibility

```ts
export interface ShiftHandoverEligibility {
  shiftId?: string | null;
  capabilities: readonly string[];
  staffId: string | null | undefined;
  openerId?: string | null;
  starterId?: string | null;
  closerId?: string | null;
}

export function canPrintShiftHandover(input: ShiftHandoverEligibility): boolean;
```

- Returns `false` when `shiftId` is empty.
- Returns `true` when capabilities include `reports.view` (Manager path).
- Otherwise requires `sales_shift.operate` and a non-empty `staffId` matching `openerId`, `starterId`, or `closerId` (Cashier dual path, ADR-086).
- `closing-reconciliation-view.tsx` calls this with the narrowed shift and session store values; `opener`/`starter` come from the narrowed CLOSING payload.

### 5.8 Command builders
All existing command payload builders move verbatim into the module and are re-imported by their callers: `openShiftCommand`, `cashCountAmountCommand`, `cashCountCommand`, `startReconciliationAmountCommand`, `startReconciliationCommand`, `qrObservationCommand`, `cashMovementCommand` (+ `CashMovementInput`), `closeShiftCommand` (+ `CloseShiftInput`). The existing comments about request IDs and keeping credentials out of the payload stay with the functions.

### 5.9 Load-error predicate inlined **[call]**
- `showsShiftLoadError(isError, shift)` is a one-expression predicate (`isError && shift === undefined`). Inline it in `ShiftView` using the raw hook data (`shift === undefined`, not narrowed `null`), and delete `shift-view-state.ts`. This preserves the distinction between "never read" (show error) and "read as no active shift" (`null`, show no-active view).

### 5.10 File layout & caller changes

| Action | File |
|---|---|
| Create | `apps/web/src/features/shift/lib/shift-reconciliation.ts` |
| Create | `apps/web/src/features/shift/lib/shift-reconciliation.test.ts` |
| Create | `apps/web/src/features/shift/components/cash-count-entry.tsx` |
| Create | `apps/web/src/features/shift/components/close-shift-dialog.test.tsx` |
| Delete | `apps/web/src/features/shift/lib/{shift-view-state,denomination,discrepancy,commands}.ts` and their `.test.ts` files |
| Modify | `cash-count-dialog.tsx` → dialog only; imports `cash-count-entry` and module |
| Modify | `open-shift-dashboard.tsx` → typed `OpenShift`, imports `cash-count-entry` |
| Modify | `closing-reconciliation-view.tsx` → typed `ClosingShift`, uses guidance/prefill/handover helpers |
| Modify | `close-shift-dialog.tsx` → typed `ClosingShift`, uses readiness/payload helpers |
| Modify | `shift-view.tsx` → calls `narrowShift`, inlines load-error predicate |
| Modify | `open-shift-dialog.tsx`, `denomination-calculator.tsx`, `qr-observation-dialog.tsx`, `cash-movement-dialog.tsx` → module imports and safe VND parsing |
| Modify | `apps/web/src/features/reports/components/shift-detail-drawer.tsx` → import path only (`@/features/shift/lib/shift-reconciliation`) |
| Modify | `shift-components.test.ts`, `cash-count-dialog.test.tsx`, `open-shift-dashboard.test.tsx`; remove `readFileSync` usage |
| Delete | `qr-observation-dialog.test.ts` (behavior moved into module/component tests) |

---

## 6. Issue Decisions Resolved

| Issue decision | Resolution |
|---|---|
| Do ADR-053 and ADR-086 stay intact? | Yes. React Query owns Sales Shift server state; `canPrintShiftHandover` is an explicit pure check inside the module implementing ADR-086's Manager/Cashier rule. |
| Does the module own the cash-movement VND parser or share a tiny helper? | `**[call]**` It shares the module's single safe `parseWholeVnd`; no separate cash-movement parser. The same helper also serves cash-count, QR observations, and open-shift direct input. |
| Design of the consolidated interface | `**[call]**` Pure module at `features/shift/lib/shift-reconciliation.ts`; `narrowShift` returns `OpenShift | ClosingShift | null`; components receive narrowed types; readiness/payload/handover/guidance helpers as specified above. |
| Where do `CashCountEntrySection` + `useCashCountEntry` live? | `**[call]**` `/components/cash-count-entry.tsx`, imported by both `OpenShiftDashboard` and `CashCountDialog`; pure transitions live in the module. |
| What happens to `shift-view-state.ts`? | `**[call]**` Predicate is inlined into `ShiftView`; file and test are deleted. |
| How to eliminate source-text tests without a DOM renderer? | `**[call]**` Module-level behavioral tests for readiness/payload/guidance/handover/transitions plus SSR component rendering tests for UI gates, warnings, and initial props; the two old "no-useEffect/mounted each open" assertions are replaced by tests of pure initial-value/prefill helpers and component initial rendering, not source text. |
| Necessary cross-feature edit? | `**[call]**` Only `shift-detail-drawer.tsx`'s import path changes because `discrepancy.ts` is deleted; `features/reports/**` is otherwise untouched. |

---

## 7. Test Strategy

No new test dependency; tests use `bun:test` and `renderToStaticMarkup` as the existing suite does.

### 7.1 Module tests (`shift-reconciliation.test.ts`)
- **Narrowing:** `null`/`undefined`/malformed/unknown state/empty id → `null`; OPEN metadata narrowing; CLOSING reconciliation narrowing; malformed nested entries dropped; extra fields ignored; no unsafe assertions.
- **Safe VND:** exact integers including `1_330_500`; dot-separated digits; empty/non-digits → `0`; unsafe integer (`9007199254740993`) → `0`.
- **Denomination:** total calculation incl. negatives ignored; formatting (the shared `VND_DENOMINATIONS` constant stays in `@/lib/utils`).
- **Cash-count transitions:** guided/blind init; `applyGuidedChange` preserves denomination counts when guided turns off and clears only guided fields when guided turns on; mode switch syncs quick total only from dirty denomination counts; quick fill clamps negatives, non-finite, fractional values; `computeCountedCash` respects effective mode.
- **Catalogue:** labels/reasons/defaults unchanged.
- **Readiness:** missing cash count, missing QR observation, exact match, cash mismatch seq 1 → recount and seq 2 → proceed, QR mismatch seq 1 → recheck and seq 2 → proceed, `recheck_required` ignored in favor of sequence, non-zero dimension filtering, latest attempt selection.
- **Close payload:** missing/recount/recheck blocks in order; default reason fallback; `OTHER` requires trimmed non-blank note and returns `noteRequired`; `OTHER` note trimmed; non-`OTHER` note stripped (`undefined`); payload carries latest attempt ids and no approver/PIN.
- **Guidance / prefill:** blind mode clears expected fields; guided mode returns expected fields; QR prefill prefers dimension observed value and falls back to latest observation then `0`.
- **Handover authorization:** manager with `reports.view` allowed; cashier with `sales_shift.operate` allowed for opener/starter/closer; other cashier denied; missing capability/staff id/shift id denied.
- **Commands:** existing request-id fingerprint tests (same payload reuses id, changes mint new id, resets, no PIN in payload, notes trimmed).

### 7.2 Component / behavioral tests
- `close-shift-dialog.test.tsx`: SSR-rendered ready/blocked states — cash discrepancy at sequence 1 renders recount warning and disabled close button; QR discrepancy at sequence 1 renders recheck warning and disabled close button; sequence-2 or exact match enables the button; exact match shows the matching message.
- `shift-components.test.ts`: keep blind/guided CashCountDialog and QRObservationDialog rendering tests; add ClosingReconciliationView render test asserting print button visibility by capability/ownership (proves `canPrintShiftHandover` is wired), and QR initial input values if not tested elsewhere. Remove the `readFileSync` test.
- `cash-count-dialog.test.tsx`: keep SSR scroll-safety assertions; remove state-transition tests (moved to module) and the `readFileSync` assertion. `cash-count-entry` behavior is covered by transition tests + dialog/dashboard SSR tests.
- `open-shift-dashboard.test.tsx`: replace `as unknown as ShiftCurrentShiftResponse` fixture with a typed fixture narrowed via `narrowShift`; keep blind/live/role/toggle tests; remove source-text reliance.
- `qr-observation-dialog.test.ts`: deleted; its `clampQuickFillVnd` cases move to the module test and its component visibility cases already live in `shift-components.test.ts` (augment if needed).

### 7.3 Source-text assertions replacement map
| Old assertion | Replacement |
|---|---|
| `shift-components.test.ts` read `closing-reconciliation-view.tsx` for hook/key/props | Module tests for `reconciliationGuidance(true/false, recon)` and `canPrintShiftHandover` + ClosingReconciliationView SSR/behavior test; child dialog blind/guided rendering tests remain |
| `qr-observation-dialog.test.ts` no `useEffect` + mount pattern + clamp | Module tests for `qrObservationPrefill`/`clampQuickFillVnd`; SSR tests for initial input values and guided/blind visibility |
| `cash-count-dialog.test.tsx` no `useEffect` + shared hook source | Module transition tests + SSR blind/guided dialog tests + `cash-count-dialog` / `open-shift-dashboard` imports from `cash-count-entry` proven by build/lint and component rendering |

---

## 8. Verification

Run from the repo root / `apps/web` after implementation:

1. `bun run --cwd apps/web lint` — oxlint clean (no remaining `readFileSync` in `features/shift`, no unnecessary `oxlint-disable` for moved helpers).
2. `bun run --cwd apps/web test` — all tests pass; at minimum shift suite covers all new module tests and component tests.
3. `bun run --cwd apps/web build` — `tsc -b && vite build` clean.
4. Search `apps/web/src/features/shift` for `as unknown as`, `readFileSync`, and `parseInt` on VND fields; expect none (quantity input excluded).
5. Verify the issue's "Done when" checklist line by line against code and tests.
6. Confirm `git status` clean, commit spec/plan + implementation, push, open PR with `Closes #98`, wait for green CI, squash-merge without bypassing checks, verify issue #98 closed and record PR/merge commit.

Residual risk: without a DOM event harness, click-driven dialog flows (selecting `OTHER`, submitting) are verified at the pure module boundary plus SSR state rendering rather than simulated clicks; the UI glue is kept thin to minimize that gap.
