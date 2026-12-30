# Web POS Printing Consolidation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Consolidate web POS operational and customer-bill printing into one controller with one pure session print-eligibility derivation and one shared reprint bar, and move `handoverPaper` into `usePreferencesStore`.

**Architecture:** `features/printing/pos-print.ts` is the framework-free deep module (pure helpers, `deriveSessionPrintActions`, `createPosPrintController` over `PrintService`/`PrintTransport`). `use-pos-print.ts` is the thin React adapter (feature/station/preferences/profile subscriptions + toast fallback). `SessionPrintActionsBar` renders all session print actions from one `SessionPrintHandle`; POS and Pending Orders views mount one hook and pass one handle. `lib/printing/service.ts` becomes a pure transport dispatcher; `usePreferencesStore` owns `handoverPaper` with legacy-key migration.

**Tech Stack:** TypeScript, React 19, Zustand persist, Bun test, oxlint.

**Spec:** `docs/superpowers/specs/2026-12-30-web-pos-printing-design.md`

## Global Constraints

- `apps/web` only; no server/android/guest/generated-client/dependency changes.
- Preserve ADR-088/090/091: pure `PrintDocument` builders + swappable `PrintTransport`; controllers only dispatch through `PrintService`.
- One `onNotify({ tone: "info" | "error", message: string })` interface everywhere.
- Delete `features/printing/use-operational-print.ts`, `use-customer-bill-print.ts`, and their tests completely; no shims, aliases, or re-exports.
- Receipt eligibility: live Check with `state === "SETTLED"` or `balance_vnd === 0` with non-void Payment or `COMP` adjustment; fixed in all four views via `deriveSessionPrintActions`.
- Handover migration: valid legacy `open-pos.print.handoverPaper` adopted when `pos_preferences` has no `handoverPaper`; invalid/missing falls back to `"80mm"`; storage errors swallowed.
- Tests must use an in-memory `PrintTransport` + real `createPrintService`, not mocks of internal print collaborators.

## Review Focus

1. Takeaway checkout with `receiptAutoPrint` ON, `kitchenAutoPrint === "kitchen"`, matching paper, submit succeeded + order id → exactly one transport batch `[payment_receipt, ...kitchen_ticket(s)]`; mismatched paper, failed/missing submit, feature off, or mode `label`/`off` → no kitchen in receipt batch and no duplicate auto-submit print.
2. A `0đ` Check whose state is not `SETTLED` and has no non-void Payment and no `COMP` adjustment must never show receipt reprint in Dine-In, Check, Pending Order Card, or Pending Order Row; `SETTLED` or payment/comp-settled Checks must show it in post-payment phases only.
3. Legacy `localStorage["open-pos.print.handoverPaper"]` values (`"a4"`, `"80mm"`, invalid, missing, throwing storage) migrate/fall back safely and persisted `pos_preferences` wins once present.
4. Print transport failure or throwing `onNotify` never throws out of any print/auto-print method and never blocks settlement/cancel commands.
5. POS and Pending Orders each mount one `usePosPrint` hook and pass one `print` handle; no double subscriptions or 8-prop drilling remains.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/features/printing/pos-print.ts` | Create | Unified core: helpers, eligibility derivation, controller, Takeaway batching, types |
| `apps/web/src/features/printing/pos-print.test.ts` | Create | Controller/helper/eligibility tests over in-memory PrintTransport |
| `apps/web/src/features/printing/use-pos-print.ts` | Create | Thin React hook adapter over pos-print core |
| `apps/web/src/features/printing/use-operational-print.ts`, `.test.ts` | Delete | Merged into pos-print |
| `apps/web/src/features/printing/use-customer-bill-print.ts`, `.test.ts` | Delete | Merged into pos-print |
| `apps/web/src/features/printing/components/session-print-actions-bar.tsx` | Create | Shared action bar from one print handle + derivation |
| `apps/web/src/features/printing/components/session-print-actions-bar.test.tsx` | Create | Bar visibility/wiring tests |
| `apps/web/src/features/printing/components/print-action-menu.tsx` | Modify | Import `StationOption` from `../pos-print` |
| `apps/web/src/lib/printing/service.ts` | Modify | Drop handover storage; pure transport dispatcher |
| `apps/web/src/lib/printing/printing.test.ts` | Modify | Remove handover storage suite/imports |
| `apps/web/src/lib/printing/builders/customer-bill.ts` | Modify | Export `isLiveSettledCheck` for shared eligibility |
| `apps/web/src/stores/use-preferences-store.ts` | Modify | Add `handoverPaper` + setter + legacy migration |
| `apps/web/src/stores/use-preferences-store.test.ts` | Modify | Handover defaults/setter/persist/migration tests |
| `apps/web/src/features/reports/components/print-handover-button.tsx` | Modify | Read/write `handoverPaper` via preferences store |
| `apps/web/src/features/pos/components/{dine-in-panel,check-panel,pending-order-row,pos-view}.tsx` | Modify | One `print` handle + shared bar; remove print props |
| `apps/web/src/features/pos/components/{dine-in-actions,check-panel-actions}.tsx` | Modify | Remove print props/buttons |
| `apps/web/src/features/pending-orders/components/{pending-order-card,pending-orders-view}.tsx` | Modify | One `print` handle + shared bar |
| `apps/web/src/features/pos/components/pending-orders-drawer.tsx` | Modify | Pass one `print` handle to list/row |
| `apps/web/src/features/pos/api/{print-feedback,use-print-feedback,session-corrections,order-settlement}.ts` | Modify | Import new module/types; print port uses unified controller |
| `apps/web/src/features/kds/components/{kds-view,ticket-card}.tsx` | Modify | Import new hook/helpers/types |
| `apps/web/src/features/guest-orders/api/use-guest-inbox.ts` | Modify | Use `usePosPrint` / `PosPrintController` |
| `apps/web/src/features/history/components/sale-detail-sheet.tsx` | Modify | Use `usePosPrint` with single object `onNotify` |
| Related tests (`pos-view`, `dine-in-panel`, `check-panel`, `check-panel-actions`, `dine-in-actions`, `pending-orders-drawer`, `print-feedback`, `session-corrections`, `order-settlement`, `kds-view`) | Modify | Adapt to single handle/derivation/new imports |

---

### Task 1: Preferences handoverPaper + legacy migration + pure PrintService

**Files:**
- Modify: `apps/web/src/stores/use-preferences-store.ts`
- Modify: `apps/web/src/stores/use-preferences-store.test.ts`
- Modify: `apps/web/src/lib/printing/service.ts`
- Modify: `apps/web/src/lib/printing/printing.test.ts`
- Modify: `apps/web/src/features/reports/components/print-handover-button.tsx`

**Interfaces:**
- Produces `HandoverPaperSize`, `HANDOVER_PAPER_SIZES`, `LEGACY_HANDOVER_PAPER_STORAGE_KEY`, `PreferencesState.handoverPaper`, `setHandoverPaper`, `mergePreferences(persisted, current, legacyHandoverPaper?)`.
- Produces `createPrintService(initialTransport?)` without storage/handover methods.

- [ ] **Step 1: Write failing store migration/default tests**

In `use-preferences-store.test.ts` add:
```ts
it("defaults handoverPaper to 80mm, updates it, and persists it", () => {
  expect(usePreferencesStore.getInitialState().handoverPaper).toBe("80mm");
  // memory storage encode/decode via createPreferencesStore(memoryStorage)
  // setter "a4" → parsed pos_preferences.state.handoverPaper === "a4"; fresh store rehydrates "a4"
});

it("migrates a valid legacy open-pos.print.handoverPaper value when preferences lack handoverPaper", async () => {
  // map.set("open-pos.print.handoverPaper", "a4"); (also test existing pos_preferences without handoverPaper)
  // createPreferencesStore(memoryStorage); await store.persist.rehydrate();
  // expect(store.getState().handoverPaper).toBe("a4")
});

it("falls back to 80mm for missing/invalid legacy values and lets persisted handoverPaper win", async () => {
  // legacy "letter" → "80mm"; no key → "80mm"; persisted handoverPaper "a4" + legacy "80mm" → "a4"
});
```
Add `mergePreferences` cases for valid/invalid `handoverPaper` and legacy third argument.

- [ ] **Step 2: Run store tests and confirm RED**

Run: `bun run --cwd apps/web test src/stores/use-preferences-store.test.ts`
Expected: FAIL for missing `handoverPaper`/setter and migration.

- [ ] **Step 3: Implement store preference + migration**

Add `HANDOVER_PAPER_SIZES`, `HandoverPaperSize`, `LEGACY_HANDOVER_PAPER_STORAGE_KEY`, `resolveHandoverPaperSize`, safe sync legacy read at store creation (`readLegacyHandoverPaper(storage?)` handling `StateStorage` or `window.localStorage` with try/catch, ignoring non-string/Promise). `mergePreferences` resolves persisted `handoverPaper` if the saved object has the key (invalid → default), else legacy if valid, else current default. Add default `"80mm"` and `setHandoverPaper`.

- [ ] **Step 4: Run store tests and confirm GREEN**

Run: `bun run --cwd apps/web test src/stores/use-preferences-store.test.ts`
Expected: PASS.

- [ ] **Step 5: Write failing pure-service test changes and implement service trim**

Replace the handoverPaper storage test in `printing.test.ts` with an assertion that the service only routes transports (existing test covers); remove `HANDOVER_PAPER_STORAGE_KEY`/`PrintStorage`/`PrintPaperSize` imports if unused. In `service.ts` remove storage param, `PrintStorage`, `HANDOVER_PAPER_STORAGE_KEY`, `getHandoverPaper`, `setHandoverPaper`, `getSafeBrowserStorage`, `isHandoverPaperSize`. Update `PrintHandoverButton` to `const paper = usePreferencesStore((s) => s.handoverPaper)` + `setHandoverPaper`, options typed `HandoverPaperSize`.

- [ ] **Step 6: Run store/service/print-handover tests and commit**

Run: `bun run --cwd apps/web test src/stores/use-preferences-store.test.ts src/lib/printing/printing.test.ts src/features/reports/components/reports-views.test.tsx`
Expected: PASS.
Commit:
```bash
git add apps/web/src/stores/use-preferences-store.ts apps/web/src/stores/use-preferences-store.test.ts apps/web/src/lib/printing/service.ts apps/web/src/lib/printing/printing.test.ts apps/web/src/features/reports/components/print-handover-button.tsx
git commit -m "refactor(web/printing): move handoverPaper into preferences store"
```

---

### Task 2: Unified POS print core, derivation, and hook

**Files:**
- Create: `apps/web/src/features/printing/pos-print.ts`
- Create: `apps/web/src/features/printing/pos-print.test.ts`
- Create: `apps/web/src/features/printing/use-pos-print.ts`
- Modify: `apps/web/src/lib/printing/builders/customer-bill.ts` (export `isLiveSettledCheck`)

**Interfaces:**
- Produces §5.1 exports of `pos-print.ts` and §5.2 `usePosPrint`.
- Consumes existing builders (`buildKitchenTicketDocuments`, `buildCupLabelDocuments`, `buildPreCheckDocument`, `buildPaymentReceiptDocuments`, `buildCompletedSaleReceiptDocuments`) and `PrintService.printBatch`.

- [ ] **Step 1: Write failing `pos-print.test.ts`**

Build an in-memory `PrintTransport`:
```ts
function createMemoryTransport() {
  const calls: Array<{ docs: readonly PrintDocument[]; options: PrintOptions }> = [];
  const transport: PrintTransport = {
    id: "memory",
    supportedPapers: ["80mm", "58mm", "a4", "label_50x30", "label_40x30"],
    async print(doc, options) { calls.push({ docs: [doc], options }); },
    async printBatch(docs, options) { calls.push({ docs: [...docs], options }); },
  };
  return { transport, calls };
}
function makeDeps(overrides: Partial<PosPrintDeps> = {}) {
  const memory = createMemoryTransport();
  const notices: PrintNotice[] = [];
  const printService = createPrintService(memory.transport);
  return {
    deps: { storeProfile: null, canPrintKitchen: true, canPrintLabels: true, splitByStation: true,
      stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"], kitchenAutoPrint: "kitchen", kitchenPaper: "80mm",
      labelPaper: "label_50x30", labelShowPrice: false, receiptAutoPrint: true, receiptPaper: "80mm",
      receiptShowQr: true, defaultActorName: "Minh", printService,
      onNotify: (notice) => notices.push(notice), ...overrides },
    calls: memory.calls, notices, printService,
  };
}
```
Cover all moved operational scenarios: autoPrintAfterSubmit kitchen/label/off/errors/ADD_ON/skip-kitchen; KDS tickets/labels/single label no price; remake kitchen/label no price; cancellation auto/manual; station helpers/terminal exclusion/reprint keys/printed tracking; DINE_IN wording/order note. Cover all moved bill scenarios: printPreCheck (selected check/QR/empty/error), printSessionReceipt (selected check/isReprint/empty/fallback error), printCompletedSaleReceipt (actor fallback/empty/error), DINE_IN auto payment, TAKEAWAY batch on 80mm & 58mm (single transport batch, docs kinds/order/paper/actor), skip-kitchen receipt-only, empty batch no call, error handling, paper mismatch receipt-only, kitchenAutoPrint label/off/feature-off receipt-only, submit failed/missing receipt-only, receiptAutoPrint off → internal kitchen/label auto-print (no separate collaborator mock), receiptAutoPrint off + submit failed → no-op. Assert notifications via single `notices` array (`{ tone, message }`).

Add `deriveSessionPrintActions` cases:
```ts
// preCheck true for AWAITING_PAYMENT + single OPEN balance>0 + no draft items
// false for balance 0, multiple open checks, editable draft items, and non-AWAITING_PAYMENT phases
// receipt true for SETTLED, balance 0 + non-void payment, balance 0 + COMP adjustment in post-payment phases
// receipt false for 0đ OPEN/other Check with no payment, only void payment, merged check, and AWAITING_PAYMENT/DRAFTING
// kitchenTicket/cupLabel follow capabilities + presence of submitted order ids (independent of receipt/preCheck)
```
Also assert `printSessionReceipt` over 0đ non-settled Check with no payment returns empty + info notice and does not call the transport.

- [ ] **Step 2: Run `pos-print.test.ts` and confirm RED**

Run: `bun run --cwd apps/web test src/features/printing/pos-print.test.ts`
Expected: FAIL/module-not-found for `./pos-print`.

- [ ] **Step 3: Implement `pos-print.ts` and `use-pos-print.ts`**

Move the pure helpers and both controller factories into `pos-print.ts`; replace `printBatch` dep with `printService: PrintService` calling `deps.printService.printBatch(docs, paper)`; replace `notifyInfo`/`notifyError` with one `onNotify({ tone, message })`; build Takeaway single batch inside `autoPrintAfterPayment` via shared internal kitchen-doc builder (no `autoPrintAfterSubmit` dep). Export `isLiveSettledCheck` from `customer-bill.ts` and use it in `deriveSessionPrintActions`:

```ts
export function deriveSessionPrintActions(session, phase, capabilities): SessionPrintActions {
  const openCheck = selectOpenCheck(session);
  const draftItems = session?.draft?.state === "EDITABLE" ? (session.draft.items ?? []) : [];
  const submittedOrders = (session?.orders ?? []).filter((o) => Boolean(o.id));
  return {
    preCheck:
      phase === "AWAITING_PAYMENT" &&
      Boolean(openCheck && (openCheck.balance_vnd ?? 0) > 0) &&
      !hasMultipleOpenChecks(session) &&
      draftItems.length === 0,
    receipt: isPostPaymentPhase(phase) && listLiveChecks(session).some(isLiveSettledCheck),
    kitchenTicket: capabilities.canPrintKitchen && submittedOrders.length > 0,
    cupLabel: capabilities.canPrintLabels && submittedOrders.length > 0,
  };
}
```

Create `use-pos-print.ts` reading features/stations/profile/preferences/actor once and returning `createPosPrintController` memo with toast fallback only when `options.onNotify` absent.

- [ ] **Step 4: Run `pos-print.test.ts` and confirm GREEN**

Run: `bun run --cwd apps/web test src/features/printing/pos-print.test.ts`
Expected: PASS (0 fail).

- [ ] **Step 5: Commit core + hook**

```bash
git add apps/web/src/features/printing/pos-print.ts apps/web/src/features/printing/pos-print.test.ts apps/web/src/features/printing/use-pos-print.ts apps/web/src/lib/printing/builders/customer-bill.ts
git commit -m "refactor(web/printing): consolidate POS print controllers and eligibility"
```

---

### Task 3: Shared print actions bar and panels

**Files:**
- Create: `apps/web/src/features/printing/components/session-print-actions-bar.tsx`
- Create: `apps/web/src/features/printing/components/session-print-actions-bar.test.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-panel.tsx`, `check-panel.tsx`, `dine-in-actions.tsx`, `check-panel-actions.tsx`, `pending-order-row.tsx`
- Modify: `apps/web/src/features/pending-orders/components/pending-order-card.tsx`
- Modify: `apps/web/src/features/printing/components/print-action-menu.tsx`

**Interfaces:**
- Consumes `deriveSessionPrintActions`, `listOrderStations`, `StationOption`, `SessionPrintHandle`, `PosPhase`.
- Produces `SessionPrintActionsBar` with props `{ session, phase, print, receiptPrinted?, receiptLabel?, className? }`.

- [ ] **Step 1: Write failing bar + panel tests**

Write `session-print-actions-bar.test.tsx` using `renderToString` and direct element onClick invocation (or helper) covering: renders nothing when no submitted orders and no eligible check actions; kitchen/label buttons per submitted order when capabilities ON; pre-check hidden when draft items/ambiguous/0-balance, shown for collectible open check; receipt shown for SETTLED/payment/COMP settled checks in post-payment phases and hidden for `0đ` non-settled Check without payment/comp; single button click invokes the matching `print` handle method (`printPreCheck`, `printSessionReceipt(session,{isReprint:...})`, `printOrderKitchenTickets(...,{isReprint:true,stationFilter})`, `printOrderCupLabels`). Update `dine-in-panel.test.tsx`, `check-panel.test.tsx`, `pending-orders-drawer.test.tsx` to pass a `print` handle stub and assert old visible labels/eligibility (ambiguous now hides, not disables). Remove print describes from `check-panel-actions.test.tsx` and `dine-in-actions.test.tsx`.

- [ ] **Step 2: Run bar/panel tests and confirm RED**

Run: `bun run --cwd apps/web test src/features/printing/components/session-print-actions-bar.test.tsx src/features/pos/components/dine-in-panel.test.tsx src/features/pos/components/check-panel.test.tsx src/features/pos/components/pending-orders-drawer.test.tsx`
Expected: FAIL for missing bar/props.

- [ ] **Step 3: Implement bar and switch panels**

Create `SessionPrintActionsBar` per spec §5.3. In `DineInPanel`: replace 8 props with `print?: SessionPrintHandle`, compute `phase = dineInPhase(deriveDineInStatus(session))`, render bar before `DineInActions`, remove print props from `DineInActions`. In `CheckPanel`: replace 8 props with `print?: SessionPrintHandle`, render bar (keep `receiptLabel` default), remove print props from `CheckPanelActions`. In `PendingOrderCard`/`PendingOrderRow`: replace 8 props with `print?: SessionPrintHandle`, render bar with `receiptLabel="In lại hóa đơn"`. Update `PrintActionMenu` `StationOption` import to `../pos-print`. Delete print button JSX/props from `DineInActions` and `CheckPanelActions`.

- [ ] **Step 4: Run bar/panel tests and confirm GREEN**

Run: `bun run --cwd apps/web test src/features/printing/components/session-print-actions-bar.test.tsx src/features/pos/components/dine-in-panel.test.tsx src/features/pos/components/check-panel.test.tsx src/features/pos/components/check-panel-actions.test.tsx src/features/pos/components/dine-in-actions.test.tsx src/features/pos/components/pending-orders-drawer.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit bar + panels**

```bash
git add apps/web/src/features/printing/components/session-print-actions-bar.tsx apps/web/src/features/printing/components/session-print-actions-bar.test.tsx apps/web/src/features/printing/components/print-action-menu.tsx apps/web/src/features/pos/components apps/web/src/features/pending-orders/components/pending-order-card.tsx
git commit -m "refactor(web/printing): share one session print actions bar"
```

---

### Task 4: Wire views and remaining callers; delete old modules

**Files:**
- Delete: `apps/web/src/features/printing/use-operational-print.ts`, `use-operational-print.test.ts`, `use-customer-bill-print.ts`, `use-customer-bill-print.test.ts`
- Modify: `apps/web/src/features/pos/components/pos-view.tsx`, `pending-orders-drawer.tsx` (already Task 3 import update)
- Modify: `apps/web/src/features/pending-orders/components/pending-orders-view.tsx`
- Modify: `apps/web/src/features/pos/api/print-feedback.ts`, `use-print-feedback.ts`, `session-corrections.ts`, `order-settlement.ts`
- Modify: `apps/web/src/features/kds/components/kds-view.tsx`, `ticket-card.tsx`
- Modify: `apps/web/src/features/guest-orders/api/use-guest-inbox.ts`
- Modify: `apps/web/src/features/history/components/sale-detail-sheet.tsx`
- Modify: tests `pos-view.test.tsx`, `print-feedback.test.ts`, `session-corrections.test.ts`, `order-settlement.test.ts`, `kds-view.test.tsx`, pending orders view tests if needed.

**Interfaces:**
- Produces one `usePosPrint` mount in `PosView` and `PendingOrdersView`, passing one `print` handle to panels/drawer/cards and directly as Print theme port to `usePrintFeedback`.
- Consumes `PosPrintController`, `PrintResult`, `PrintNotice`, `CancellationPrintInput`, `AutoPrintAfterPaymentInput/Outcome`, `ALL_STATIONS_PRINTED_KEY`, `isKitchenPrintReprint`, `recordKitchenPrintKey`, `countOrderCupLabels`, `resolveOrderTicketContext`, `listOrderStations`, `findNewlySubmittedOrderId`.

- [ ] **Step 1: Write failing/migrated caller tests**

Update `print-feedback.test.ts` and `session-corrections.test.ts` imports to `@/features/printing/pos-print`; update `order-settlement.test.ts` print scenarios to `createPosPrintController` with an in-memory `PrintTransport` + `createPrintService` (batches recorded by transport); update `kds-view.test.tsx` to `createPosPrintController` with `printService`; update `pos-view.test.tsx` expectations for single-hook wiring/banners; update `pending-orders-view.test.tsx` if its mocks/rendering reference old props (it should now pass `print`).

- [ ] **Step 2: Run affected tests and confirm RED**

Run: `bun run --cwd apps/web test src/features/pos/api/print-feedback.test.ts src/features/pos/api/session-corrections.test.ts src/features/pos/api/order-settlement.test.ts src/features/kds/components/kds-view.test.tsx src/features/pos/components/pos-view.test.tsx src/features/pending-orders/components/pending-orders-view.test.tsx`
Expected: FAIL due to removed imports/hooks/props.

- [ ] **Step 3: Refactor views and callers, delete old files**

- `PosView`: `const print = usePosPrint({ onNotify: handlePrintNotify })`; one notice callback; `usePrintFeedback({ ..., print })`; session-corrections print port via `print`; pass `print` to `DineInPanel`, `CheckPanel`, `PendingOrdersDrawer`; remove `reprintProps` and 8-prop drilling; `PaymentDialog` pre-check calls `print.printPreCheck(session)`; completed sale calls `print.printCompletedSaleReceipt`; post-submit banner helpers imported from `pos-print`.
- `PendingOrdersView`: single `usePosPrint` + single notice callback; pass `print` to each `PendingOrderCard`; `printCompletedSaleReceipt` from `print`.
- `PendingOrdersDrawer`: `PendingOrdersList`/`PendingOrderRow` take `print?: SessionPrintHandle` and pass it through (remove 8 props).
- `print-feedback.ts`, `use-print-feedback.ts`, `session-corrections.ts`, `order-settlement.ts`: update imports/types; comments refer to unified controller; no behavior change.
- `KdsView`: `const print = usePosPrint({ onNotify: handlePrintNotify })`; `RemakePrintMeta` from pos-print; `TicketCard` `listTicketStations` from pos-print.
- `useGuestInboxActions`: `usePosPrint()` / `PosPrintController`.
- `SaleDetailSheet`: `usePosPrint({ onNotify: notifyPrint })` where `notifyPrint = ({ tone, message }) => ...`; `print.printCompletedSaleReceipt`.
- Delete old hook files and tests.

- [ ] **Step 4: Run affected tests and confirm GREEN**

Run the Step 2 command plus `bun run --cwd apps/web test src/features/pending-orders/components/pending-order-card.test.tsx src/features/history/components/sale-detail-sheet.test.tsx src/features/guest-orders/api/use-guest-inbox.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit wiring + deletions**

```bash
git add -A apps/web/src/features apps/web/src/lib/printing
git commit -m "refactor(web/printing): mount unified print handle in POS, KDS, and pending orders"
```

---

### Task 5: Full verification, spec/plan commit, PR

- [ ] **Step 1: Verify completeness against issue "Done when"**

Checklist: one module owns kitchen/labels/pre-check/receipts/Takeaway batching with one `onNotify`; one pure `deriveSessionPrintActions` used by all views; `handoverPaper` in store and service has no storage code; in-memory `PrintTransport` tests cover Takeaway batching and `0đ` eligibility; old files gone; no 8-prop drilling; grep has no stale imports (`use-operational-print`, `use-customer-bill-print`, `getHandoverPaper`, `setHandoverPaper` in production code).

- [ ] **Step 2: Run required checks**

Run:
```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```
Expected: lint clean; all tests pass; build exit 0. Report any unrelated pre-existing failure verbatim instead of fixing unrelated code.

- [ ] **Step 3: Commit docs and check clean tree**

```bash
git add docs/superpowers/specs/2026-12-30-web-pos-printing-design.md docs/superpowers/plans/2026-12-30-web-pos-printing.md
git commit -m "docs: record web POS printing consolidation design and plan"
git status --short
```
Expected: clean status.

- [ ] **Step 4: Push, open PR, wait for green CI, squash-merge, verify issue #96 closed**

Run:
```bash
git push -u origin HEAD
gh pr create --repo Mirai3103/open-pos --base master --title "refactor(web/printing): consolidate POS print controllers and Check reprint eligibility (#96)" --body-file /tmp/pr-body.md
gh pr checks <pr> --repo Mirai3103/open-pos --watch
gh pr merge <pr> --repo Mirai3103/open-pos --squash
gh issue view 96 --repo Mirai3103/open-pos --json state,closedAt
gh pr view <pr> --repo Mirai3103/open-pos --json url,mergeCommit,state
```
Expected: checks green; squash merge succeeds; issue #96 CLOSED; record PR URL and merge commit SHA in `worker_done`.
