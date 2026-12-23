# POS Sales Screen Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rearrange the POS sales screen (category rail, richer item cards, unified order panel, fuller header) without removing any function.

**Architecture:** Restyle the existing components in place; flows, API hooks and dialogs stay. New logic is small and pure (`lib/draft-quantities.ts`, `header-controls.ts`), and the only state that moves is the pending-orders drawer flag, into a zustand store so the header can open it.

**Tech Stack:** React 19, Tailwind 4 (container queries), Base UI Popover, zustand, TanStack Router/Query, `bun test` with `renderToString`.

**Spec:** `docs/superpowers/specs/2026-12-23-pos-sales-layout-design.md`

## Global Constraints

- `apps/web` only. No backend or API changes. No discount line.
- A control missing from the wireframe is not a removal: every function the app has today stays.
- Current theme tokens only (no raw palette classes; `src/lib/no-raw-palette.test.ts` enforces it).
- Touch targets at least 44px (`min-h-[44px]` or larger).
- F9, F4 and `/` keep their meaning. "Lưu chờ" has no hotkey.
- Usable at 1366×768 with a manager's full navigation; stacked layout below 960px still works.
- Vietnamese copy exactly as written in this plan.
- Tests are server-rendered (`renderToString`); there is no DOM to click. Put logic worth testing in pure functions.
- Work on branch `feat/pos-sales-layout`. Commit by path only: the tree has unrelated modified files (`go.work.sum`, `skills-lock.json`, `.stitch/`, `assets/`, `.superpowers/run/`).
- Plain commit messages with no attribution trailers. Do not push or open a PR without asking.

All commands run from `apps/web`. All paths below are relative to `apps/web/src`.

## Review Focus

1. The same item on two draft lines (two sizes): the card shows the sum, not one line's count. (Task 1)
2. Shift still loading, or its fetch failed: the header says nothing rather than "Chưa mở ca". (Task 5)
3. A session without `sales.operate` (barista): no shift fetch, no "Đơn chờ". (Task 5)
4. A draft line with no size and no modifiers: no empty summary line and no stray "·". (Task 3)
5. A paid takeaway that cannot be cancelled: the icon-only "Hủy đơn" still shows why in visible text. (Task 3)

---

### Task 1: Item card shows shortcut code and in-order quantity

**Files:**
- Create: `features/pos/lib/draft-quantities.ts`, `features/pos/lib/draft-quantities.test.ts`
- Modify: `features/pos/components/menu-item-card.tsx`, `menu-grid.tsx`, `pos-view.tsx`
- Test: `features/pos/components/menu-item-card.test.tsx`, `pos-view.test.tsx`

**Interfaces:**
- Consumes: `getAcronym(text: string): string` from `../lib/search`.
- Produces: `quantityByMenuItem(items: readonly SalesDraftItemResponse[]): Map<string, number>`; `MenuItemCardProps.orderedQuantity?: number`; `MenuGridProps.orderedQuantities?: ReadonlyMap<string, number>`.

- [ ] **Step 1: Write the failing tests**

`draft-quantities.test.ts`:

```ts
it("sums every line of the same menu item and skips lines without one", () => {
  expect(
    quantityByMenuItem([
      { menu_item_id: "a", size_id: "m", quantity: 2 },
      { menu_item_id: "a", size_id: "l", quantity: 1 },
      { menu_item_id: "b" },
      { quantity: 3 },
    ]),
  ).toEqual(new Map([["a", 3], ["b", 1]]));
});
```

Add to `menu-item-card.test.tsx`:

```tsx
it("shows the shortcut code the search box accepts", () => {
  const html = renderToString(<MenuItemCard item={baseItem} onSelect={noop} />);
  expect(html).toMatch(/data-slot="item-code"[^>]*>CFSD</);
});

it("omits the code when the name has no letters or digits", () => {
  const html = renderToString(<MenuItemCard item={{ ...baseItem, name: "—" }} onSelect={noop} />);
  expect(html).not.toContain('data-slot="item-code"');
});

it("shows how many are already in the order, and nothing at zero", () => {
  expect(renderToString(<MenuItemCard item={baseItem} onSelect={noop} orderedQuantity={2} />)).toContain(
    'aria-label="Đang có 2 trong đơn"',
  );
  expect(renderToString(<MenuItemCard item={baseItem} onSelect={noop} orderedQuantity={0} />)).not.toContain(
    "trong đơn",
  );
});

it("gives an item without an image a shorter well", () => {
  const bare = renderToString(<MenuItemCard item={baseItem} onSelect={noop} />);
  expect(bare).toContain("h-16");
  expect(bare).not.toContain("aspect-[16/10]");
  const pictured = renderToString(<MenuItemCard item={{ ...baseItem, image_url: "/a.jpg" }} onSelect={noop} />);
  expect(pictured).toContain("aspect-[16/10]");
});
```

In `pos-view.test.tsx`, test "renders open shift terminal with active session items in draft panel", add:

```tsx
expect(html).toContain('aria-label="Đang có 2 trong đơn"');
```

- [ ] **Step 2: Run to verify they fail**

Run: `bun test src/features/pos/lib/draft-quantities.test.ts src/features/pos/components/menu-item-card.test.tsx src/features/pos/components/pos-view.test.tsx`
Expected: FAIL (module not found; missing code and labels).

- [ ] **Step 3: Implement**

- `quantityByMenuItem`: missing `quantity` counts as 1.
- `MenuItemCard`: "N cỡ" badge moves to top right; quantity badge top left; code is `getAcronym(item.name).toUpperCase()`, bottom right of the price row, `data-slot="item-code"`, monospace, muted. No image (or load error) gives an `h-16` well; drop `min-h-[196px]` in that case. The category label stays.
- `MenuGrid`: pass `orderedQuantities?.get(item.id)` to each card.
- `PosView`: count only the round being drafted:

```ts
const drafting = isDineIn ? dineInStatus.hasEditableDraft : phase === "DRAFTING";
const orderedQuantities = quantityByMenuItem(drafting ? (session?.draft?.items ?? []) : []);
```

- [ ] **Step 4: Run to verify they pass** (same command). Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- src/features/pos
git commit -m "feat(web): show shortcut code and in-order quantity on menu cards"
```

---

### Task 2: Category rail

**Files:**
- Create: `features/pos/components/category-nav.tsx`, `category-nav.test.tsx`
- Modify: `features/pos/components/menu-grid.tsx`

**Interfaces:**
- Produces: `CategoryNav(props: { categories: CatalogSellableCategoryResponse[]; selectedId: string | null; onSelect: (id: string | null) => void })`, rendering `<nav aria-label="Danh mục">`.

- [ ] **Step 1: Write the failing tests**

```tsx
const categories = [
  { id: "c1", name: "Cà phê Việt", items: [{ id: "a" }, { id: "b" }] },
  { id: "c2", name: "Trà", items: [{ id: "c" }] },
];

it("lists Tất cả first with the total, then each category with its count", () => {
  const html = renderToString(<CategoryNav categories={categories} selectedId={null} onSelect={() => {}} />);
  expect(html).toContain('aria-label="Danh mục"');
  expect(html).toMatch(/Tất cả<\/span><span[^>]*>3</);
  expect(html).toMatch(/Cà phê Việt<\/span><span[^>]*>2</);
  expect(html.indexOf("Tất cả")).toBeLessThan(html.indexOf("Cà phê Việt"));
});

it("marks only the selected category as pressed", () => {
  const html = renderToString(<CategoryNav categories={categories} selectedId="c2" onSelect={() => {}} />);
  expect(html.match(/aria-pressed="true"/g)).toHaveLength(1);
  expect(html).toMatch(/aria-pressed="true"[^>]*>(?:(?!<\/button>).)*Trà/s);
});
```

- [ ] **Step 2: Run to verify they fail**

Run: `bun test src/features/pos/components/category-nav.test.tsx`
Expected: FAIL (module not found).

- [ ] **Step 3: Implement**

Move the pill buttons out of `MenuGrid` (keep `playTapChirp`, min height 48px). One `<nav>` element serves both shapes using container queries: `MenuGrid`'s root gets `@container`; below `@min-[640px]` the nav is today's horizontal scrolling row; from `@min-[640px]` it is a left column about `w-44` that scrolls vertically, with a "Danh mục" heading (hidden in row form) and counts right-aligned. Search bar and grid sit in the column beside it.

- [ ] **Step 4: Run** `bun test src/features/pos` — Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- src/features/pos
git commit -m "feat(web): move POS categories into a side rail"
```

---

### Task 3: Takeaway order panel and "Lưu chờ"

**Files:**
- Create: `features/pos/components/service-mode-switch.tsx`
- Modify: `features/pos/components/draft-panel.tsx`, `draft-item-row.tsx`, `pos-order-panel.tsx`
- Test: `features/pos/components/draft-panel.test.tsx`

**Interfaces:**
- Consumes: `checkout.nextCustomer()` from `useCheckoutFlow` (already clears the session pointer and resets checkout state; the draft stays on the server).
- Produces: `ServiceModeSwitch(props: { mode: "TAKEAWAY" | "DINE_IN"; onTakeaway?: () => void; children?: React.ReactNode })`; `DraftPanelProps.onHold?: () => void`.

- [ ] **Step 1: Update and add the tests**

In `draft-panel.test.tsx`:
- Row test: expect `"Vừa (M) · 50% đường · Bánh Flan"` in place of the separate modifier string, and `` `${formatVND(38000)}/món` ``.
- Panel layout test: drop "Khách mua mang về"; expect `"3 món trong đơn"` and `href="/tables"`.
- "Hủy đơn" helper becomes:

```ts
const button = (html: string) => html.match(/<button[^>]*aria-label="Hủy đơn"[^>]*>/)?.[0] ?? "";
```

  and its three assertions that used `toContain("Hủy đơn")` / the hint keep working against the opening tag.

Add:

```tsx
it("keeps the refund-first reason visible next to the icon button", () => {
  const paid = { ...mockSessionWithItems, state: "ACTIVE", checks: [{ id: "c1", effective_received_vnd: 50000 }] } as SalesServiceSessionResponse;
  expect(render(null, paid)).toMatch(/<p[^>]*>Hoàn tiền cho khách trước khi hủy đơn/);
});

it("shows no summary line for an item with no size or modifiers", () => {
  const html = renderToString(
    <DraftItemRow item={mockItemUnavailable} onEdit={mock()} onQuantityChange={mock()} onRemove={mock()} />,
  );
  expect(html).not.toContain('data-slot="item-options"');
  expect(html).not.toContain("·");
});

describe("DraftPanel Lưu chờ", () => {
  const renderPanel = (session: SalesServiceSessionResponse) =>
    renderToString(
      <DraftPanel session={session} isShiftOpen onEditItem={() => {}} onQuantityChange={() => {}}
        onRemoveItem={() => {}} onCheckout={() => {}} canCheckout onHold={() => {}} />,
    );
  const hold = (html: string) => html.match(/<button[^>]*>Lưu chờ<\/button>/)?.[0] ?? "";

  it("is offered once the draft has items", () => {
    expect(hold(renderPanel(mockSessionWithItems))).not.toBe("");
    expect(hold(renderPanel(mockSessionWithItems))).not.toContain('disabled=""');
  });

  it("is disabled on an empty draft", () => {
    expect(hold(renderPanel(mockEmptySession))).toContain('disabled=""');
  });
});
```

- [ ] **Step 2: Run** `bun test src/features/pos/components/draft-panel.test.tsx` — Expected: FAIL.

- [ ] **Step 3: Implement**

- `ServiceModeSwitch`: segmented "Tại bàn" then "Mang đi", with `children` as the trailing action. TAKEAWAY: "Mang đi" is the active, non-clickable segment; "Tại bàn" is a `Link to="/tables"`. DINE_IN: "Tại bàn" active; "Mang đi" is a button calling `onTakeaway`. Segments at least 44px tall.
- `DraftPanel`, top to bottom: switch with an icon-only "Hủy đơn" (`aria-label="Hủy đơn"`, same `disabled`/`title` rules); the refund hint paragraph as today; a line with "Đơn mang đi #N" and `` `${totalQuantity} món trong đơn` `` (sum of quantities); items; "Tạm tính" and "Tổng cộng"; the cash/VietQR toggle; a row with "Lưu chờ" (secondary, disabled when there are no items or no `onHold`) beside "Thanh toán (F9)" (primary, wider). The old Mang đi/Tại bàn block and receipt icon header go.
- `DraftItemRow`: name and line total on the first row; `data-slot="item-options"` line joining size name and modifier names with " · ", rendered only when non-empty (replaces the size chip); availability badge and note as today; bottom row has `` `${formatVND(unitPrice)}/món` `` left, then delete button and stepper right. Row must fit a 320px panel.
- `PosOrderPanel`: pass `onHold={checkout.nextCustomer}` to `DraftPanel`.

- [ ] **Step 4: Run** `bun test src/features/pos` — Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- src/features/pos
git commit -m "feat(web): restyle the takeaway order panel and add Lưu chờ"
```

---

### Task 4: Dine-in and check panels match

**Files:**
- Modify: `features/pos/components/dine-in-header.tsx`, `dine-in-panel.tsx`, `check-panel.tsx`, `pos-order-panel.tsx`
- Test: `features/pos/components/dine-in-header.test.tsx`, `dine-in-panel.test.tsx`

**Interfaces:**
- Consumes: `ServiceModeSwitch` (Task 3).
- Produces: `DineInHeaderProps.onTakeaway: () => void`; `DineInPanelProps.onTakeaway: () => void`.

- [ ] **Step 1: Write the failing tests**

Add `onTakeaway={noop}` to every existing `DineInHeader` and `DineInPanel` render, then add to `dine-in-header.test.tsx`:

```tsx
it("keeps the mode switch, the table chip and the service number", () => {
  const html = renderToString(<DineInHeader session={session} onChangeTables={noop} onMerge={noop} onTakeaway={noop} />);
  expect(html).toContain("Mang đi");
  expect(html).toContain('aria-label="Đổi bàn (Bàn 4)"');
  expect(html).toContain("#4 · Khách dùng tại bàn");
});
```

- [ ] **Step 2: Run** `bun test src/features/pos/components/dine-in-header.test.tsx` — Expected: FAIL.

- [ ] **Step 3: Implement**

- `DineInHeader`: `ServiceModeSwitch mode="DINE_IN"`; below it a table chip (label `sessionTableLabel(session)` plus a chevron, `aria-label={`Đổi bàn (${label})`}`, `title="Đổi bàn"`, opens `onChangeTables`), a "Gộp bàn" button beside it, and `` `#${service_number} · Khách dùng tại bàn` `` as one string.
- `DineInPanel` passes `onTakeaway` through; `PosOrderPanel` passes `onTakeaway={checkout.nextCustomer}`. `useDineInFlow` already resets on session change, so nothing else to clear.
- `CheckPanel`: remove the receipt icon box so its header starts with the title line, matching the draft panel. Content and actions unchanged.

- [ ] **Step 4: Run** `bun test src/features/pos` — Expected: PASS (`pos-view.test.tsx` still finds "Đổi bàn", "Khách dùng tại bàn", "Về sơ đồ bàn").

- [ ] **Step 5: Commit**

```bash
git add -- src/features/pos
git commit -m "feat(web): align dine-in and check panels with the new order panel"
```

---

### Task 5: Header with shift status, "Đơn chờ" and user menu

**Files:**
- Create: `components/layout/header-controls.ts`, `header-controls.test.ts`, `shift-status-badge.tsx`, `user-menu.tsx`, `features/pos/components/pending-orders-header-button.tsx`
- Modify: `components/layout/pos-header.tsx`, `features/pos/hooks/use-pending-orders.ts`, `features/pos/components/pending-orders-drawer.tsx`, `menu-grid.tsx`, `pos-view.tsx`, `features/pos/index.ts`
- Test: `features/pos/components/pending-orders-drawer.test.tsx`

**Interfaces:**
- Produces:

```ts
salesHeaderControls(capabilities: readonly string[], pathname: string): { showShift: boolean; showPendingOrders: boolean }
shiftStatusLabel(shift: { state?: string } | null | undefined, isLoading: boolean, isError: boolean): string | null
initialsOf(name: string | null | undefined): string
collapsesInactiveTabs(tabCount: number): boolean
usePendingDrawerStore // zustand: { isOpen: boolean; setOpen(open: boolean): void; toggle(): void }
PendingOrdersHeaderButton() // exported from "@/features/pos"
```

`usePendingOrders()` keeps its current return type.

- [ ] **Step 1: Write the failing tests**

```ts
it("offers sales controls only to sessions that can sell, and Đơn chờ only on the sales screen", () => {
  expect(salesHeaderControls(["sales.operate"], "/")).toEqual({ showShift: true, showPendingOrders: true });
  expect(salesHeaderControls(["sales.operate"], "/tables")).toEqual({ showShift: true, showPendingOrders: false });
  expect(salesHeaderControls(["preparation.operate"], "/")).toEqual({ showShift: false, showPendingOrders: false });
});

it("names the shift state and stays silent when it is unknown", () => {
  expect(shiftStatusLabel({ state: "OPEN" }, false, false)).toBe("Đã mở ca");
  expect(shiftStatusLabel(null, false, false)).toBe("Chưa mở ca");
  expect(shiftStatusLabel({ state: "CLOSED" }, false, false)).toBe("Chưa mở ca");
  expect(shiftStatusLabel({ state: "RECONCILING" }, false, false)).toBe("Đang chốt ca");
  expect(shiftStatusLabel(undefined, true, false)).toBeNull();
  expect(shiftStatusLabel(undefined, false, true)).toBeNull();
});

it("takes initials from the first and last word", () => {
  expect(initialsOf("Quản lý Demo")).toBe("QD");
  expect(initialsOf("  lan ")).toBe("L");
  expect(initialsOf(null)).toBe("?");
});

it("collapses inactive tabs only when there are more than four", () => {
  expect(collapsesInactiveTabs(4)).toBe(false);
  expect(collapsesInactiveTabs(5)).toBe(true);
});
```

In `pending-orders-drawer.test.tsx`, "shows the count and the ready badge": replace the `"Đơn đang chờ (3)"` assertion with `toContain("Đơn chờ")` and `toContain("(3)")`.

- [ ] **Step 2: Run** `bun test src/components/layout src/features/pos/components/pending-orders-drawer.test.tsx` — Expected: FAIL.

- [ ] **Step 3: Implement**

- `usePendingOrders` reads `isOpen` from `usePendingDrawerStore`. `PosView` closes the drawer on unmount (`setOpen(false)` in an effect cleanup).
- `PendingOrdersButton`: label "Đơn chờ " (`sr-only 2xl:not-sr-only`), then `(N)` as one string, ready badge and F4 as today.
- `PosView` no longer passes `headerAction`; remove that prop from `MenuGrid`. It renders `PendingOrdersDrawer` in the loading and menu-error returns too, so the header button is never dead.
- `ShiftStatusBadge`: calls `useCurrentShift()`; renders nothing when the label is null; dot coloured by state (success when open, warning otherwise). Mounted only when `showShift`, so no forbidden fetch.
- `UserMenu`: `Popover` whose trigger shows name and workspace (initials below `2xl`), with "Khóa màn hình" and "Đăng xuất" as 48px rows, keeping today's `disabled`, chirp and mutation calls. `WORKSPACE_LABELS` moves here.
- `PosHeader`, right side in order: shift badge, "Từ bàn", "Đơn chờ", clock, sound, user menu. Below `2xl` the text labels of the right-side controls are `sr-only`; icons, counts, dot and initials remain. When `collapsesInactiveTabs(navItems.length)`, inactive desktop tabs are icon-only below `2xl` (label `sr-only`, plus `title`). The `lg` drawer navigation is unchanged.

- [ ] **Step 4: Run the whole suite, type check and lint**

Run: `bun test && bun run build && bun run lint`
Expected: all pass, no new lint warnings.

- [ ] **Step 5: Check in the running app**

Start Postgres and the API (`task --list` at the repo root shows the server targets), then `bun run dev`. At 1366×768 and 1920×1080, signed in as a manager, confirm:
- header fits on one line, no horizontal overflow;
- category rail filters; `/` focuses search;
- adding items updates the card badge; "Lưu chờ" empties the panel and the order appears under "Đơn chờ"; F4 and the header button both open it;
- "Hủy đơn", cash/VietQR, "Thanh toán (F9)", item edit and delete work;
- on a dine-in table: table chip, "Gộp bàn", "Mang đi", "Gửi bếp", "Về sơ đồ bàn" work;
- below 960px the screen stacks and categories are a horizontal row;
- "Khóa màn hình" and "Đăng xuất" work from the user menu.

Report what was and was not checked, with screenshots at both sizes.

- [ ] **Step 6: Commit**

```bash
git add -- src/components/layout src/features/pos
git commit -m "feat(web): add shift status, pending orders and user menu to the POS header"
```
