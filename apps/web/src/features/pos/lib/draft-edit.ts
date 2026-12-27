import type { CatalogSellableItemResponse, SalesDraftItemResponse } from "@/api/generated/models";
import type { ItemPickerConfig } from "../components/item-picker-dialog";
import { diffDraftItemEdits } from "./selection";

export interface DroppedSelection {
  /** The line's Size is not offered, so the picker opens with none chosen. */
  size: boolean;
  /** Stored names of dropped choices that are no longer sold for this item. */
  gone: string[];
  /** Stored names of dropped choices that are only out of stock. */
  temporary: string[];
}

export interface DraftLineEdit {
  /** What the line holds now; edits are diffed against it. */
  stored: ItemPickerConfig;
  /** What the picker opens with: the stored choices the menu still offers. */
  prefill: ItemPickerConfig;
  dropped: DroppedSelection;
}

/**
 * Prepares a draft line for the picker. A choice the sellable menu does not
 * offer cannot be shown there, and sending it back is refused, so it is left
 * out and named instead.
 */
export function openDraftLine(item: CatalogSellableItemResponse, line: SalesDraftItemResponse): DraftLineEdit {
  const options = line.selected_modifier_options ?? [];
  const stored: ItemPickerConfig = {
    sizeId: line.size_id,
    selectedOptionIds: options.map((o) => o.id).filter(Boolean) as string[],
    preparationNote: line.preparation_note ?? "",
    quantity: line.quantity ?? 1,
  };

  const dropped: DroppedSelection = { size: false, gone: [], temporary: [] };
  const drop = (name: string | undefined, temporary: boolean | undefined) =>
    (temporary ? dropped.temporary : dropped.gone).push(name ?? "");

  if (line.size_id && !item.sizes?.some((s) => s.id === line.size_id)) {
    dropped.size = true;
    drop(line.size_name, line.size_temporarily_unavailable);
  }

  const offered = new Set((item.modifier_groups ?? []).flatMap((g) => (g.options ?? []).map((o) => o.id)));
  for (const option of options) {
    if (option.id && !offered.has(option.id)) drop(option.name, option.temporarily_unavailable);
  }

  const prefill: ItemPickerConfig = {
    ...stored,
    sizeId: dropped.size ? undefined : stored.sizeId,
    selectedOptionIds: stored.selectedOptionIds.filter((id) => offered.has(id)),
  };

  return { stored, prefill, dropped };
}

export interface DraftEditActions {
  updateQuantity: (quantity: number) => Promise<unknown>;
  updateModifiers: (optionIds: string[]) => Promise<unknown>;
  updateNote: (note: string) => Promise<unknown>;
  /** undefined clears the Size. */
  updateSize: (sizeId: string | undefined) => Promise<unknown>;
}

/** Applies only the attributes that differ from what the draft line holds. */
export async function applyDraftEdits(actions: DraftEditActions, stored: ItemPickerConfig, config: ItemPickerConfig) {
  const diff = diffDraftItemEdits(stored, config);

  if (diff.quantityChanged) {
    await actions.updateQuantity(config.quantity);
  }
  if (diff.modifiersChanged) {
    await actions.updateModifiers(config.selectedOptionIds);
  }
  if (diff.noteChanged) {
    await actions.updateNote(config.preparationNote);
  }
  // Size goes last to avoid the backend merge-deletion race. A stored Size with
  // none chosen means the item is no longer sold by Size, so it is cleared.
  if (diff.sizeChanged || (stored.sizeId && !config.sizeId)) {
    await actions.updateSize(config.sizeId);
  }
}
