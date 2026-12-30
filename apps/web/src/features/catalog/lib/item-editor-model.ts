import type { CatCategory, CatItem, CatRetiredGroup, CatalogModel } from "./catalog-model";
import type { ItemForm } from "./forms";
import type { DetachScope } from "./save-plan";

export function inheritedGroupIds(categories: readonly CatCategory[], categoryId: string): string[] {
  return categories.find((c) => c.id === categoryId)?.groupIds ?? [];
}

/** What the POS offers: inherited minus excluded, then direct groups not already present. */
export function effectiveGroupIds(
  inherited: readonly string[],
  direct: readonly string[],
  excluded: readonly string[],
): string[] {
  const out = inherited.filter((id) => !excluded.includes(id));
  for (const id of direct) if (!out.includes(id)) out.push(id);
  return out;
}

/** ADR-059: an exclusion survives only while the new category still provides the group. */
export function changeCategory(form: ItemForm, categories: readonly CatCategory[], categoryId: string): ItemForm {
  const inherited = inheritedGroupIds(categories, categoryId);
  return { ...form, categoryId, excludedGroupIds: form.excludedGroupIds.filter((id) => inherited.includes(id)) };
}

/** Excluding also detaches, because a group cannot be both direct and excluded (INVALID_INHERITANCE). */
export function toggleExcluded(form: ItemForm, groupId: string): ItemForm {
  if (form.excludedGroupIds.includes(groupId)) {
    return { ...form, excludedGroupIds: form.excludedGroupIds.filter((id) => id !== groupId) };
  }
  return {
    ...form,
    excludedGroupIds: [...form.excludedGroupIds, groupId],
    directGroupIds: form.directGroupIds.filter((id) => id !== groupId),
  };
}

export function toggleDirect(form: ItemForm, groupId: string): ItemForm {
  const on = form.directGroupIds.includes(groupId);
  return {
    ...form,
    directGroupIds: on ? form.directGroupIds.filter((id) => id !== groupId) : [...form.directGroupIds, groupId],
  };
}

/** Retired-group state the item editor derives once for the panel and the banner. */
export interface ItemRetiredGroups {
  /** Retired groups attached directly to the saved item. */
  direct: readonly CatRetiredGroup[];
  /** Retired groups inherited by the saved item's category (drives the banner). */
  inherited: readonly CatRetiredGroup[];
  /** Retired groups inherited by the category picked in the form (drives the rows). */
  selectedInherited: readonly CatRetiredGroup[];
  /** True when the unsatisfiable group has an option currently switched off. */
  hasOffOption: boolean;
  onDetach?: (groupId: string, groupName: string, scope: DetachScope) => void;
}

export interface ItemRetiredGroupsInput {
  snapshot: CatItem | null;
  model: CatalogModel;
  /** The category currently picked in the form; its inherited rows follow it. */
  selectedCategoryId: string;
  onDetach?: (groupId: string, groupName: string, scope: DetachScope) => void;
}

export function deriveItemRetiredGroups({
  snapshot,
  model,
  selectedCategoryId,
  onDetach,
}: ItemRetiredGroupsInput): ItemRetiredGroups {
  const retiredById = new Map(model.retiredGroups.map((g) => [g.id, g]));
  const savedCategory = snapshot ? (model.categories.find((c) => c.id === snapshot.categoryId) ?? null) : null;
  const selectedCategory = model.categories.find((c) => c.id === selectedCategoryId) ?? null;
  const excluded = snapshot?.retiredExcludedGroupIds ?? [];
  const retired = (ids: readonly string[]) =>
    ids.map((id) => retiredById.get(id)).filter((g): g is CatRetiredGroup => Boolean(g));

  const unsatisfiableGroupId =
    snapshot?.unorderable?.reason === "GROUP_UNSATISFIABLE" ? snapshot.unorderable.groupId : null;
  const hasOffOption = unsatisfiableGroupId
    ? (model.groups.find((g) => g.id === unsatisfiableGroupId)?.options.some((o) => !o.available) ?? false)
    : false;

  return {
    direct: snapshot ? retired(snapshot.retiredDirectGroupIds) : [],
    inherited: savedCategory ? retired(savedCategory.retiredGroupIds.filter((id) => !excluded.includes(id))) : [],
    selectedInherited: selectedCategory
      ? retired(selectedCategory.retiredGroupIds.filter((id) => !excluded.includes(id)))
      : [],
    hasOffOption,
    onDetach,
  };
}
