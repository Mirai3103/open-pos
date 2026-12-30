# Design Specification: Consolidated Web POS printing module and Check print eligibility

- **Date:** 2026-12-30
- **Status:** Approved (owner delegated end-to-end)
- **Scope:** `apps/web` only — `features/printing/pos-print.ts` + `use-pos-print.ts` (new), `features/printing/use-operational-print.ts` + `use-customer-bill-print.ts` (deleted), `features/printing/components/session-print-actions-bar.tsx` (new), print wiring in `features/pos/`, `features/pending-orders/`, `features/kds/`, `features/guest-orders/`, `features/history/`, `features/reports/components/print-handover-button.tsx`, `lib/printing/service.ts`, `stores/use-preferences-store.ts`, and related tests.
- **Related:** #96, ADR-088, ADR-090, ADR-091, `docs/superpowers/specs/2026-12-27-customer-bills-and-receipt-printing-design.md`, `docs/superpowers/specs/2026-12-27-preparation-stations-and-kitchen-label-printing-design.md`

## 1. Intent

Operational printing (kitchen tickets, cup labels, cancellation/remake tickets) and customer-bill printing (pre-check slips, payment receipts, Takeaway single-batch coordination) are split across two hooks that mount each other, duplicate feature/station/preference subscriptions, and drill 8 print props through POS and Pending Orders views. Check print-eligibility is copy-pasted in four places against raw Check DTOs, with a `0đ` drift bug in `CheckPanelActions` that shows receipt reprint for a `0đ` settled Check with no valid Payment/Comp settlement. `handoverPaper` is stored outside the preferences store in bespoke `localStorage` code inside `lib/printing/service.ts`.

This change merges the two print controllers and a pure `deriveSessionPrintActions(session, phase, capabilities)` into one deep POS printing module over the existing `PrintTransport` seam, moves `handoverPaper` into `usePreferencesStore` with one-time migration of the legacy key, and replaces the duplicated reprint eligibility/action bars in POS and Pending Orders with one shared bar taking one print handle.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. One framework-free POS print module owns kitchen tickets, cup labels, pre-check slips, payment receipts, cancellation/remake docs, and Takeaway single-batch coordination with a single `onNotify({ tone, message })` interface.
2. One pure `deriveSessionPrintActions(session, phase, capabilities)` decides pre-check, receipt, kitchen-ticket, and cup-label availability for POS, Pending Orders, Dine-In, Check, and Table Row/Card views.
3. Receipt reprint eligibility follows one rule everywhere: a live (non-merged) Check is settled when `state === "SETTLED"` OR (`balance_vnd === 0` AND (a non-void Payment exists OR a `COMP` charge adjustment exists)). This matches the receipt builder's `isLiveSettledCheck` and the customer-bill spec.
4. `handoverPaper` lives in `usePreferencesStore` (property + setter, persisted in `pos_preferences`); legacy `localStorage["open-pos.print.handoverPaper"]` values migrate on rehydrate. `lib/printing/service.ts` is a pure transport dispatcher.
5. POS and Pending Orders mount one `usePosPrint` hook each and pass one `print` handle instead of 8 print props. One shared `SessionPrintActionsBar` renders pre-check, receipt reprint, kitchen-ticket reprint, and cup-label reprint actions in all four places.
6. Tests exercise Takeaway receipt + kitchen/label batching and `0đ` eligibility against an in-memory `PrintTransport` adapter and a real `PrintService`; no mocking of internal print collaborators.

### Non-Goals

- No changes to `apps/server`, `apps/android`, `apps/guest`, generated API clients, or dependencies.
- No changes to ADR-088/090/091 `PrintDocument` AST builders or `PrintTransport` contracts.
- No new preferences beyond `handoverPaper`; no settings UI redesign.
- No changes to the print-feedback banner workflow, cancellation/remake business logic, or settlement/session commands beyond swapping their print port to the unified controller.

### Anti-Goals

- Never block or roll back payment, submit, or session closure on a print failure or notification callback failure.
- Never re-introduce a second print hook mount or duplicate `localStorage` read/write for `handoverPaper`.
- Never show receipt reprint for a Check that is neither `SETTLED` nor `balance_vnd === 0` with a valid non-void Payment or `COMP` adjustment.
- Never regress Takeaway single-batch semantics: `[paymentReceipt, ...kitchenDocs]` in one `printBatch` only when `receiptAutoPrint` is ON, `kitchenAutoPrint === "kitchen"`, kitchen printing is enabled, submit succeeded with an order id, and `receiptPaper === kitchenPaper`.

## 3. Constraints & Decisions

- **[call] Preserve ADR-088/090/091.** `pos-print.ts` continues to build pure `PrintDocument` ASTs through existing builders and dispatches only through `PrintService` / `PrintTransport`. Controllers accept a `printService: PrintService` dependency; tests use a real `createPrintService(inMemoryTransport)` over an in-memory `PrintTransport` adapter.
- **[call] Module layout mirrors #94/#97.** Framework-free core and tests live at `features/printing/pos-print.ts` + `pos-print.test.ts`; the thin React adapter lives at `features/printing/use-pos-print.ts`; the shared bar lives at `features/printing/components/session-print-actions-bar.tsx` (+ test). `use-operational-print.ts`, `use-customer-bill-print.ts`, and their old test files are deleted with no shims, aliases, or re-exports.
- **[call] Single `onNotify` interface.** `PrintNotice = { tone: "info" | "error"; message: string }`. `PosPrintDeps.onNotify?: (notice: PrintNotice) => void`; `usePosPrint(options?: { onNotify?: (notice: PrintNotice) => void })` falls back to `toast.info` / `toast.error` when no callback is supplied. All callers (POS view, Pending Orders view, KDS view, History sale detail, Guest inbox) use this one signature.
- **[call] Receipt eligibility follows the spec boundary.** `isLiveSettledCheck` is exported from `lib/printing/builders/customer-bill.ts` and shared by the receipt builder and `deriveSessionPrintActions`. A merged Check is never eligible. `state === "SETTLED"` is eligible; otherwise `balance_vnd === 0` requires at least one non-void Payment or a `COMP` charge adjustment. This fixes the `CheckPanelActions` 0đ bug by making all four views read the one derivation.
- **[call] Pre-check eligibility.** Allowed only when `phase === "AWAITING_PAYMENT"`, there is a live `OPEN` Check with `balance_vnd > 0`, there are not multiple open Checks, and there are no editable draft items. The receipt builder still additionally refuses Checks with no non-withdrawn billable allocation.
- **[call] Ticket/label eligibility.** `kitchenTicket = capabilities.canPrintKitchen && submittedOrderCount > 0`; `cupLabel = capabilities.canPrintLabels && submittedOrderCount > 0`. Per-order printing remains driven by the existing pure builders and empty-order notifications.
- **[call] Handover paper migration is non-destructive and one-time-by-precedence.** `PreferencesState` gains `handoverPaper: "80mm" | "a4"` (default `"80mm"`) and `setHandoverPaper`. `createPreferencesStore(storage?)` reads legacy key `open-pos.print.handoverPaper` once at creation; `mergePreferences` uses the persisted `handoverPaper` when present (valid values kept, invalid fall back to default), otherwise adopts a valid legacy `"80mm" | "a4"` value, otherwise defaults. Missing/invalid legacy values fall back to `"80mm"`; storage exceptions are swallowed. The legacy key is not deleted (avoids losing a migrated value before the next preference write); once any preference write persists `pos_preferences`, the persisted `handoverPaper` takes precedence.
- **[call] Shared bar takes one handle.** `SessionPrintHandle` is the subset of `PosPrintController` the bar needs plus `canPrintKitchen`, `canPrintLabels`, `splitByStation`, `stationOrder`. Panels (`DineInPanel`, `CheckPanel`, `PendingOrderCard`, `PendingOrderRow`) take `print?: SessionPrintHandle` (one prop) instead of the 8 props. `SessionPrintActionsBar` takes `{ session, phase, print, receiptPrinted?, receiptLabel?, className? }`, computes actions via `deriveSessionPrintActions`, and invokes `print` methods. `DineInActions` and `CheckPanelActions` drop their print props/buttons.
- **[call] Dine-In phase for the derivation.** `DineInPanel` derives `phase = dineInPhase(deriveDineInStatus(session))`; `CheckPanel` uses its `phase` prop; Pending Order card/row use the card/order phase already derived from the same helpers.

## 4. Approaches

| Approach | Trade-off |
|---|---|
| **A. One framework-free controller + pure derivation + thin hook + shared bar (chosen)** | Matches the deep-module direction of #94/#97: one source of truth for all print actions and eligibility, testable against a real `PrintService` + in-memory `PrintTransport`, minimal prop drilling. Cost: one larger core file and a coordinated caller/test update. |
| B. Keep two controllers, share only derivation and bar | Less churn in controller tests, but leaves double hook mounts, leaked internal helpers, mismatched `onNotify`, and Takeaway reassembly in two places. Rejected. |
| C. Put all printing in `PosView`/`PendingOrdersView` without a core | Fewer files, but duplicate logic in two views and no framework-free eligibility tests. Rejected. |
| D. Keep `lib/printing/service.ts` handover storage and only mirror into store | Avoids migration code, but leaves two preference mechanisms for the same value. Rejected per issue. |

## 5. Interface

### 5.1 `features/printing/pos-print.ts` (framework-free core)

```ts
export interface PrintNotice {
  tone: "info" | "error";
  message: string;
}
export type PrintNotify = (notice: PrintNotice) => void;

export interface PrintResult {
  printed: boolean;
  count: number;
  kind?: "kitchen" | "label";
  empty?: boolean;
  error?: string;
}

export interface SessionPrintCapabilities {
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
}

export interface SessionPrintActions {
  preCheck: boolean;
  receipt: boolean;
  kitchenTicket: boolean;
  cupLabel: boolean;
}

export function deriveSessionPrintActions(
  session: SalesServiceSessionResponse | null | undefined,
  phase: PosPhase,
  capabilities: SessionPrintCapabilities,
): SessionPrintActions;

export interface SessionPrintHandle extends SessionPrintCapabilities {
  splitByStation: boolean;
  stationOrder: readonly string[];
  printOrderKitchenTickets(
    session: SalesServiceSessionResponse,
    orderId: string,
    opts?: { isReprint?: boolean; stationFilter?: string | null; actorName?: string | null },
  ): Promise<PrintResult>;
  printOrderCupLabels(
    session: SalesServiceSessionResponse,
    orderId: string,
  ): Promise<PrintResult>;
  printPreCheck(
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string },
  ): Promise<PrintResult>;
  printSessionReceipt(
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string; isReprint?: boolean },
  ): Promise<PrintResult>;
}

export interface PosPrintDeps {
  storeProfile: StoreProfileResponse | null;
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
  splitByStation: boolean;
  stationOrder: readonly string[];
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenTicketPaperSize;
  labelPaper: CupLabelPaperSize;
  labelShowPrice: boolean;
  receiptAutoPrint: boolean;
  receiptPaper: ReceiptPaperSize;
  receiptShowQr: boolean;
  defaultActorName: string;
  printService: PrintService;
  onNotify?: PrintNotify;
}

export interface PosPrintController extends SessionPrintHandle {
  autoPrintAfterSubmit(session, submittedOrderId, actorName?): Promise<PrintResult>;
  printCancellationTicket(input: CancellationPrintInput): Promise<PrintResult>;
  autoPrintCancellationTicket(input: CancellationPrintInput): Promise<PrintResult>;
  printKdsTicket(ticket: BoardTicket, opts?): Promise<PrintResult>;
  printKdsLabels(ticket: BoardTicket): Promise<PrintResult>;
  printSingleKdsLabel(ticket: BoardTicket, unit: BoardUnit): Promise<PrintResult>;
  printRemakeDocuments(unit, meta, opts?): Promise<PrintResult>;
  autoPrintAfterRemake(unit, meta): Promise<PrintResult>;
  printCompletedSaleReceipt(sale: SalesCompletedSaleResponse): Promise<PrintResult>;
  autoPrintAfterPayment(input: AutoPrintAfterPaymentInput): Promise<AutoPrintAfterPaymentOutcome>;
}

export function createPosPrintController(deps: PosPrintDeps): PosPrintController;
```

Also exports the existing pure helpers (moved unchanged in behavior): `normalizeServiceMode`, `extractTableNames`, `resolveUnitPriceByOrderItem`, `selectOrderPrintableUnits`, `resolveOrderTicketContext`, `findNewlySubmittedOrderId`, `countOrderCupLabels`, `listOrderStations`, `listTicketStations`, `toKdsPrintableUnit`, `isKitchenPrintReprint`, `recordKitchenPrintKey`, `formatPrintError`, `ALL_STATIONS_PRINTED_KEY`, `EMPTY_KITCHEN_TICKET_MESSAGE`, `EMPTY_CUP_LABEL_MESSAGE`, `EMPTY_PRE_CHECK_MESSAGE`, `EMPTY_SESSION_RECEIPT_MESSAGE`, `EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE`, and types `StationOption`, `CancellationPrintInput`, `RemakePrintMeta`, `AutoPrintAfterPaymentInput`, `AutoPrintAfterPaymentOutcome`.

`autoPrintAfterPayment` owns Takeaway coordination internally (no injected `autoPrintAfterSubmit`):
- `DINE_IN`: only receipt (when `receiptAutoPrint`), no kitchen.
- `TAKEAWAY`: when `receiptAutoPrint` is OFF and submit succeeded with order id → internal auto-print of kitchen or labels per `kitchenAutoPrint` (`kind` mapped to `printedKitchen`/`printedLabels`); when ON → if `kitchenAutoPrint === "kitchen"`, kitchen enabled, papers match, submit succeeded with order id: one `printBatch([receiptDocs, ...kitchenDocs], receiptPaper)`; otherwise receipt only.

### 5.2 `features/printing/use-pos-print.ts` (React adapter)

```ts
export interface UsePosPrintOptions {
  onNotify?: PrintNotify;
}
export function usePosPrint(options?: UsePosPrintOptions): PosPrintController;
```

Reads the three Store Features, active stations, store profile, print preferences (including `handoverPaper` where used), and session actor once; builds one `createPosPrintController` memo over the `printService` singleton; supplies toast fallback only when `options.onNotify` is absent.

### 5.3 `features/printing/components/session-print-actions-bar.tsx`

```ts
export interface SessionPrintActionsBarProps {
  session: SalesServiceSessionResponse | null | undefined;
  phase: PosPhase;
  print: SessionPrintHandle;
  receiptPrinted?: boolean;
  receiptLabel?: string;
  className?: string;
}
```

Renders nothing when the derivation reports no actions. Otherwise renders per submitted order: `PrintActionMenu` for kitchen reprints (`isReprint: true`, station filter) and `In lại tem` for cup labels; then `In tạm tính` when `preCheck`; then the receipt button when `receipt` (label from `receiptLabel` or `receiptPrinted === false ? "In phiếu thanh toán" : "In lại phiếu thanh toán"`, `isReprint: receiptPrinted !== false`).

### 5.4 Preferences & service

- `usePreferencesStore` adds `handoverPaper: HandoverPaperSize` (`"80mm" | "a4"`), `setHandoverPaper`, `HANDOVER_PAPER_SIZES`, `LEGACY_HANDOVER_PAPER_STORAGE_KEY = "open-pos.print.handoverPaper"`.
- `createPrintService(initialTransport?)` drops storage/`getHandoverPaper`/`setHandoverPaper`/`PrintStorage`/`HANDOVER_PAPER_STORAGE_KEY`; keeps `print`, `printBatch`, `registerTransport`, `setActiveTransport`, `getActiveTransport`, `listTransports`.
- `PrintHandoverButton` reads/writes `handoverPaper` through `usePreferencesStore`.

## 6. Implementation

1. Move handover preference into `usePreferencesStore` with legacy migration, strip storage code from `lib/printing/service.ts`, update `PrintHandoverButton` and tests.
2. Create `pos-print.ts` merging both controllers with shared internal document builders (`buildOrderKitchenDocsInternal` used by manual reprint, auto-submit, and Takeaway batch), `deriveSessionPrintActions`, and unified types; create `use-pos-print.ts`.
3. Create `SessionPrintActionsBar`; switch `DineInPanel`, `CheckPanel`, `PendingOrderCard`, `PendingOrderRow` to one `print?: SessionPrintHandle` prop and the bar; remove print buttons from `DineInActions` and `CheckPanelActions`.
4. Delete `use-operational-print.ts`, `use-customer-bill-print.ts`, and their tests; update `PosView`, `PendingOrdersView`, `PendingOrdersDrawer`/list, `KdsView`, `useGuestInboxActions`, `SaleDetailSheet`, `print-feedback.ts`, `use-print-feedback.ts`, `session-corrections.ts`, `order-settlement.ts`, `PrintActionMenu`, `ticket-card.tsx` to the new module/types.
5. Rewrite controller tests in `pos-print.test.ts` over an in-memory `PrintTransport` + real `createPrintService`, plus `deriveSessionPrintActions` matrix including `0đ` settled/no-payment cases and Takeaway batching; add `session-print-actions-bar.test.tsx`; update affected component/store/report tests.

## 7. Test Strategy

- **Core (`pos-print.test.ts`):** all previous operational and customer-bill scenarios through `createPosPrintController` with `printService = createPrintService(inMemoryTransport)`; assert recorded transport batches/options and notices via one `onNotify` array. Explicit Takeaway cases: receipt+kitchen single batch on 80mm and 58mm, mismatch → receipt only, `kitchenAutoPrint: "label"` with `receiptAutoPrint` off → label auto-print through transport, errors → no throw + error notice.
- **Eligibility (`deriveSessionPrintActions` in `pos-print.test.ts`):** pre-check conditions (open positive balance, single check, no editable draft items, AWAITING_PAYMENT only); receipt conditions (`SETTLED`, `balance_vnd === 0` + non-void payment, `COMP` adjustment, rejects 0đ OPEN with no payment/void-only payment, rejects merged, post-payment phase only); ticket/label capability + submitted-order presence.
- **Preferences (`use-preferences-store.test.ts`):** default/setter/persist, legacy valid value migration, missing/invalid legacy fallback, persisted value precedence over legacy, throwing storage safety.
- **Service (`printing.test.ts`):** transport routing and paper validation unchanged; handover storage assertions removed.
- **Shared bar/panels:** bar renders/hides per derivation and calls the single handle; panel tests pass one `print` handle; old panel/actions print-prop tests updated.

## 8. Verification

- `bun run --cwd apps/web test src/features/printing/pos-print.test.ts src/features/printing/components/session-print-actions-bar.test.tsx src/stores/use-preferences-store.test.ts src/lib/printing/printing.test.ts` (targeted, during work)
- `bun run --cwd apps/web lint`
- `bun run --cwd apps/web test`
- `bun run --cwd apps/web build`
- Verify every issue "Done when" checkbox against code + tests; `git status` clean after commits; open PR, wait for green CI, squash-merge, verify issue #96 closed.
