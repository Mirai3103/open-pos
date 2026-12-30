# Web Catalog Editor Orchestration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deepen one Catalog Editor workflow module over the existing `Executor` seam, fix the pre-save retired-group detach bug in both item and category modals, fold retired-group derivation into the item editor model and delete `views.ts` / `item-inheritance.ts`.

**Architecture:** A framework-agnostic `CatalogSave` port wraps ADR-062 execution (`runPlan` + PIN + refetch + sound + `results`/`saving` state). Three observable editor controllers (`createItemEditor`, `createCategoryEditor`, `createGroupEditor`) build on that port and own form, validation errors, partial-create resume, transactional-on-success detach, and retirement confirmation. React hooks adapt the controllers with `useSyncExternalStore`; modals become thin views. The item editor model owns inheritance helpers and derives one `ItemRetiredGroups` object passed to `ItemFormPanel`. `LinkerView` keeps its `linker.ts` model and shares `createCatalogSave` only.

**Tech Stack:** TypeScript 7, React 19, Bun test (`bun:test`), TanStack Query/Router, oxlint.

**Spec:** [`docs/superpowers/specs/2026-12-30-web-catalog-editor-design.md`](../specs/2026-12-30-web-catalog-editor-design.md)

## Global Constraints

- Scope: `apps/web/src/features/catalog/**` and its tests; `routes/_app/manage/catalog.tsx` changes only its view-parser import.
- Do not edit `apps/web/src/features/catalog/api/execute-command.ts` (issue #95 owns it); do not touch other features or shared libs (#95, #98).
- Preserve ADR-062: planned sequence of existing catalog commands, re-planned against refreshed server state on retry; never a composite backend command.
- No server or Android changes; no new dependencies.
- Preserve all Vietnamese copy, validation rules, command plans, and PIN rules. The only behavior change is fixing pre-save group detach.
- Tests use `bun:test`, `renderToString` for panels; no DOM/renderHook harness.

## Review Focus

1. **Detach on cancelled/failed save**: local form must keep the retired group when `save(steps)` returns `ok: false` or `cancelled: true`, in both item and category editors; only success applies `forget*Group` (Tasks 2, 3).
2. **Partial-create retry**: after create succeeded and a later step failed, `onCreated(id)` switches modal to edit mode; retry plans against the created id and never repeats the create command (Task 2).
3. **Uploaded image retry**: a failed save after `item.image.set` succeeded clears the form image to `keep`; retry never re-uploads the blob (Task 2).
4. **Retired-group model scope**: banner uses saved item/category retired groups; inherited rows follow the category picked in the form and exclude saved retired exclusions; `ItemFormPanel` no longer recomputes (Tasks 1, 3).
5. **Retirement**: entity retire failure returns the error to `RetireDialog` without closing; saved size/option removal queues a pending retirement locally without calling the Executor (Task 2).

---

### Task 1: Item editor model (fold inheritance + derive retired groups)

**Files:**
- Create: `apps/web/src/features/catalog/lib/item-editor-model.ts`
- Create: `apps/web/src/features/catalog/lib/item-editor-model.test.ts`
- Modify: `apps/web/src/features/catalog/lib/catalog-model.ts`
- Modify: `apps/web/src/features/catalog/lib/sellable-preview.ts`
- Modify: `apps/web/src/features/catalog/components/items-view.tsx`
- Modify: `apps/web/src/features/catalog/components/item-form-panel.tsx` (import only in this task)
- Delete: `apps/web/src/features/catalog/lib/item-inheritance.ts`
- Delete: `apps/web/src/features/catalog/lib/item-inheritance.test.ts`

**Interfaces:**
- Produces: `inheritedGroupIds`, `effectiveGroupIds`, `changeCategory`, `toggleExcluded`, `toggleDirect` (same signatures as before), `ItemRetiredGroups`, `deriveItemRetiredGroups(input)`.

- [ ] **Step 1: Write failing tests for `deriveItemRetiredGroups` and inheritance**

Test cases in `item-editor-model.test.ts`:
- moved cases from `item-inheritance.test.ts` (`inheritedGroupIds`, `effectiveGroupIds`, `changeCategory`, `toggleExcluded`, `toggleDirect`);
- `deriveItemRetiredGroups` with saved category `c-tea` (`retiredGroupIds: ["g-inh", "g-excluded"]`), selected category `c-coffee` (`retiredGroupIds: ["g-sel", "g-excluded"]`), snapshot `retiredDirectGroupIds: ["g-direct"]`, `retiredExcludedGroupIds: ["g-excluded"]` returns `direct: [g-direct]`, `inherited: [g-inh]`, `selectedInherited: [g-sel]`, `hasOffOption: false`;
- `hasOffOption` true when `snapshot.unorderable` is `{ reason: "GROUP_UNSATISFIABLE", groupId: "g-ice", groupName: "Mức đá" }` and `model.groups` has an unavailable option in `g-ice`; false otherwise;
- snapshot `null` returns empty `direct`/`inherited` and still derives `selectedInherited` from the selected category.

Run: `bun test apps/web/src/features/catalog/lib/item-editor-model.test.ts`
Expected: FAIL (module missing).

- [ ] **Step 2: Implement `item-editor-model.ts`**

Move the helpers verbatim from `item-inheritance.ts`; add:

```ts
export interface ItemRetiredGroups {
  direct: readonly CatRetiredGroup[];
  inherited: readonly CatRetiredGroup[];
  selectedInherited: readonly CatRetiredGroup[];
  hasOffOption: boolean;
  onDetach?: (groupId: string, groupName: string, scope: DetachScope) => void;
}

export function deriveItemRetiredGroups(input: {
  snapshot: CatItem | null;
  model: CatalogModel;
  selectedCategoryId: string;
  onDetach?: (groupId: string, groupName: string, scope: DetachScope) => void;
}): ItemRetiredGroups;
```

Use `import type` for `CatItem`, `CatCategory`, `CatalogModel`, `CatRetiredGroup`, `ItemForm`, `DetachScope`; keep `catalog-model.ts` importing runtime helpers from this module.

- [ ] **Step 3: Update importers and delete old files**

`catalog-model.ts`, `sellable-preview.ts`, `items-view.tsx`, `item-form-panel.tsx` import the moved helpers from `./item-editor-model` / `../lib/item-editor-model`. Delete `item-inheritance.ts` and `item-inheritance.test.ts`.

Run: `bun test apps/web/src/features/catalog/lib/item-editor-model.test.ts`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/features/catalog/lib/item-editor-model.ts apps/web/src/features/catalog/lib/item-editor-model.test.ts apps/web/src/features/catalog/lib/catalog-model.ts apps/web/src/features/catalog/lib/sellable-preview.ts apps/web/src/features/catalog/components/items-view.tsx apps/web/src/features/catalog/components/item-form-panel.tsx
git rm apps/web/src/features/catalog/lib/item-inheritance.ts apps/web/src/features/catalog/lib/item-inheritance.test.ts
git commit -m "refactor(web/catalog): fold item inheritance into item editor model"
```

---

### Task 2: Catalog Editor module over the Executor seam

**Files:**
- Create: `apps/web/src/features/catalog/lib/catalog-editor.ts`
- Create: `apps/web/src/features/catalog/lib/catalog-editor.test.ts`

**Interfaces:**
- Produces:
  - `SaveOutcome = RunOutcome & { cancelled: boolean }`
  - `CatalogSaveState`, `CatalogSave`, `CatalogSaveDeps`, `createCatalogSave(deps)`
  - `retireCatalogEntity(save, kind, id, name, retirement): Promise<string | null>`
  - `CatalogEditorState<TForm, TRetiring>`, `CatalogEditorDeps`, `CatalogEditor<TForm, TRetiring>`
  - `createItemEditor(initialProps: ItemEditorProps, deps: CatalogEditorDeps): ItemEditor`
  - `createCategoryEditor(initialProps: CategoryEditorProps, deps: CatalogEditorDeps): CategoryEditor`
  - `createGroupEditor(initialProps: GroupEditorProps, deps: CatalogEditorDeps): GroupEditor`
  - Each editor exposes `setProps(props)` so actions read the latest snapshot and callbacks while the form stays as opened.

- [ ] **Step 1: Write failing interface tests with a fake Executor**

`catalog-editor.test.ts` (fake `Executor` records commands, returns `{ created: "item", id }` / `{ created: "category", id }` / `{ created: "option", id, name }`, or throws `new ApiError(409, "CONFLICT", "boom")`):

- `createCatalogSave`: empty plan no exec/refetch; PIN needed → `requestPin` once, passes pin to executor; `requestPin` null → `cancelled: true`, no exec/refetch; failure sets `results` and awaits `refetch`.
- item detach success: snapshot with `retiredDirectGroupIds: ["g-old"]`, `model.retiredGroups` has `g-old`, `scope: "item"` → executor sees `item.groups` with `directGroupIds` without `g-old`; form `directGroupIds` drops `g-old`; `onSaved("Đã gỡ nhóm “Topping cũ” khỏi món")`.
- item detach server failure: executor throws on `item.groups` → form still has `g-old` in `directGroupIds`, `onSaved` not called.
- item detach cancelled: save port returns `{ ok: false, cancelled: true, results: [], created: { optionIds: {} } }` → form still has `g-old`, `onSaved` not called.
- category detach success/failure/cancelled: same with `snapshot.retiredGroupIds: ["g-old"]` and `category.groups` command; form `groupIds` unchanged on failure/cancel, group removed on success; success message `Đã gỡ nhóm “Topping cũ” khỏi danh mục “Trà”`.
- PIN cancel on item save: price change plan, `requestPin: async () => null`, fake executor not called, form unchanged, `onClose`/`onSaved` not called.
- item partial-create resume: create returns `i-new`, next step throws; `onCreated("i-new")` called; update props snapshot to the created item; retry save executes remaining steps against `itemId: "i-new"` and never a second `item.create`; success calls `onSaved` + `onClose`.
- category partial-create resume: create returns `c-new`, later step throws; `onCreated("c-new")` called; retry has no second `category.create`.
- image-upload clearing: form has `image: { kind: "upload", blob, previewUrl }`; fake executor completes `item.create`, `item.image.set`, then throws on `item.groups`; after save `form.image.kind === "keep"`; after snapshot refresh retry plan contains no `item.image.set`.
- retirement: item/category/group entity retire success sends `*.retire`, returns `null`, calls `onSaved`/`onClose`; failure returns mapped error, no close; `removeSize` + `confirmRetire` queues `retiredSizes` and removes row without calling executor; group `removeRow` + `confirmRetire` queues `retiredOptions`.
- validation: empty item name sets `errors.name`, calls `errorSound`, executor not called.

Run: `bun test apps/web/src/features/catalog/lib/catalog-editor.test.ts`
Expected: FAIL (module missing).

- [ ] **Step 2: Implement `catalog-editor.ts`**

Implement `createCatalogSave`, `retireCatalogEntity`, shared `createEditorBase`, and the three factories (initial props + `setProps`) per spec §4.1–4.2. Key rules:
- `save()` checks `saving`, validates, stores errors, buzzes on errors, plans with existing `plan*Save`, awaits `save`, on `ok` calls `onSaved` + `onClose`, on failure handles `onCreated` and item image `keep`.
- `detachRetiredGroup` plans and awaits `save`; apply `forget*Group` + `onSaved` only when `outcome.ok && !outcome.cancelled`.
- `confirmRetire` handles local size/option rows first, else `retireCatalogEntity`; return errors.

Run: `bun test apps/web/src/features/catalog/lib/catalog-editor.test.ts`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add apps/web/src/features/catalog/lib/catalog-editor.ts apps/web/src/features/catalog/lib/catalog-editor.test.ts
git commit -m "feat(web/catalog): add catalog editor orchestration module"
```

---

### Task 3: Wire modals, shared save hook, and single retired-group panel prop

**Files:**
- Create: `apps/web/src/features/catalog/api/use-catalog-editor.ts`
- Modify: `apps/web/src/features/catalog/api/use-catalog-admin.ts`
- Modify: `apps/web/src/features/catalog/components/item-form-modal.tsx`
- Modify: `apps/web/src/features/catalog/components/category-form-modal.tsx`
- Modify: `apps/web/src/features/catalog/components/group-form-modal.tsx`
- Modify: `apps/web/src/features/catalog/components/item-form-panel.tsx`
- Modify: `apps/web/src/features/catalog/components/item-form-panel.test.tsx`

**Interfaces:**
- Consumes: Task 1 (`deriveItemRetiredGroups`, `ItemRetiredGroups`) and Task 2 (controllers, `CatalogSave`).
- Produces: `useCatalogSave()` returning `{ controller, save, isSaving, results }`; `useRetireEntity()`; `useItemEditor`, `useCategoryEditor`, `useGroupEditor` returning `{ editor, state }`.

- [ ] **Step 1: Update `item-form-panel.test.tsx` to the single `retired` prop and run it red**

Replace the six retired props with `retired: ItemRetiredGroups`; move exclusion filtering assertion to the model test; keep banner/direct/inherited/both/selected-category/unsatisfiable tests. Run: `bun test apps/web/src/features/catalog/components/item-form-panel.test.tsx` → FAIL (prop mismatch / missing behavior).

- [ ] **Step 2: Refactor `item-form-panel.tsx`**

Remove the six props and the `retiredInherited` recompute; read `p.retired.direct`, `p.retired.inherited`, `p.retired.selectedInherited`, `p.retired.hasOffOption`, `p.retired.onDetach`. Keep `selectedCategory` lookup only for the row button label. Run panel test → PASS.

- [ ] **Step 3: Share the save controller and retire helper in `use-catalog-admin.ts`**

`useCatalogSave` creates `createCatalogSave({ exec: executeCommand, requestPin, refetch: invalidate, feedback })` once via `useState` and exposes `{ controller, save, isSaving, results }` from `useSyncExternalStore(controller.subscribe, controller.getState, controller.getState)`. `requestPin` wraps `useManagerApprovalStore.getState().promptApproval` with the existing title/description/confirmLabel and returns `null` on catch. `useRetireEntity` calls `retireCatalogEntity(controller, ...)`.

- [ ] **Step 4: Add `use-catalog-editor.ts`**

Hooks create their controller once via `useState` with the initial props, sync latest props with `editor.setProps(props)` in `useEffect`, and return `{ editor, state }` from `useSyncExternalStore(editor.subscribe, editor.getState, editor.getState)`. Pass `errorSound: playErrorBuzz`; the save controller already owns success/error sounds.

- [ ] **Step 5: Rewrite the three modals as thin views**

- `ItemFormModal`: uses `useItemEditor`, derives `retired` once with `deriveItemRetiredGroups({ snapshot, model, selectedCategoryId: state.form.categoryId, onDetach: (id, name, scope) => void editor.detachRetiredGroup(id, name, scope) })`; passes `form/errors/isEdit/busy/results/.../retired` to `ItemFormPanel`; `RetireDialog` wired to `state.retiring`, `editor.setRetiring`, `editor.confirmRetire`; keeps `useNavigate` deep-link and `onOpenGroup` close behavior; `onPickImage` → `void editor.pickImage(file)`; `onRemoveSize` → `editor.removeSize(key)`.
- `CategoryFormModal`: uses `useCategoryEditor({ snapshot, model, preparationStationsEnabled: features.preparationStations, onClose, onCreated, onSaved })`; computes panel `retiredGroups` from `snapshot.retiredGroupIds` + `model.retiredGroups`; `onDetachRetiredGroup` → `void editor.detachRetiredGroup(id, name)`; `RetireDialog` → `editor.setRetiring({ kind: "category" })` / `editor.confirmRetire`.
- `GroupFormModal`: uses `useGroupEditor({ snapshot, onClose, onSaved })`; keeps local `focusKey` for Enter-to-add; `addRow` uses `editor.setForm`; `removeRow` → `editor.removeRow`; `retireWarning` from `state.retiring?.kind === "group" && snapshot`; `RetireDialog` wired to `editor.confirmRetire`.

- [ ] **Step 6: Run targeted tests + build/lint**

Run: `bun test apps/web/src/features/catalog/components/item-form-panel.test.tsx apps/web/src/features/catalog/lib/catalog-editor.test.ts`
Expected: PASS.
Run: `bun run --cwd apps/web build` and `bun run --cwd apps/web lint`
Expected: exit 0.

- [ ] **Step 7: Commit**

```bash
git add apps/web/src/features/catalog/api/use-catalog-admin.ts apps/web/src/features/catalog/api/use-catalog-editor.ts apps/web/src/features/catalog/components/item-form-modal.tsx apps/web/src/features/catalog/components/category-form-modal.tsx apps/web/src/features/catalog/components/group-form-modal.tsx apps/web/src/features/catalog/components/item-form-panel.tsx apps/web/src/features/catalog/components/item-form-panel.test.tsx
git commit -m "refactor(web/catalog): wire editors to catalog editor workflow"
```

---

### Task 4: Inline `views.ts` and final verification

**Files:**
- Modify: `apps/web/src/features/catalog/components/catalog-nav.tsx`
- Modify: `apps/web/src/features/catalog/components/catalog-nav.test.tsx`
- Modify: `apps/web/src/features/catalog/components/catalog-view.tsx`
- Modify: `apps/web/src/routes/_app/manage/catalog.tsx`
- Delete: `apps/web/src/features/catalog/lib/views.ts`
- Delete: `apps/web/src/features/catalog/lib/views.test.ts`

- [ ] **Step 1: Move view keys + parser into `catalog-nav.tsx` and move tests**

Add `CATALOG_VIEWS`, `CatalogViewKey`, `parseCatalogView` to `catalog-nav.tsx`; move parse cases into `catalog-nav.test.tsx`; update `catalog-view.tsx` and `routes/_app/manage/catalog.tsx` imports; delete `views.ts` and `views.test.ts`.

Run: `bun test apps/web/src/features/catalog/components/catalog-nav.test.tsx`
Expected: PASS.

- [ ] **Step 2: Full verification**

Run:
- `bun run --cwd apps/web lint`
- `bun run --cwd apps/web test`
- `bun run --cwd apps/web build`

Expected: all pass.

- [ ] **Step 3: Commit**

```bash
git add apps/web/src/features/catalog/components/catalog-nav.tsx apps/web/src/features/catalog/components/catalog-nav.test.tsx apps/web/src/features/catalog/components/catalog-view.tsx apps/web/src/routes/_app/manage/catalog.tsx
git rm apps/web/src/features/catalog/lib/views.ts apps/web/src/features/catalog/lib/views.test.ts
git commit -m "refactor(web/catalog): inline catalog view keys into nav"
```
