import { messageForError } from "@/lib/error-messages";
import type { CatCategory, CatGroup, CatItem, CatalogModel, Retirement } from "./catalog-model";
import {
  categoryFormFrom,
  forgetCategoryGroup,
  forgetItemGroup,
  groupFormFrom,
  itemFormFrom,
  removeOptionRow,
  removeSizeRow,
  type CategoryForm,
  type GroupForm,
  type ItemForm,
} from "./forms";
import { resizeToWebp } from "./image-resize";
import { runPlan, type Executor, type RunOutcome, type StepResult } from "./run-plan";
import {
  planCategorySave,
  planDetachRetiredGroupFromCategory,
  planEditorDetach,
  planGroupSave,
  planItemSave,
  planNeedsPin,
  planRetire,
  type DetachScope,
  type RetireKind,
  type Step,
} from "./save-plan";
import { hasErrors, validateCategoryForm, validateGroupForm, validateItemForm, type FieldErrors } from "./validation";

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
  /** Executes one catalog command: executeCommand in production, an in-memory fake in tests. */
  exec: Executor;
  /** Manager PIN for a plan that needs one; null when the Manager cancels. */
  requestPin: () => Promise<string | null>;
  /** Refetches catalog data after a completed attempt so a retry re-plans against fresh state (ADR-062). */
  refetch?: () => Promise<void> | void;
  feedback?: { success?: () => void; error?: () => void };
}

const EMPTY_OUTCOME: RunOutcome = { ok: true, results: [], created: { optionIds: {} } };

/** Shared ADR-062 save pipeline: one PIN per plan that needs it, run in order, refetch, feedback. */
export function createCatalogSave(deps: CatalogSaveDeps): CatalogSave {
  let state: CatalogSaveState = { saving: false, results: null };
  const listeners = new Set<() => void>();
  const set = (patch: Partial<CatalogSaveState>) => {
    state = { ...state, ...patch };
    for (const listener of listeners) listener();
  };

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    async save(steps) {
      if (steps.length === 0) return { ...EMPTY_OUTCOME, cancelled: false };
      let pin: string | null = null;
      if (planNeedsPin(steps)) {
        pin = await deps.requestPin();
        if (pin === null) return { ...EMPTY_OUTCOME, ok: false, cancelled: true };
      }
      set({ saving: true, results: null });
      try {
        const outcome = await runPlan(steps, deps.exec, pin);
        set({ results: outcome.results });
        if (outcome.ok) deps.feedback?.success?.();
        else deps.feedback?.error?.();
        return { ...outcome, cancelled: false };
      } finally {
        await deps.refetch?.();
        set({ saving: false });
      }
    },
  };
}

/** Runs one entity retirement; resolves to an error message or null. */
export async function retireCatalogEntity(
  save: CatalogSave,
  kind: RetireKind,
  id: string,
  name: string,
  retirement: Retirement,
): Promise<string | null> {
  const outcome = await save.save(planRetire(kind, id, name, retirement));
  if (outcome.ok) return null;
  return outcome.results.find((r) => r.status === "failed")?.error ?? "Không thể ngừng bán";
}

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

interface EditorBase<TForm, TRetiring> extends CatalogEditor<TForm, TRetiring> {
  patch(patch: Partial<CatalogEditorState<TForm, TRetiring>>): void;
  buzz(): void;
  run(steps: readonly Step[]): Promise<SaveOutcome>;
}

function createEditorBase<TForm, TRetiring>(initialForm: TForm, deps: CatalogEditorDeps): EditorBase<TForm, TRetiring> {
  const saveState = deps.save.getState();
  let state: CatalogEditorState<TForm, TRetiring> = {
    form: initialForm,
    errors: {},
    results: saveState.results,
    saving: saveState.saving,
    retiring: null,
  };
  const listeners = new Set<() => void>();
  const patch = (next: Partial<CatalogEditorState<TForm, TRetiring>>) => {
    state = { ...state, ...next };
    for (const listener of listeners) listener();
  };
  deps.save.subscribe(() => {
    const { saving, results } = deps.save.getState();
    patch({ saving, results });
  });

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    patch,
    buzz: () => deps.errorSound?.(),
    run: (steps) => deps.save.save(steps),
    setForm(next) {
      const form = typeof next === "function" ? (next as (form: TForm) => TForm)(state.form) : next;
      patch({ form });
    },
    setFieldError(field, message) {
      const errors = { ...state.errors };
      if (message === null) delete errors[field];
      else errors[field] = message;
      patch({ errors });
    },
    setRetiring(retiring) {
      patch({ retiring });
    },
  };
}

export interface ItemEditorProps {
  snapshot: CatItem | null;
  model: CatalogModel;
  defaultCategoryId: string;
  onClose: () => void;
  onCreated: (itemId: string) => void;
  onSaved: (message: string) => void;
}

export type ItemRetiring = { kind: "item" } | { kind: "size"; key: string; name: string };

export type ItemEditorState = CatalogEditorState<ItemForm, ItemRetiring>;

export interface ItemEditor extends CatalogEditor<ItemForm, ItemRetiring> {
  /** Replaces the props read by later actions; the initial form stays as opened. */
  setProps(props: ItemEditorProps): void;
  save(): Promise<void>;
  pickImage(file: File): Promise<void>;
  removeSize(key: string): void;
  detachRetiredGroup(groupId: string, groupName: string, scope: DetachScope): Promise<void>;
  confirmRetire(retirement: Retirement): Promise<string | null>;
}

/** Drives the Menu Item form modal: state, save/resume, transactional detach, retirement. */
export function createItemEditor(initialProps: ItemEditorProps, deps: CatalogEditorDeps): ItemEditor {
  let currentProps = initialProps;
  const props = () => currentProps;
  const base = createEditorBase<ItemForm, ItemRetiring>(
    itemFormFrom(initialProps.snapshot, initialProps.defaultCategoryId),
    deps,
  );

  return {
    getState: base.getState,
    subscribe: base.subscribe,
    setForm: base.setForm,
    setFieldError: base.setFieldError,
    setRetiring: base.setRetiring,
    setProps(next) {
      currentProps = next;
    },
    async save() {
      if (base.getState().saving) return;
      const { snapshot, model, onClose, onCreated, onSaved } = props();
      const form = base.getState().form;
      const errors = validateItemForm(form);
      base.patch({ errors });
      if (hasErrors(errors)) {
        base.buzz();
        return;
      }
      const outcome = await base.run(planItemSave(snapshot, form, model.categories));
      if (outcome.cancelled) return;
      if (outcome.ok) {
        onSaved(`Đã lưu món ${form.name.trim()}`);
        onClose();
        return;
      }
      if (!snapshot && outcome.created.itemId) onCreated(outcome.created.itemId);
      // A blob cannot be diffed against a stored image, so a finished upload is
      // dropped from the form rather than sent again (spec §4.4).
      if (outcome.results.some((r) => r.type === "item.image.set" && r.status === "done")) {
        base.setForm((f) => ({ ...f, image: { kind: "keep" } }));
      }
    },
    async pickImage(file) {
      try {
        const blob = await resizeToWebp(file);
        base.setFieldError("image", null);
        const previewUrl = URL.createObjectURL(blob);
        base.setForm((f) => ({ ...f, image: { kind: "upload", blob, previewUrl } }));
      } catch (err) {
        base.buzz();
        base.setFieldError("image", messageForError(err));
      }
    },
    removeSize(key) {
      const row = base.getState().form.sizes.find((s) => s.key === key);
      if (!row) return;
      if (row.id) base.setRetiring({ kind: "size", key, name: row.name });
      else base.setForm((f) => removeSizeRow(f, key, null));
    },
    async detachRetiredGroup(groupId, groupName, scope) {
      if (base.getState().saving) return;
      const { snapshot, model, onSaved } = props();
      const savedCategory = snapshot
        ? (model.categories.find((c) => c.id === snapshot.categoryId) ?? null)
        : null;
      const selectedCategory = model.categories.find((c) => c.id === base.getState().form.categoryId) ?? null;
      const { steps, message } = planEditorDetach({
        item: snapshot,
        savedCategory,
        selectedCategory,
        groupId,
        groupName,
        scope,
      });
      if (steps.length === 0) return;
      const outcome = await base.run(steps);
      if (outcome.ok && !outcome.cancelled) {
        base.setForm((f) => forgetItemGroup(f, groupId));
        onSaved(message);
      }
    },
    async confirmRetire(retirement) {
      const retiring = base.getState().retiring;
      const { snapshot, onClose, onSaved } = props();
      if (retiring?.kind === "size") {
        base.patch({ form: removeSizeRow(base.getState().form, retiring.key, retirement), retiring: null });
        return null;
      }
      if (!snapshot) return null;
      const failure = await retireCatalogEntity(deps.save, "item", snapshot.id, snapshot.name, retirement);
      if (failure) return failure;
      base.setRetiring(null);
      onSaved(`Đã ngừng bán ${snapshot.name}`);
      onClose();
      return null;
    },
  };
}

export interface CategoryEditorProps {
  snapshot: CatCategory | null;
  model: CatalogModel;
  preparationStationsEnabled: boolean;
  onClose: () => void;
  onCreated: (categoryId: string) => void;
  onSaved: (message: string) => void;
}

export type CategoryRetiring = { kind: "category" };

export type CategoryEditorState = CatalogEditorState<CategoryForm, CategoryRetiring>;

export interface CategoryEditor extends CatalogEditor<CategoryForm, CategoryRetiring> {
  /** Replaces the props read by later actions; the initial form stays as opened. */
  setProps(props: CategoryEditorProps): void;
  save(): Promise<void>;
  detachRetiredGroup(groupId: string, groupName: string): Promise<void>;
  confirmRetire(retirement: Retirement): Promise<string | null>;
}

/** Drives the Menu Category form modal: state, save/resume, transactional detach, retirement. */
export function createCategoryEditor(initialProps: CategoryEditorProps, deps: CatalogEditorDeps): CategoryEditor {
  let currentProps = initialProps;
  const props = () => currentProps;
  const base = createEditorBase<CategoryForm, CategoryRetiring>(
    categoryFormFrom(initialProps.snapshot, initialProps.model.categories),
    deps,
  );

  return {
    getState: base.getState,
    subscribe: base.subscribe,
    setForm: base.setForm,
    setFieldError: base.setFieldError,
    setRetiring: base.setRetiring,
    setProps(next) {
      currentProps = next;
    },
    async save() {
      if (base.getState().saving) return;
      const { snapshot, preparationStationsEnabled, onClose, onCreated, onSaved } = props();
      const form = base.getState().form;
      const errors = validateCategoryForm(form);
      base.patch({ errors });
      if (hasErrors(errors)) {
        base.buzz();
        return;
      }
      const outcome = await base.run(
        planCategorySave(snapshot, form, { preparationStationsEnabled }),
      );
      if (outcome.cancelled) return;
      if (outcome.ok) {
        onSaved(`Đã lưu danh mục ${form.name.trim()}`);
        onClose();
        return;
      }
      if (!snapshot && outcome.created.categoryId) onCreated(outcome.created.categoryId);
    },
    async detachRetiredGroup(groupId, groupName) {
      if (base.getState().saving) return;
      const { snapshot, onSaved } = props();
      if (!snapshot) return;
      const steps = planDetachRetiredGroupFromCategory(snapshot, groupId, groupName);
      if (steps.length === 0) return;
      const outcome = await base.run(steps);
      if (outcome.ok && !outcome.cancelled) {
        base.setForm((f) => forgetCategoryGroup(f, groupId));
        onSaved(`Đã gỡ nhóm “${groupName}” khỏi danh mục “${snapshot.name}”`);
      }
    },
    async confirmRetire(retirement) {
      const { snapshot, onClose, onSaved } = props();
      if (!snapshot) return null;
      const failure = await retireCatalogEntity(deps.save, "category", snapshot.id, snapshot.name, retirement);
      if (failure) return failure;
      base.setRetiring(null);
      onSaved(`Đã ngừng bán ${snapshot.name}`);
      onClose();
      return null;
    },
  };
}

export interface GroupEditorProps {
  snapshot: CatGroup | null;
  onClose: () => void;
  onSaved: (message: string) => void;
}

export type GroupRetiring = { kind: "group" } | { kind: "option"; key: string; name: string };

export type GroupEditorState = CatalogEditorState<GroupForm, GroupRetiring>;

export interface GroupEditor extends CatalogEditor<GroupForm, GroupRetiring> {
  /** Replaces the props read by later actions; the initial form stays as opened. */
  setProps(props: GroupEditorProps): void;
  save(): Promise<void>;
  removeRow(key: string): void;
  confirmRetire(retirement: Retirement): Promise<string | null>;
}

/** Drives the Modifier Group form modal: state, save, row retirement, entity retirement. */
export function createGroupEditor(initialProps: GroupEditorProps, deps: CatalogEditorDeps): GroupEditor {
  let currentProps = initialProps;
  const props = () => currentProps;
  const base = createEditorBase<GroupForm, GroupRetiring>(groupFormFrom(initialProps.snapshot), deps);

  return {
    getState: base.getState,
    subscribe: base.subscribe,
    setForm: base.setForm,
    setFieldError: base.setFieldError,
    setRetiring: base.setRetiring,
    setProps(next) {
      currentProps = next;
    },
    async save() {
      if (base.getState().saving) return;
      const { snapshot, onClose, onSaved } = props();
      const form = base.getState().form;
      const errors = validateGroupForm(form);
      base.patch({ errors });
      if (hasErrors(errors)) {
        base.buzz();
        return;
      }
      // Group create is a single step, so a failure leaves nothing to resume.
      const outcome = await base.run(planGroupSave(snapshot, form));
      if (outcome.ok && !outcome.cancelled) {
        onSaved(`Đã lưu nhóm ${form.name.trim()}`);
        onClose();
      }
    },
    removeRow(key) {
      const row = base.getState().form.rows.find((r) => r.key === key);
      if (!row) return;
      if (row.id) base.setRetiring({ kind: "option", key, name: row.name });
      else base.setForm((f) => removeOptionRow(f, key, null));
    },
    async confirmRetire(retirement) {
      const retiring = base.getState().retiring;
      const { snapshot, onClose, onSaved } = props();
      if (retiring?.kind === "option") {
        base.patch({ form: removeOptionRow(base.getState().form, retiring.key, retirement), retiring: null });
        return null;
      }
      if (!snapshot) return null;
      const failure = await retireCatalogEntity(deps.save, "group", snapshot.id, snapshot.name, retirement);
      if (failure) return failure;
      base.setRetiring(null);
      onSaved(`Đã ngừng bán ${snapshot.name}`);
      onClose();
      return null;
    },
  };
}
