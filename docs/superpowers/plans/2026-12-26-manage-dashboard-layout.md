# Manage Dashboard Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn the Quản lý area into a full-screen dashboard with a left sidebar.

**Architecture:** `AppLayout` stops rendering `PosHeader` on `/manage/*`. `ManageLayout` becomes a sidebar plus a content header. The header's right-hand controls move into a `ShellControls` component that both headers render.

**Tech Stack:** React 19, TanStack Router, Tailwind 4, existing `Sheet` component, `bun test`.

**Spec:** `docs/superpowers/specs/2026-12-26-manage-dashboard-layout-design.md`

## Global Constraints

- All paths are under `apps/web`; run commands from there.
- Branch `feat/manage-dashboard-layout`. One commit per task, no `Co-Authored-By` trailer, one PR at the end.
- Do not stage `go.work.sum`, `skills-lock.json`, `.stitch/`, `.superpowers/` or `assets/`.
- No new dependencies. No changes to routes, guards or capabilities.
- Nothing outside `/manage/*` changes in look or behaviour.
- Use existing design tokens only; touch targets stay at least 44px (`min-h-[48px]` for nav rows).

## Review Focus

- A barista (no `sales.operate`) opens Quản lý: there is a way out to Bếp KDS. (Task 1 test)
- Inventory feature off: no empty "Kho" heading. (Task 1 test)
- Below `lg`: choosing a drawer item closes the drawer. (Task 3 visual check)
- Long store name: truncates inside the sidebar, does not widen it. (Task 3 visual check)
- At 1024px width, no page scrolls sideways as a whole. (Task 3 visual check)

---

### Task 1: Grouped navigation data

**Files:**
- Modify: `src/features/manage/lib/tabs.ts`
- Modify: `src/features/manage/components/availability-board.tsx:66` (hint text)
- Test: `src/features/manage/lib/tabs.test.ts`

**Interfaces:**
- Produces:
  - `type ManageGroup = "Thực đơn" | "Kho" | "Quán"`; `ManageTab` gains `group: ManageGroup`.
  - `groupTabs(tabs: readonly ManageTab[]): { group: ManageGroup; tabs: ManageTab[] }[]`: groups in the order above, empty ones left out.
  - `activeTabLabel(pathname: string): string`: label of the tab whose `to` equals the path or prefixes it with `/`; `"Quản lý"` otherwise.
  - `manageExit(held: readonly string[]): { to: "/" | "/kds"; label: string; hotkey?: "F1" } | null`

`MANAGE_TABS` order and labels:

| group | to | label |
|---|---|---|
| Thực đơn | `/manage/availability` | Món tạm hết |
| Thực đơn | `/manage/catalog` | Thực đơn & Topping |
| Kho | `/manage/ingredients` | Nguyên liệu |
| Kho | `/manage/stock` | Tồn kho |
| Kho | `/manage/recipes` | Công thức & Giá vốn |
| Quán | `/manage/staff` | Nhân viên |
| Quán | `/manage/store` | Thông tin Quán & VietQR |

- [ ] **Step 1: Update the tests**

Change the old labels (`"Kho & Món Tạm Hết"` → `"Món tạm hết"`, `"Kho"` → `"Tồn kho"`) and the expected route order to the table above. Add:

```ts
describe("sidebar groups", () => {
  it("leaves out a group with nothing in it", () => {
    expect(groupTabs(permittedTabs(MANAGER)).map((g) => g.group)).toEqual(["Thực đơn", "Quán"]);
    expect(groupTabs(permittedTabs(["catalog.manage_availability"])).map((g) => g.group)).toEqual(["Thực đơn"]);
  });

  it("puts Kho between Thực đơn and Quán when the feature is on", () => {
    const groups = groupTabs(permittedTabs([...MANAGER, "inventory.administer"], ["inventory"]));
    expect(groups.map((g) => g.group)).toEqual(["Thực đơn", "Kho", "Quán"]);
  });
});

describe("page title", () => {
  it("names the current page, sub-paths included", () => {
    expect(activeTabLabel("/manage/stock")).toBe("Tồn kho");
    expect(activeTabLabel("/manage/stock/abc")).toBe("Tồn kho");
    expect(activeTabLabel("/manage")).toBe("Quản lý");
  });
});

describe("way out of Quản lý", () => {
  it("sends a seller to the counter with F1", () => {
    expect(manageExit(["sales.operate", "preparation.operate"])).toEqual({ to: "/", label: "Về Quầy thu ngân", hotkey: "F1" });
  });

  it("sends a barista to the KDS", () => {
    expect(manageExit(["catalog.manage_availability", "preparation.operate"])).toEqual({ to: "/kds", label: "Về Bếp KDS" });
  });

  it("offers nothing to a session with neither", () => {
    expect(manageExit(["catalog.manage_availability"])).toBeNull();
  });
});
```

- [ ] **Step 2:** `bun test src/features/manage/lib/tabs.test.ts`. Expected: FAIL, `groupTabs` not exported.
- [ ] **Step 3:** Implement in `tabs.ts`; change the hint in `availability-board.tsx` to "Thêm món ở mục Thực đơn & Topping để bật/tắt tại đây."
- [ ] **Step 4:** `bun test`. Expected: all pass.
- [ ] **Step 5:** Commit `feat(web): group the manage navigation`.

### Task 2: Share the header controls

**Files:**
- Create: `src/components/layout/shell-controls.tsx`
- Modify: `src/components/layout/pos-header.tsx`

**Interfaces:**
- Produces: `ShellControls({ showShift, showPendingOrders }: { showShift: boolean; showPendingOrders: boolean }): ReactElement`

- [ ] **Step 1:** Move from `PosHeader` into `ShellControls`, unchanged and in this order: `ShiftStatusBadge`, the "Từ bàn" button, `PendingOrdersHeaderButton`, `HeaderClock`, the sound toggle, and `GuestInboxDrawer`, with their hooks (`useGuestInbox({ enableChime: true })`, `useGuestInboxDrawerStore`, `useSound`, the close-when-disabled effect). It returns a fragment so the parent's flex gap applies. `PosHeader` renders `<ShellControls {...controls} />` followed by `<UserMenu />`.
- [ ] **Step 2:** `bun test && bun run build && bun run lint`. Expected: pass. This is a pure move; the existing header looks identical.
- [ ] **Step 3:** Commit `refactor(web): extract the header controls`.

### Task 3: Sidebar and dashboard shell

**Files:**
- Create: `src/features/manage/components/manage-sidebar.tsx`
- Modify: `src/features/manage/components/manage-layout.tsx` (rewrite)
- Modify: `src/routes/_app.tsx`
- Modify: `src/features/manage/components/count-badge.tsx` (comments: "tab" is now a sidebar item)
- Modify: `src/features/store/components/store-profile-view.tsx:78` (remove its `<h1>`; the content header carries the title)

**Interfaces:**
- Consumes: `groupTabs`, `activeTabLabel`, `manageExit`, `permittedTabs` (Task 1); `ShellControls` (Task 2).
- Produces: `ManageSidebar({ counters, onNavigate }: { counters: Partial<Record<string, ReactNode>>; onNavigate?: () => void }): ReactElement`. `ManageLayout`'s props do not change.

- [ ] **Step 1:** `ManageSidebar`, a full-height flex column on `bg-card`:
  - top: `BrandLogo variant="mark"` and `useStoreName()` (truncated), subtitle "Quản lý";
  - `<nav aria-label="Quản lý">`, scrolls on its own, one small uppercase heading per group. Rows are `Link`s with `group` in the class (the counters depend on it), icon, truncated label, counter pushed right. Active: `bg-foreground text-background font-bold` and `aria-current="page"`; inactive styles as in today's tab bar;
  - bottom: the `manageExit` link (with a `kbd` when it has a hotkey), then `UserMenu`.
  `onNavigate` fires when any link is clicked.
- [ ] **Step 2:** `ManageLayout`: a row of `<aside className="hidden w-64 shrink-0 border-r border-border lg:block">` and a column holding a `h-16` content header and the scrolling `<main>` (keep `mx-auto w-full max-w-7xl space-y-6 p-4 sm:p-6 lg:p-8`).
  - Header left: a `lg:hidden` menu button (`aria-label="Mở menu điều hướng"`) opening a `Sheet side="left"` (`w-72 p-0`, with an `sr-only` `SheetTitle` "Quản lý") around `ManageSidebar`, closed by `onNavigate`; then `<h1>` with `activeTabLabel(pathname)`.
  - Header right: `<ShellControls showShift={salesHeaderControls(capabilities, pathname).showShift} showPendingOrders={false} />`.
  - F1 stays enabled only for `sales.operate`.
- [ ] **Step 3:** In `AppLayout`, do not render `PosHeader` when `pathname === "/manage" || pathname.startsWith("/manage/")`.
- [ ] **Step 4:** `bun test && bun run build && bun run lint`. Expected: pass.
- [ ] **Step 5:** Run the app (`bun run dev` with the backend up) and check at 1440px, 1024px and 800px:
  - as a manager: every sidebar page; counters readable on the active row; bell, shift badge, clock, sound and user menu present; F1 returns to the counter and the sales header is back;
  - as a barista: only "Món tạm hết", and "Về Bếp KDS" works;
  - at 800px the drawer opens and closes on selection;
  - a long store name truncates; no whole-page sideways scroll. Fix any page the narrower width breaks.
- [ ] **Step 6:** Commit `feat(web): lay out Quản lý as a dashboard with a sidebar`.
