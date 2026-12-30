# Web Shift Reconciliation Consolidation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Consolidate the Shift Reconciliation rules into one pure in-process module, extract the shared cash-count entry surface, narrow the untyped current-shift payload at the view boundary, safely parse every VND input, and replace `readFileSync` source-text tests with behavioral tests.

**Architecture:** `apps/web/src/features/shift/lib/shift-reconciliation.ts` becomes the pure domain module (no React, hooks, query, stores, or DOM). `ShiftView` calls `narrowShift` once and passes typed `OpenShift` / `ClosingShift` values to the dashboard, closing view, and close dialog. `CashCountEntrySection` + `useCashCountEntry` move to `components/cash-count-entry.tsx`, imported by both `CashCountDialog` and `OpenShiftDashboard`; the pure cash-count transitions stay in the module. Existing React Query hooks in `api/use-shift.ts` are untouched (ADR-053).

**Tech Stack:** TypeScript, React 19, Bun test, `react-dom/server` (`renderToStaticMarkup`), oxlint, Vite, TanStack Query/Router. No new dependencies.

**Spec:** [2026-12-30-web-shift-reconciliation-design.md](../specs/2026-12-30-web-shift-reconciliation-design.md)

## Global Constraints

- ADR-053: no client store for Sales Shift state; keep React Query hooks and server calls unchanged.
- ADR-086: Manager `reports.view` may print any CLOSING/CLOSED handover; Cashier `sales_shift.operate` may print only shifts they opened, started reconciling, or closed.
- No server, Android, guest, OpenAPI, or database changes.
- No new dependency or test harness; use `bun:test` + `renderToStaticMarkup` only.
- Do not edit `features/shift/api/use-shift.ts`, `features/reports/components/print-handover-button.tsx`, `features/pos/**`, `features/realtime/**`, or `lib/query-client.ts`.
- Only cross-feature edit allowed: the import path in `features/reports/components/shift-detail-drawer.tsx` from `@/features/shift/lib/discrepancy` to `@/features/shift/lib/shift-reconciliation`.
- Delete obsolete files/symbols completely: no re-exports, aliases, shims, or dead code.
- Preserve existing Vietnamese UI copy and validation order.

## Review Focus

1. **Unsafe integer VND input (e.g. `9007199254740993`)** entered into quick cash count, QR observation, cash movement, or open-shift direct float must submit `0` (the existing safe-parse reject value), never an approximated float or silently rounded number (`parseWholeVnd` tests).
2. **Server preview `recheck_required` is true on every nonzero mismatch**, including after sequence 2; recount/recheck blocking must use attempt count + latest `sequence >= 2`, never `recheck_required` alone (readiness tests with `recheck_required: true` on both sequence 1 and 2).
3. **Stale non-`OTHER` notes and blank `OTHER` notes** in close payload building: non-`OTHER` notes must be stripped (`undefined`) even if the note map still has text; `OTHER` must require a trimmed non-blank note and return the exact dimension (payload tests).
4. **Malformed/unexpected `GET /shifts/current` payload** (null, missing id, unknown state, CLOSING without reconciliation, malformed nested entries) must narrow safely to the no-active-shift path or omit malformed entries without crashing or casting (`narrowShift` tests).
5. **Cashier vs Manager handover authorization**: Manager with `reports.view` allowed; Cashier with `sales_shift.operate` only when staff id matches opener/starter/closer; neither capability, missing staff id, or empty shift id denied (`canPrintShiftHandover` tests + ClosingReconciliationView render test).

---

### Task 1: Create the consolidated pure Shift Reconciliation module and its unit tests

**Files:**
- Create: `apps/web/src/features/shift/lib/shift-reconciliation.ts`
- Test: `apps/web/src/features/shift/lib/shift-reconciliation.test.ts`

**Interfaces:**
- Consumes: types from `@/api/generated/models`; no runtime imports from React/Query/stores.
- Produces (all exported from the new module):
  - Narrowing: `ShiftStaffSummary`, `ShiftMetadata`, `ShiftCashCount`, `ShiftQRObservation`, `ShiftReconciliationPreviewEntry`, `ShiftReconciliationPreview`, `ShiftReconciliation`, `OpenShift`, `ClosingShift`, `NarrowedShift`, `narrowShift(raw: unknown): NarrowedShift`
  - VND/denomination: `parseWholeVnd(raw: string): number`, `clampQuickFillVnd(value?: number | null): string`, `DenominationCounts`, `calculateDenominationTotal(counts)`, `formatDenomination(denom)`
  - Cash count: `CashCountMode`, `CashCountFormState`, `createCashCountFormState(showGuided)`, `computeCountedCash(state, showGuided)`, `applyGuidedChange(state, nextShowGuided)`, `applyCashCountModeChange(state, effectiveMode, nextMode)`, `applyCashCountQuickFill(state, expectedCashVnd)`
  - Discrepancy/close: `ShiftCloseDiscrepancyInputDimension`, `ShiftCloseDiscrepancyInputReason`, `DIMENSION_LABELS`, `REASON_LABELS`, `getReasonsForDimension`, `getDefaultReasonForDimension`, `CloseReadiness`, `evaluateCloseReadiness(reconciliation)`, `initialDiscrepancyReasons(dimensions)`, `CloseShiftPayload`, `CloseShiftPayloadError`, `CloseShiftPayloadResult`, `buildCloseShiftPayload(reconciliation, reasons?, notes?)`
  - Guidance/prefill: `ReconciliationGuidance`, `reconciliationGuidance(blindCountOn, reconciliation)`, `QrObservationPrefill`, `qrObservationPrefill(reconciliation)`
  - Handover: `ShiftHandoverEligibility`, `canPrintShiftHandover(input)`
  - Commands: `openShiftCommand`, `cashCountAmountCommand`, `cashCountCommand`, `startReconciliationAmountCommand`, `startReconciliationCommand`, `qrObservationCommand`, `CashMovementInput`, `cashMovementCommand`, `CloseShiftInput`, `closeShiftCommand`

- [ ] **Step 1: Write the failing module tests first**

Create `apps/web/src/features/shift/lib/shift-reconciliation.test.ts` importing from `./shift-reconciliation` and covering:

```ts
// narrowing
expect(narrowShift(null)).toBeNull();
expect(narrowShift(undefined)).toBeNull();
expect(narrowShift({ id: "s1", state: "CLOSED" })).toBeNull();
expect(narrowShift({ id: "", state: "OPEN" })).toBeNull();
// OPEN metadata narrows; extra fields ignored
// CLOSING narrows reconciliation, cash_counts, qr_observations, preview dimensions;
// malformed nested entries are dropped; missing reconciliation on CLOSING -> null

// safe VND
expect(parseWholeVnd("1330500")).toBe(1_330_500);
expect(parseWholeVnd("1.330.500")).toBe(1_330_500);
expect(parseWholeVnd("")).toBe(0);
expect(parseWholeVnd("9007199254740993")).toBe(0);

// clampQuickFillVnd: -50_000/-0/NaN/±Infinity/null/undefined -> "0",
// 250_000.9 -> "250000", 400_000 -> "400000"

// cash count transitions: init guided -> "quick", blind -> "denomination";
// applyGuidedChange(false->true) preserves counts; applyGuidedChange(true->false) clears
// countMode/quickTotalInput/countsDirty/error while preserving counts;
// applyCashCountModeChange syncs quickTotalInput from dirty denomination counts only;
// applyCashCountQuickFill clamps and clears countsDirty/error; computeCountedCash respects mode

// catalogue + readiness:
// getReasonsForDimension/getDefaultReasonForDimension exact values;
// missingCashCount/missingQrObservation -> canProceed false;
// exact match -> nonZeroDimensions [], canProceed true, hasDiscrepancy false;
// CASH mismatch seq 1 -> needsCashRecount true, needsQrRecheck false, canProceed false;
// seq 2 -> both false, canProceed true;
// QR mismatch seq 1 -> needsQrRecheck true (both received and refunded cases), seq 2 proceeds;
// recheck_required true on all dims still uses sequence; sequence check honors latest sequence;
// deriveNonZero dimensions filters null/undefined/0 differences (via readiness.nonZeroDimensions)

// buildCloseShiftPayload:
// blocks in order missingCashCount, missingQrObservation, cashRecountRequired, qrRecheckRequired;
// default reason when reasons missing; OTHER missing/blank note -> noteRequired with dimension;
// OTHER trims note; non-OTHER strips stale note to undefined; payload uses latest attempt ids;
// payload has only final_cash_count_id/final_qr_observation_id/discrepancies (no PIN/approver)

// guidance/prefill:
// reconciliationGuidance(true, recon) => guided false, all expected null;
// reconciliationGuidance(false, recon) => guided true with expected values;
// qrObservationPrefill prefers dimension observed_vnd (including 0), falls back to latest
// observation, then 0

// handover:
// reports.view manager allowed with any staff/opener/starter;
// sales_shift.operate cashier allowed as opener, starter, or closer;
// other cashier / no capability / null staffId / empty shiftId denied

// commands: move existing commands.test.ts assertions verbatim
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd apps/web && bun test src/features/shift/lib/shift-reconciliation.test.ts`
Expected: FAIL because `./shift-reconciliation` does not exist.

- [ ] **Step 3: Implement `shift-reconciliation.ts`**

Implement the exact interface from Spec §5.2–§5.8:
- Runtime-safe narrowing helpers (`isRecord`, string/finite-number/boolean readers, record-array mapper) with no type assertions; drop entries with unknown dimensions / non-record values; return `null` for invalid top-level state/id or CLOSING without reconciliation.
- Move `parseWholeVnd`, `clampQuickFillVnd`, denomination total/format, and the five cash-count transitions from `cash-count-dialog.tsx`/`denomination.ts`; reuse `clampQuickFillVnd` inside `applyCashCountQuickFill`.
- Move discrepancy catalogue from `discrepancy.ts`; make nonzero filtering internal; implement `evaluateCloseReadiness`, `initialDiscrepancyReasons`, and `buildCloseShiftPayload` with the exact error order and note rules from Spec §5.5.
- Implement `reconciliationGuidance`, `qrObservationPrefill`, and `canPrintShiftHandover` per Spec §5.6–§5.7.
- Move all command builders and their comments verbatim from `commands.ts`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd apps/web && bun test src/features/shift/lib/shift-reconciliation.test.ts`
Expected: PASS (all module tests green).

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/shift/lib/shift-reconciliation.ts apps/web/src/features/shift/lib/shift-reconciliation.test.ts
git commit -m "feat(web/shift): consolidate shift reconciliation domain rules"
```

---

### Task 2: Extract `cash-count-entry.tsx` and migrate VND parsing & cash-count/dashboard imports

**Files:**
- Create: `apps/web/src/features/shift/components/cash-count-entry.tsx`
- Modify: `apps/web/src/features/shift/components/cash-count-dialog.tsx`
- Modify: `apps/web/src/features/shift/components/open-shift-dashboard.tsx`
- Modify: `apps/web/src/features/shift/components/open-shift-dialog.tsx`
- Modify: `apps/web/src/features/shift/components/denomination-calculator.tsx`
- Modify: `apps/web/src/features/shift/components/qr-observation-dialog.tsx`
- Modify: `apps/web/src/features/shift/components/cash-movement-dialog.tsx`
- Test: `apps/web/src/features/shift/components/cash-count-dialog.test.tsx`
- Test: `apps/web/src/features/shift/components/shift-components.test.ts`
- Test: `apps/web/src/features/shift/components/open-shift-dashboard.test.tsx`

**Interfaces:**
- Consumes Task 1 exports: `CashCountMode`, `DenominationCounts`, `computeCountedCash`, `applyGuidedChange`, `applyCashCountModeChange`, `applyCashCountQuickFill`, `createCashCountFormState`, `parseWholeVnd`, `clampQuickFillVnd`, `startReconciliationAmountCommand`, `cashCountAmountCommand`, `openShiftCommand`, `qrObservationCommand`, `cashMovementCommand`, `calculateDenominationTotal`, `formatDenomination`.
- Produces:
  - `cash-count-entry.tsx`: `CashCountEntrySection` (+ `CashCountEntrySectionProps`), `useCashCountEntry` (+ `UseCashCountEntryOptions`).
  - `cash-count-dialog.tsx` exports only `CashCountDialog` (+ its props); imports `CashCountEntrySection`/`useCashCountEntry` from `./cash-count-entry`.
  - `open-shift-dashboard.tsx` imports `CashCountEntrySection`/`useCashCountEntry` from `./cash-count-entry` and `CashCountMode` from the module; no import from `./cash-count-dialog`.
  - `denomination-calculator.tsx` imports `VND_DENOMINATIONS` from `@/lib/utils` and `DenominationCounts`/`formatDenomination` from the module.
  - All VND inputs call `parseWholeVnd`: `open-shift-dialog.tsx` direct float, `qr-observation-dialog.tsx` received/refunded, `cash-movement-dialog.tsx` amount.

- [ ] **Step 1: Write/update failing behavioral tests**

- In `cash-count-dialog.test.tsx`: delete the pure transition tests and the `readFileSync` test (replace with imports from `./cash-count-dialog` only for `CashCountDialog`); keep/update the SSR scroll-safety test. Run to see it fail once old helper imports are removed from `cash-count-dialog.tsx` in Step 3.
- In `shift-components.test.ts`: remove `readFileSync` test and import; keep CashCountDialog/QRObservationDialog blind/guided SSR tests. Add QRObservationDialog initial-amount rendering assertions (`initialReceived={250000}`, `initialRefunded={10000}` show `value="250000"`/`value="10000"`).
- In `open-shift-dashboard.test.tsx`: update fixture typing away from `as unknown as ShiftCurrentShiftResponse` (plain object typed `ShiftCurrentShiftResponse` is assignable; it will be narrowed in Task 3). Keep blind/live/role/toggle assertions.
- Add a module test in `shift-reconciliation.test.ts` only if not already covered: `parseWholeVnd("9007199254740993") === 0` and each VND dialog renders parsed safe totals through SSR where visible.

- [ ] **Step 2: Run the tests to verify failure**

Run: `cd apps/web && bun test src/features/shift/components/cash-count-dialog.test.tsx src/features/shift/components/shift-components.test.ts src/features/shift/components/open-shift-dashboard.test.tsx`
Expected: FAIL for the removed/renamed helper imports and the new initial-value assertions before Step 3.

- [ ] **Step 3: Implement the extraction and caller migration**

1. Create `cash-count-entry.tsx` with `CashCountEntrySection` and `useCashCountEntry` moved verbatim from `cash-count-dialog.tsx`; import pure transitions/types from `@/features/shift/lib/shift-reconciliation`; keep the existing JSX/copy/behavior and `playClick` in `handleQuickFill`.
2. Reduce `cash-count-dialog.tsx` to `CashCountDialog` (+ props); import `CashCountEntrySection`/`useCashCountEntry` from `./cash-count-entry` and `cashCountAmountCommand` from the module.
3. In `open-shift-dashboard.tsx`, import `CashCountEntrySection`/`useCashCountEntry` from `./cash-count-entry`; import `CashCountMode`, `DenominationCounts`, `startReconciliationAmountCommand` from the module; remove the relative `./cash-count-dialog` import. Remove `CashCountFormState`/pure helpers from the component file.
4. In `open-shift-dialog.tsx`, replace `parseInt(directAmount.replace(/\D/g, ""), 10) || 0` with `parseWholeVnd(directAmount)`.
5. In `qr-observation-dialog.tsx`, remove the local `clampQuickFillVnd` and `oxlint-disable`; import `clampQuickFillVnd` and `parseWholeVnd` from the module; replace both raw `parseInt` calls with `parseWholeVnd(...)`.
6. In `cash-movement-dialog.tsx`, replace raw `parseInt(amount.replace(/\D/g, ""), 10) || 0` with `parseWholeVnd(amount)`.
7. In `denomination-calculator.tsx`, import `VND_DENOMINATIONS` from `@/lib/utils` and `DenominationCounts`/`formatDenomination` from the module.
8. Leave `close-shift-dialog.tsx`, `closing-reconciliation-view.tsx`, and `shift-view.tsx` for Task 3; old `lib/*.ts` files remain temporarily until Task 3 migrates the last callers.

- [ ] **Step 4: Run tests and targeted lint**

Run: `cd apps/web && bun test src/features/shift/components/cash-count-dialog.test.tsx src/features/shift/components/shift-components.test.ts src/features/shift/components/open-shift-dashboard.test.tsx`
Run: `cd apps/web && bun run lint`
Expected: PASS and no new lint warnings; `cash-count-dialog.tsx` has no `oxlint-disable` directives; `open-shift-dashboard.tsx` has no import from `./cash-count-dialog`.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/shift/components/cash-count-entry.tsx apps/web/src/features/shift/components/cash-count-dialog.tsx apps/web/src/features/shift/components/open-shift-dashboard.tsx apps/web/src/features/shift/components/open-shift-dialog.tsx apps/web/src/features/shift/components/denomination-calculator.tsx apps/web/src/features/shift/components/qr-observation-dialog.tsx apps/web/src/features/shift/components/cash-movement-dialog.tsx apps/web/src/features/shift/components/cash-count-dialog.test.tsx apps/web/src/features/shift/components/shift-components.test.ts apps/web/src/features/shift/components/open-shift-dashboard.test.tsx apps/web/src/features/shift/lib/shift-reconciliation.test.ts
git commit -m "refactor(web/shift): extract shared cash-count entry and safe VND parsing"
```

---

### Task 3: Narrow shift at the view boundary, wire close/handover rules, delete old lib modules, replace remaining source-text tests

**Files:**
- Modify: `apps/web/src/features/shift/components/shift-view.tsx`
- Modify: `apps/web/src/features/shift/components/open-shift-dashboard.tsx`
- Modify: `apps/web/src/features/shift/components/closing-reconciliation-view.tsx`
- Modify: `apps/web/src/features/shift/components/close-shift-dialog.tsx`
- Modify: `apps/web/src/features/reports/components/shift-detail-drawer.tsx` (import path only)
- Delete: `apps/web/src/features/shift/lib/shift-view-state.ts`, `denomination.ts`, `discrepancy.ts`, `commands.ts`
- Delete: `apps/web/src/features/shift/lib/shift-view-state.test.ts`, `denomination.test.ts`, `discrepancy.test.ts`, `commands.test.ts`
- Delete: `apps/web/src/features/shift/components/qr-observation-dialog.test.ts`
- Create: `apps/web/src/features/shift/components/close-shift-dialog.test.tsx`
- Create: `apps/web/src/features/shift/components/closing-reconciliation-view.test.tsx` (or add to `shift-components.test.ts`)
- Create: `apps/web/src/features/shift/components/shift-view.test.tsx` (load-error branch)
- Test updates: `shift-components.test.ts`, `open-shift-dashboard.test.tsx`

**Interfaces:**
- Consumes Task 1 module: `narrowShift`, `OpenShift`, `ClosingShift`, `ShiftMetadata`, `evaluateCloseReadiness`, `initialDiscrepancyReasons`, `buildCloseShiftPayload`, `CloseShiftPayloadError`, `reconciliationGuidance`, `qrObservationPrefill`, `canPrintShiftHandover`, `DIMENSION_LABELS`, `REASON_LABELS`, `getReasonsForDimension`, `getDefaultReasonForDimension`, `ShiftCloseDiscrepancyInputReason`, `ShiftCloseDiscrepancyInputDimension`.
- Produces:
  - `ShiftView` calls `narrowShift(useCurrentShift().data)`; raw `shift === undefined` still distinguishes the load-error screen from a null "no active shift".
  - `OpenShiftDashboard` props `{ shift: OpenShift }`; `OpenShiftDashboardPanel` props `shift: ShiftMetadata`.
  - `ClosingReconciliationView` props `{ shift: ClosingShift; onClosed? }`.
  - `CloseShiftDialog` props `{ shift: ClosingShift; isOpen; onClose; onClosed? }`.

- [ ] **Step 1: Write the failing component tests**

1. `close-shift-dialog.test.tsx`:
   - Render `CloseShiftDialog` with `isOpen` and a `ClosingShift` whose reconciliation has a CASH difference and one cash count sequence 1: assert the recount warning text and that the submit button is disabled.
   - Render QR diff (received or refunded) with one QR observation sequence 1: assert the QR recheck warning and disabled button.
   - Render same mismatches with two attempts / sequence 2: assert the warning is absent and the button is not disabled.
   - Render exact match (all differences 0, one count + one observation): assert "Số liệu khớp 100%!" and button text "Kết ca ngay".
2. `closing-reconciliation-view.test.tsx` / `shift-components.test.ts`:
   - Mock `useBlindShiftCountEnabled` (or rely on fail-closed true) and install session state capabilities/staffId like `open-shift-dashboard.test.tsx`.
   - Render `ClosingReconciliationView` with a `ClosingShift` fixture: assert dimensions render ("Tiền mặt", "VietQR Đã Nhận", "VietQR Đã Hoàn Tiền"), and `In phiếu kết ca` appears for `reports.view`, for `sales_shift.operate` + opener id match, and is absent for another cashier.
3. `shift-view.test.tsx`:
   - Mock `@/features/shift/api/use-shift` `useCurrentShift` return states with `QueryClientProvider` around `ShiftView`.
   - Assert `isError && data === undefined` shows "Không thể tải thông tin ca"; `isError && data === null` shows "Chưa có ca làm việc nào đang mở" (no error screen); `isLoading` shows loading text.
4. Update `shift-components.test.ts` remove the `readFileSync` assertion; keep/ensure blind-vs-guided CashCountDialog and QRObservationDialog SSR tests remain and add any missing guided assertions.

- [ ] **Step 2: Run the tests to verify failure**

Run: `cd apps/web && bun test src/features/shift/components/close-shift-dialog.test.tsx src/features/shift/components/closing-reconciliation-view.test.tsx src/features/shift/components/shift-view.test.tsx`
Expected: FAIL before the typed props/behavior wiring exists (type/runtime failure in fixtures or missing module behavior).

- [ ] **Step 3: Implement boundary narrowing and rule wiring**

1. `shift-view.tsx`:
   - Remove `showsShiftLoadError` import; replace with `if (isError && shift === undefined)`.
   - Compute `const activeShift = narrowShift(shift)` after loading/error checks.
   - Render `!activeShift ? <NoActiveShiftView ... /> : activeShift.state === "OPEN" ? <OpenShiftDashboard shift={activeShift} /> : <ClosingReconciliationView shift={activeShift} onClosed={...} />`.
   - Keep `showClosedBanner` based on `!activeShift` (invalid/unknown state behaves like no active shift).
2. `open-shift-dashboard.tsx`:
   - Replace `OpenShiftDashboardProps.shift: ShiftCurrentShiftResponse` with `OpenShift`; remove `const shift = rawShift as unknown as OpenShiftViewData`.
   - Remove `OpenShiftViewData`; set `OpenShiftDashboardPanelProps.shift: ShiftMetadata`; import types from the module.
3. `closing-reconciliation-view.tsx`:
   - Props `shift: ClosingShift`; remove cast and generated `ShiftCurrentShiftResponse`/`ShiftClosingShiftResponse` imports; remove `if (!recon) return null`.
   - Use `reconciliationGuidance(blindCountOn, recon)` for dialog `guidedMode` / expected props; use `qrObservationPrefill(recon)` for initial QR values; compute `canPrintHandover` with `canPrintShiftHandover(...)`; render dimension labels and indexes without casts.
4. `close-shift-dialog.tsx`:
   - Props `shift: ClosingShift`; remove cast and generated imports.
   - Compute `const readiness = evaluateCloseReadiness(recon)`.
   - Initialize `reasons` with `initialDiscrepancyReasons(readiness.nonZeroDimensions)`.
   - In `handleClose`, call `buildCloseShiftPayload(recon, reasons, notes)`; on `!result.ok` map `result.error` to the exact existing Vietnamese messages in order (including the dimension label for `noteRequired`) and return; on success prompt approval when `readiness.hasDiscrepancy`, then call `closeShift` with `result.payload` spread plus request_id/approver/PIN.
   - Render warnings, disabled button, reason selects and `OTHER` note inputs from `readiness` / typed dimensions without casts.
5. Update `features/reports/components/shift-detail-drawer.tsx` import path to `@/features/shift/lib/shift-reconciliation`.
6. Delete the four old `lib/*.ts` files and their four test files; delete `qr-observation-dialog.test.ts`.
7. Update `open-shift-dashboard.test.tsx` fixture to use `narrowShift` over the plain `ShiftCurrentShiftResponse` object and pass the typed `OpenShift` to the component.

- [ ] **Step 4: Run targeted tests and search guardrails**

Run: `cd apps/web && bun test src/features/shift src/features/reports/components/reports-views.test.tsx`
Run: `cd apps/web && grep -rn "as unknown as\\|readFileSync" src/features/shift`
Expected: shift tests PASS; grep returns no matches in `features/shift` production or test files.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/shift apps/web/src/features/reports/components/shift-detail-drawer.tsx
git commit -m "refactor(web/shift): narrow current shift and wire reconciliation readiness"
```

---

### Task 4: Full verification and issue checklist

**Files:** none (verification only)

- [ ] **Step 1: Run the required web checks**

Run each and record pass/fail counts:
```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```
Expected: lint clean, all tests pass, build succeeds.

- [ ] **Step 2: Run explicit Done-when checks**

- Search `apps/web/src/features/shift` for `readFileSync`, `as unknown as`, `parseInt` on VND fields, and imports from deleted `lib/` modules; expect none (quantity parser excluded).
- Confirm `shift-reconciliation.ts` exports `narrowShift`, `parseWholeVnd`, cash-count transitions, `evaluateCloseReadiness`, close payload builder, `canPrintShiftHandover`.
- Confirm `open-shift-dashboard.tsx` imports `cash-count-entry.tsx`, not `cash-count-dialog.tsx`.
- Confirm `shift-view-state.ts`, `denomination.ts`, `discrepancy.ts`, `commands.ts` and their old tests are gone.
- Confirm `git status --short` clean after commits.

- [ ] **Step 3: Commit verification docs? No code changes remain; proceed to push, PR, CI, squash merge, and issue verification per dispatch.**

```bash
git status --short
```
Expected: empty.
