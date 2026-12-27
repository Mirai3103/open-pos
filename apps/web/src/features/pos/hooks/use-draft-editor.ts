import * as React from "react";
import type {
  CatalogSellableCategoryResponse,
  CatalogSellableItemResponse,
  SalesAddDraftItemCommand,
  SalesDraftItemResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { messageForError } from "@/lib/error-messages";
import {
  useAddDraftItem,
  useRemoveDraftItem,
  useUpdateDraftItemModifiers,
  useUpdateDraftItemPreparationNote,
  useUpdateDraftItemQuantity,
  useUpdateDraftItemSize,
} from "../api/use-pos";
import type { ItemPickerConfig, ItemPickerDialogProps } from "../components/item-picker-dialog";
import {
  diffDraftItemEdits,
  findCatalogItem,
  matchesDraftItemConfig,
  resolvePickerItem,
} from "../lib/selection";
import { runWithSurvivorRetry } from "../lib/survivor-retry";

export interface DraftEditorOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  /** The sellable menu, used to find the catalog item behind a draft line. */
  categories: CatalogSellableCategoryResponse[] | undefined;
  isShiftOpen: boolean;
  ensureSessionId: () => Promise<string>;
  ensureDraft: (sessionId: string) => Promise<void>;
  /** See PosSessionHandle.followIfMerged: the survivor's id after a merge, else null. */
  followIfMerged: (sessionId: string) => Promise<string | null>;
  /** Sets (or, with null, clears) the page-level error toast. */
  setErrorMessage: (message: string | null) => void;
}

export interface DraftEditor {
  /** Props for the item configuration dialog. */
  pickerProps: ItemPickerDialogProps;
  isPickerOpen: boolean;
  /** True while any draft edit mutation is in flight so the estimate dims. */
  isEditing: boolean;
  /** A menu tap: adds a simple item directly, or opens the picker to configure it. */
  selectItem: (item: CatalogSellableItemResponse) => Promise<void>;
  /** Reopens the picker on an existing draft line. */
  editDraftItem: (draftItem: SalesDraftItemResponse) => void;
  changeQuantity: (itemId: string, nextQty: number) => Promise<void>;
  removeItem: (itemId: string) => Promise<void>;
}

/**
 * Edits the Order Draft: the item picker (adding a configured item or
 * changing an existing line) and the inline quantity/remove controls.
 */
export function useDraftEditor({
  activeSessionId,
  session,
  categories,
  isShiftOpen,
  ensureSessionId,
  ensureDraft,
  followIfMerged,
  setErrorMessage,
}: DraftEditorOptions): DraftEditor {
  const { addDraftItem, isPending: isAddingItem } = useAddDraftItem(activeSessionId ?? "");
  const { updateQuantity, isPending: isUpdatingQuantity } = useUpdateDraftItemQuantity(activeSessionId ?? "");
  const { updateSize, isPending: isUpdatingSize } = useUpdateDraftItemSize(activeSessionId ?? "");
  const { updateModifiers, isPending: isUpdatingModifiers } = useUpdateDraftItemModifiers(activeSessionId ?? "");
  const { updatePreparationNote, isPending: isUpdatingNote } = useUpdateDraftItemPreparationNote(activeSessionId ?? "");
  const { removeDraftItem, isPending: isRemovingItem } = useRemoveDraftItem(activeSessionId ?? "");

  const [pickerItem, setPickerItem] = React.useState<CatalogSellableItemResponse | null>(null);
  const [editingDraftItemId, setEditingDraftItemId] = React.useState<string | null>(null);
  const [pickerInitialValues, setPickerInitialValues] = React.useState<
    Partial<ItemPickerConfig> | undefined
  >(undefined);
  const [isPickerOpen, setIsPickerOpen] = React.useState(false);
  const [isSubmittingPicker, setIsSubmittingPicker] = React.useState(false);

  // The menu refreshes under an open picker, so prices and options stay current.
  const picker = resolvePickerItem(categories, pickerItem);

  /**
   * Opens the round and adds the item on `sid`; if another terminal merged
   * that Session, adds it on the survivor instead (runWithSurvivorRetry).
   * addDraftItem mints a new request id per call, so the retry is its own
   * intent. Quantity, size and remove edits do not retry: they act on a line
   * of the dead Session.
   */
  const addOnSession = (sid: string, command: SalesAddDraftItemCommand) =>
    runWithSurvivorRetry(
      sid,
      async (target) => {
        await ensureDraft(target);
        return await addDraftItem(command, undefined, target);
      },
      followIfMerged,
    );

  const selectItem = async (item: CatalogSellableItemResponse) => {
    if (!isShiftOpen || !item.id) return;
    setErrorMessage(null);

    const hasSizes = Boolean(item.sizes && item.sizes.length > 0);
    const hasModifiers = Boolean(item.modifier_groups && item.modifier_groups.length > 0);

    // Simple item: 1-tap direct add
    if (!hasSizes && !hasModifiers) {
      try {
        const sid = await ensureSessionId();
        await addOnSession(sid, { menu_item_id: item.id });
      } catch (err) {
        setErrorMessage(messageForError(err));
      }
      return;
    }

    // Configurable item: open modal
    setPickerItem(item);
    setEditingDraftItemId(null);
    setPickerInitialValues(undefined);
    setIsPickerOpen(true);
  };

  const editDraftItem = (draftItem: SalesDraftItemResponse) => {
    if (!isShiftOpen) return;
    setErrorMessage(null);

    const catalogItem = findCatalogItem(categories, draftItem.menu_item_id);
    if (!catalogItem) return;

    setPickerItem(catalogItem);
    setEditingDraftItemId(draftItem.id ?? null);
    setPickerInitialValues({
      sizeId: draftItem.size_id,
      selectedOptionIds: (draftItem.selected_modifier_options ?? [])
        .map((opt) => opt.id)
        .filter(Boolean) as string[],
      preparationNote: draftItem.preparation_note ?? "",
      quantity: draftItem.quantity ?? 1,
    });
    setIsPickerOpen(true);
  };

  /** Applies only the attributes that changed on an existing draft line. */
  const applyEdits = async (draftItemId: string, config: ItemPickerConfig) => {
    const diff = diffDraftItemEdits(pickerInitialValues, config);

    if (diff.quantityChanged && config.quantity !== undefined) {
      await updateQuantity(draftItemId, { quantity: config.quantity });
    }
    if (diff.modifiersChanged) {
      await updateModifiers(draftItemId, { modifier_option_ids: config.selectedOptionIds });
    }
    if (diff.noteChanged) {
      await updatePreparationNote(draftItemId, { preparation_note: config.preparationNote });
    }
    // Size goes last to avoid the backend merge-deletion race.
    if (diff.sizeChanged && config.sizeId) {
      await updateSize(draftItemId, { size_id: config.sizeId });
    }
  };

  const addConfiguredItem = async (menuItemId: string, config: ItemPickerConfig) => {
    const prevItem = session?.draft?.items?.find((it) =>
      matchesDraftItemConfig(it, menuItemId, config),
    );
    const first = await ensureSessionId();
    const { sessionId: sid, retried, value: updatedSession } = await addOnSession(first, {
      menu_item_id: menuItemId,
      size_id: config.sizeId,
      modifier_option_ids: config.selectedOptionIds,
      preparation_note: config.preparationNote || undefined,
    });

    // Preflight ruling: if quantity > 1 on add, update quantity so user choice is preserved
    if (config.quantity > 1 && updatedSession?.draft?.items) {
      const targetItem =
        updatedSession.draft.items
          .slice()
          .reverse()
          .find((it) => matchesDraftItemConfig(it, menuItemId, config)) ??
        updatedSession.draft.items.slice(-1)[0];

      if (targetItem?.id) {
        // On the survivor the line count came from another Session, so read it
        // back from the answer: the add put one unit on top of what was there.
        const prevQty = retried ? (targetItem.quantity ?? 1) - 1 : (prevItem?.quantity ?? 0);
        const targetQty = prevQty + config.quantity;
        await updateQuantity(targetItem.id, { quantity: targetQty }, undefined, sid);
      }
    }
  };

  const confirmPicker = async (config: ItemPickerConfig) => {
    if (!pickerItem?.id) return;
    setErrorMessage(null);
    setIsSubmittingPicker(true);

    try {
      if (editingDraftItemId) {
        await applyEdits(editingDraftItemId, config);
      } else {
        await addConfiguredItem(pickerItem.id, config);
      }
      setIsPickerOpen(false);
    } catch (err) {
      setErrorMessage(messageForError(err));
    } finally {
      setIsSubmittingPicker(false);
    }
  };

  const changeQuantity = async (itemId: string, nextQty: number) => {
    setErrorMessage(null);
    try {
      await updateQuantity(itemId, { quantity: nextQty });
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  const removeItem = async (itemId: string) => {
    setErrorMessage(null);
    try {
      await removeDraftItem(itemId);
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  return {
    pickerProps: {
      item: picker.item,
      soldOut: picker.soldOut,
      initialValues: pickerInitialValues,
      isOpen: isPickerOpen,
      onClose: () => setIsPickerOpen(false),
      onConfirm: confirmPicker,
      isSubmitting: isAddingItem || isSubmittingPicker,
      confirmLabel: editingDraftItemId ? "Cập nhật món" : "Thêm vào đơn",
    },
    isPickerOpen,
    isEditing:
      isAddingItem ||
      isUpdatingQuantity ||
      isUpdatingSize ||
      isUpdatingModifiers ||
      isUpdatingNote ||
      isRemovingItem ||
      isSubmittingPicker,
    selectItem,
    editDraftItem,
    changeQuantity,
    removeItem,
  };
}
