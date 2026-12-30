# Web Catalog Editor orchestration and transactional group detach

Date: 2026-12-30
Status: implemented
Issue: #102

Items marked **[call]** were decided by the author, not by the owner.

## 1. Intent

The three Catalog form modals (Menu Item, Menu Category, Modifier Group) repeat the
same save/resume/retire workflow by hand and have no tests. That duplication hides a
data-loss bug: detaching a retired Modifier Group calls `forgetItemGroup` /
`forgetCategoryGroup` on local form state **before** `await save(steps)` resolves, so
a failed or cancelled save strips the group from the open form while the server still
has the attachment. The item editor also derives retired-group state twice — once in
`item-form-modal.tsx` and again inside `item-form-panel.tsx` — through six separate
panel props.

Verified against HEAD `684d3853` (issue line numbers were taken at `5d40cd0c`):

| Claim | Current evidence |
| --- | --- |
| Pre-save mutation on detach | `item-form-modal.tsx:99` calls `setForm((f) => forgetItemGroup(f, groupId))` before `save(steps)` at L100; `category-form-modal.tsx:52` calls `setForm((f) => forgetCategoryGroup(f, groupId))` before `save(steps)` at L53. A failed or cancelled save leaves local state without the attachment. |
| Untested duplicated orchestration | `item-form-modal.tsx` (188L), `category-form-modal.tsx` (114L), `group-form-modal.tsx` (106L), `catalog-view.tsx`, `categories-view.tsx`, `groups-view.tsx` have 0 tests. Validation → buzz → plan → `save` → partial-create `onCreated` → uploaded-image clearing → `RetireDialog` is repeated 3×. |
| Wide, redundant modal ↔ panel seam | `item-form-panel.tsx` (553L) takes 24 props, six of them retired-group concerns (`retiredDirectGroups`, `retiredInheritedGroups`, `retiredGroups`, `retiredExcludedGroupIds`, `groupHasOffOption`, `onDetachRetiredGroup`), and recomputes `retiredInherited` at L218–221. |
| Shallow `lib/` files | `lib/views.ts` (7L) and `lib/item-inheritance.ts` (44L) split a small editing model across extra files. |

## 2. Goals and non-goals

### Goals

- One Catalog Editor workflow module owns form state, validation + error feedback,
  ADR-062 multi-command execution, partial-create resume (`NEW_ID` → edit mode),
  transactional-on-success retired-group detach, and retirement confirmation for
  Menu Item, Menu Category, and Modifier Group editors.
- Detaching a retired Modifier Group updates local form state only when the save
  resolves `ok && !cancelled` in both `ItemFormModal` and `CategoryFormModal`.
- The item editor derives retired-group state once and passes one compact object to
  `ItemFormPanel`, which no longer recomputes inherited retired groups.
- Fold `lib/item-inheritance.ts` into the item editor model; delete both
  `lib/item-inheritance.ts` and `lib/views.ts`.
- Interface tests with an in-memory fake `Executor` cover PIN cancel, failed detach,
  partial-create resume, image-upload clearing, and retirement.

### Non-goals

- No server or API changes; no composite backend command. ADR-062 stays intact: a
  web save remains a planned sequence of existing catalog commands, re-planned
  against refreshed server state on retry.
- No new dependencies; no test harness for React hooks/DOM (the repo tests pure
  modules and renders panels with `renderToString`).
- No rewrite of `LinkerView`'s assignment model (`lib/linker.ts`) or its draft state.
- No unrelated changes to item cards, availability screens, station manager, or
  other features.

## 3. Approaches and decisions

| Decision | Considered | Chosen | Why |
| --- | --- | --- | --- |
| Where orchestration lives | (A) React hooks per modal; (B) pure workflow functions called from existing modals; (C) framework-agnostic observable editor controllers | **C** **[call]** | Owns form/errors/results/retiring state and async transitions; can be driven directly in Bun tests with a fake `Executor`; React hooks stay thin adapters (`useSyncExternalStore`). |
| Save/PIN/refetch/sound seam | (A) duplicate PIN + `runPlan` inside editors; (B) one shared `CatalogSave` port built over `Executor` | **B** **[call]** | Single implementation of ADR-062 execution, PIN prompt once per plan needing one, refetch even on failure, sound cues. Production passes `executeCommand`; tests pass a fake `Executor`. |
| `LinkerView` | (A) fold into Catalog Editor; (B) keep `linker.ts` and draft model, share `createCatalogSave` | **B** **[call]** | Its batch-assignment draft is a different editing model; sharing the save/feedback controller removes duplicated PIN/refetch wiring without widening the editor seam. |
| Detach mutation timing | (A) optimistic then rollback; (B) apply `forget*Group` only after `outcome.ok && !outcome.cancelled` | **B** (required by issue) | Local form stays consistent with server state on PIN cancel or server error; success strips the group and shows the existing confirmation message. |
| Retired-group model | (A) keep six props, move recompute; (B) one `retired: ItemRetiredGroups` object derived once by the item editor model | **B** **[call]** | Single derivation site; fields: `direct`, `inherited`, `selectedInherited`, `hasOffOption`, `onDetach`. Banner keeps saved scope; inherited rows follow the category picked in the form. |
| Item inheritance move | (A) leave `item-inheritance.ts`; (B) fold into `lib/item-editor-model.ts` | **B** (required by issue) | The model owns inheritance helpers plus retired-group derivation; `catalog-model.ts`, `sellable-preview.ts`, `items-view.tsx`, and `item-form-panel.tsx` import from it. |
| `views.ts` inline | (A) move into the route; (B) move into `catalog-nav.tsx` | **B** **[call]** | The nav owns the canonical pill list, so `CATALOG_VIEWS`, `CatalogViewKey`, and `parseCatalogView` live beside the pills; the route and `catalog-view.tsx` import from there. |
| React binding | Manual `useState` mirror per modal; or `useSyncExternalStore` over editor state | **`useSyncExternalStore` hooks** **[call]** | Snapshots are immutable objects, so external store updates re-render reliably; latest modal props are read through a ref updated in an effect. |

No business-rule change beyond fixing the pre-save detach bug. All Vietnamese copy,
messages, validation rules, command plans, and PIN rules remain as they are.

## 4. Interface

### 4.1 Save port (`lib/catalog-editor.ts`)

```ts
export interface StepResult { /* unchanged in lib/run-plan.ts */ }

export type SaveOutcome = RunOutcome & { cancelled: boolean };

export interface CatalogSaveState {
  saving: boolean;
  results: StepResult[] | null;
}

export interface CatalogSave {
  save(steps: readonly Step[]): Promise<SaveOutcome>;
  getState(): CatalogSaveState;
  subscribe(listener: () => void): () => void;
}

export interface CatalogSaveDeps {
  /** executeCommand in production; in-memory fake Executor in tests. */
  exec: Executor;
  /** Manager PIN for a plan that needs one; null when the Manager cancels. */
  requestPin: () => Promise<string | null>;
  /** Refetches catalog data after a completed attempt (not on PIN cancel or empty plan). */
  refetch?: () => Promise<void> | void;
  feedback?: { success?: () => void; error?: () => void };
}

export function createCatalogSave(deps: CatalogSaveDeps): CatalogSave;
export async function retireCatalogEntity(
  save: CatalogSave,
  kind: RetireKind,
  id: string,
  name: string,
  retirement: Retirement,
): Promise<string | null>;
```

`createCatalogSave.save` matches today's `useCatalogSave`: empty plans return
`{ ok: true, cancelled: false, results: [], created: { optionIds: {} } }` with no
refetch; a plan needing a PIN calls `requestPin` once and returns
`{ ok: false, cancelled: true, ... }` without calling `exec` or `refetch` when it
returns `null`; otherwise it runs `runPlan`, records results, plays success/error
feedback, and awaits `refetch` in `finally` before clearing `saving`.

### 4.2 Editor controllers (`lib/catalog-editor.ts`)

```ts
export interface CatalogEditorState<TForm, TRetiring> {
  form: TForm;
  errors: FieldErrors;
  results: StepResult[] | null;
  saving: boolean;
  retiring: TRetiring | null;
}

export interface CatalogEditorDeps {
  save: CatalogSave;
  /** Played when validation or image loading fails before any save runs. */
  errorSound?: () => void;
}

export interface CatalogEditor<TForm, TRetiring> {
  getState(): CatalogEditorState<TForm, TRetiring>;
  subscribe(listener: () => void): () => void;
  setForm(next: TForm | ((form: TForm) => TForm)): void;
  setFieldError(field: string, message: string | null): void;
  setRetiring(retiring: TRetiring | null): void;
}
```

Factories take the initial props plus `CatalogEditorDeps`; controllers expose
`setProps(props)` so later actions read the latest refetched snapshot, selected
category, feature flags, and callbacks while the form stays as opened:

```ts
export function createItemEditor(initialProps: ItemEditorProps, deps: CatalogEditorDeps): ItemEditor;
export function createCategoryEditor(initialProps: CategoryEditorProps, deps: CatalogEditorDeps): CategoryEditor;
export function createGroupEditor(initialProps: GroupEditorProps, deps: CatalogEditorDeps): GroupEditor;
```

- Item: `ItemEditorProps = { snapshot, model, defaultCategoryId, onClose, onCreated, onSaved }`.
  `ItemRetiring = { kind: "item" } | { kind: "size"; key; name }`.
  Actions: `setProps(props)`, `save()`, `pickImage(file)`, `removeSize(key)`,
  `detachRetiredGroup(groupId, groupName, scope)`, `confirmRetire(retirement)`.
- Category: `CategoryEditorProps = { snapshot, model, preparationStationsEnabled, onClose, onCreated, onSaved }`.
  `CategoryRetiring = { kind: "category" }`.
  Actions: `setProps(props)`, `save()`, `detachRetiredGroup(groupId, groupName)`,
  `confirmRetire(retirement)`.
- Group: `GroupEditorProps = { snapshot, onClose, onSaved }`.
  `GroupRetiring = { kind: "group" } | { kind: "option"; key; name }`.
  Actions: `setProps(props)`, `save()`, `removeRow(key)`, `confirmRetire(retirement)`.

Behaviour per action:

- `save()`: guard against concurrent save; validate form; on field errors store
  errors + error sound and return without calling the save port; plan with the
  existing `plan*Save` against the current snapshot/form/model; call `save(steps)`.
  Cancelled → return unchanged. Ok → `onSaved(message)` + `onClose()`. Failed →
  for item/category, if there was no snapshot and `outcome.created.itemId` /
  `categoryId` exists, call `onCreated(id)` so the parent switches the modal to
  edit mode; for item, if any result is `item.image.set` with status `done`, switch
  the form image to `{ kind: "keep" }` so a retry never re-uploads the blob.
- `detachRetiredGroup(...)`: compute steps/message from the current snapshot/form
  via `planEditorDetach` / `planDetachRetiredGroupFromCategory`; empty plan → no-op;
  await `save(steps)`; **only if `outcome.ok && !outcome.cancelled`** apply
  `forgetItemGroup` / `forgetCategoryGroup` to the latest form and call `onSaved`.
  Failure or cancellation leaves the form untouched.
- `confirmRetire(retirement)`: local saved row (`size`/`option`) → remove row via
  `removeSizeRow` / `removeOptionRow` with the retirement queued, close dialog,
  return `null`; saved entity → `retireCatalogEntity` and on success clear
  `retiring`, call `onSaved("Đã ngừng bán …")` and `onClose()`; on failure return
  the error message so `RetireDialog` shows it and stays open.

### 4.3 Item editor model (`lib/item-editor-model.ts`)

Moves the five helpers from `item-inheritance.ts` (`inheritedGroupIds`,
`effectiveGroupIds`, `changeCategory`, `toggleExcluded`, `toggleDirect`) and adds:

```ts
export interface ItemRetiredGroups {
  direct: readonly CatRetiredGroup[];
  /** Retired groups inherited by the saved item's category (banner). */
  inherited: readonly CatRetiredGroup[];
  /** Retired groups inherited by the category picked in the form (rows). */
  selectedInherited: readonly CatRetiredGroup[];
  /** True when the unsatisfiable group has an option still switched off. */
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

`deriveItemRetiredGroups` applies `snapshot.retiredExcludedGroupIds` to both
inherited lists and defaults the excluded list to `[]` for a new item.
`ItemFormPanel` replaces the six retired props with `retired: ItemRetiredGroups`;
the banner reads `retired.direct` / `retired.inherited` / `retired.hasOffOption` /
`retired.onDetach`, and the selected-category rows read `retired.selectedInherited`.

### 4.4 React adapters

- `api/use-catalog-admin.ts`: `useCatalogSave()` creates one `CatalogSave` over
  `executeCommand` + `useManagerApprovalStore.promptApproval` + `useInvalidateCatalog`
  + sounds, exposing `{ controller, save, isSaving, results }` via
  `useSyncExternalStore`; `useRetireEntity()` delegates to `retireCatalogEntity`.
- `api/use-catalog-editor.ts`: `useItemEditor`, `useCategoryEditor`,
  `useGroupEditor` create their controller once per mounted modal, sync latest props
  with `editor.setProps(props)` in an effect, and return `{ editor, state }` from
  `useSyncExternalStore`.

## 5. Implementation

| File | Action |
| --- | --- |
| `apps/web/src/features/catalog/lib/item-editor-model.ts` | Create — folded inheritance helpers + `deriveItemRetiredGroups` |
| `apps/web/src/features/catalog/lib/item-editor-model.test.ts` | Create — inheritance + retired-group derivation tests |
| `apps/web/src/features/catalog/lib/catalog-editor.ts` | Create — `CatalogSave`, `createCatalogSave`, `retireCatalogEntity`, three editor controllers |
| `apps/web/src/features/catalog/lib/catalog-editor.test.ts` | Create — fake-Executor interface tests |
| `apps/web/src/features/catalog/api/use-catalog-admin.ts` | Modify — shared save controller + `retireCatalogEntity` |
| `apps/web/src/features/catalog/api/use-catalog-editor.ts` | Create — modal editor hooks |
| `apps/web/src/features/catalog/components/item-form-modal.tsx` | Modify — thin view over item editor |
| `apps/web/src/features/catalog/components/category-form-modal.tsx` | Modify — thin view over category editor; detach fixed |
| `apps/web/src/features/catalog/components/group-form-modal.tsx` | Modify — thin view over group editor |
| `apps/web/src/features/catalog/components/item-form-panel.tsx` | Modify — one `retired` prop; no inherited recompute |
| `apps/web/src/features/catalog/components/item-form-panel.test.tsx` | Modify — new prop shape |
| `apps/web/src/features/catalog/components/catalog-nav.tsx` | Modify — inline view keys + `parseCatalogView` |
| `apps/web/src/features/catalog/components/catalog-nav.test.tsx` | Modify — parse tests moved here |
| `apps/web/src/features/catalog/components/catalog-view.tsx` | Modify — import `CatalogViewKey` from nav |
| `apps/web/src/routes/_app/manage/catalog.tsx` | Modify — import view parser from nav |
| `apps/web/src/features/catalog/lib/item-inheritance.ts` (+test) | Delete |
| `apps/web/src/features/catalog/lib/views.ts` (+test) | Delete |
| `apps/web/src/features/catalog/lib/catalog-model.ts`, `sellable-preview.ts`, `components/items-view.tsx`, `components/item-form-panel.tsx` | Modify — import inheritance helpers from item editor model |

`routes/_app/manage/catalog.tsx` is the direct caller of `parseCatalogView`; it is
updated only for the import move.

## 6. Test strategy

Test the observable interface with an in-memory fake `Executor` (records commands,
returns `{ created: "item" | "category" | "option", id }`, or throws `ApiError`):

- **Item & category detach**: server failure leaves `directGroupIds` / `groupIds`
  unchanged and does not call `onSaved`; a cancelled save outcome leaves them
  unchanged; success calls the detach command(s), applies `forget*Group`, and
  calls `onSaved` with the existing message.
- **PIN cancel**: a priced item save with `requestPin` resolving `null` calls no
  Executor command, leaves the form unchanged, and does not close the modal.
- **Partial-create resume**: fake Executor creates the item/category, then a later
  step fails; `onCreated(id)` fires; after the snapshot refreshes to the created
  entity, a retry plans against the created id (no second create command) and
  succeeds.
- **Image-upload clearing**: create + `item.image.set` succeed, a later step fails;
  form image becomes `{ kind: "keep" }` and a retry plan contains no
  `item.image.set`.
- **Retirement**: entity retire success sends `*.retire`, calls `onSaved`/`onClose`;
  failure returns the error message and leaves the dialog state; saved size/option
  removal queues a retirement locally without calling the Executor.
- **Validation**: invalid form sets errors, plays the error sound, and never calls
  the Executor.
- **Retired-group model**: derivation tests cover direct/inherited/selected lists,
  exclusion filtering, unsatisfiable `hasOffOption`, and a new item with no
  snapshot; panel SSR tests cover the single `retired` prop.
- **Catalog view parsing**: `parseCatalogView` tests move to `catalog-nav.test.tsx`.

## 7. Verification

Run from the worktree root after the last edit:

- `bun run --cwd apps/web lint`
- `bun run --cwd apps/web test`
- `bun run --cwd apps/web build`

All three must pass before opening the PR; CI runs the full frontend job.
