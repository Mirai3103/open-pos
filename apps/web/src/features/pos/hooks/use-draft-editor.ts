import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import type {
  CatalogSellableCategoryResponse,
  CatalogSellableItemResponse,
  SalesDraftItemResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { messageForError } from "@/lib/error-messages";
import {
  createDraftEditorController,
  type DraftLineEdit,
} from "../api/sales-session-command";
import type { ItemPickerConfig, ItemPickerDialogProps } from "../components/item-picker-dialog";
import { findCatalogItem, resolvePickerItem } from "../lib/selection";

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
  /** The sellable menu editDraftItem opens lines from; undefined until it has loaded. */
  menu: CatalogSellableCategoryResponse[] | undefined;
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
 * changing an existing line) and the inline quantity/remove controls. Command
 * intents and cache reconciliation live in DraftEditorController; this hook
 * owns only picker state and the page-level error toast.
 */
export function useDraftEditor({
  activeSessionId,
  categories,
  isShiftOpen,
  ensureSessionId,
  ensureDraft,
  followIfMerged,
  setErrorMessage,
}: DraftEditorOptions): DraftEditor {
  const queryClient = useQueryClient();
  const orchestrationRef = React.useRef({ ensureSessionId, ensureDraft, followIfMerged });
  React.useEffect(() => {
    orchestrationRef.current = { ensureSessionId, ensureDraft, followIfMerged };
  });

  const [controller] = React.useState(() =>
    createDraftEditorController({
      client: queryClient,
      ensureSessionId: () => orchestrationRef.current.ensureSessionId(),
      ensureDraft: (sessionId) => orchestrationRef.current.ensureDraft(sessionId),
      followIfMerged: (sessionId) => orchestrationRef.current.followIfMerged(sessionId),
    }),
  );

  const [pickerItem, setPickerItem] = React.useState<CatalogSellableItemResponse | null>(null);
  const [editingDraftItemId, setEditingDraftItemId] = React.useState<string | null>(null);
  const [lineEdit, setLineEdit] = React.useState<DraftLineEdit | undefined>(undefined);
  const [isPickerOpen, setIsPickerOpen] = React.useState(false);
  const [pendingCount, setPendingCount] = React.useState(0);

  // The menu refreshes under an open picker, so prices and options stay current.
  const picker = resolvePickerItem(categories, pickerItem);

  const track = async <T,>(operation: () => Promise<T>): Promise<T> => {
    setPendingCount((count) => count + 1);
    try {
      return await operation();
    } finally {
      setPendingCount((count) => count - 1);
    }
  };

  const selectItem = async (item: CatalogSellableItemResponse) => {
    if (!isShiftOpen || !item.id) return;
    setErrorMessage(null);

    const hasSizes = Boolean(item.sizes && item.sizes.length > 0);
    const hasModifiers = Boolean(item.modifier_groups && item.modifier_groups.length > 0);

    // Simple item: 1-tap direct add
    if (!hasSizes && !hasModifiers) {
      const itemId = item.id;
      try {
        await track(() => controller.addItem(itemId));
      } catch (err) {
        setErrorMessage(messageForError(err));
      }
      return;
    }

    // Configurable item: open modal
    setPickerItem(item);
    setEditingDraftItemId(null);
    setLineEdit(undefined);
    setIsPickerOpen(true);
  };

  const editDraftItem = (draftItem: SalesDraftItemResponse) => {
    if (!isShiftOpen) return;
    setErrorMessage(null);

    const catalogItem = findCatalogItem(categories, draftItem.menu_item_id);
    if (!catalogItem) return;

    setPickerItem(catalogItem);
    setEditingDraftItemId(draftItem.id ?? null);
    setLineEdit(controller.openLine(catalogItem, draftItem));
    setIsPickerOpen(true);
  };

  const confirmPicker = async (config: ItemPickerConfig) => {
    const pickerItemId = pickerItem?.id;
    if (!pickerItemId) return;
    setErrorMessage(null);

    await track(async () => {
      try {
        if (editingDraftItemId) {
          if (!lineEdit) {
            setIsPickerOpen(false);
            return;
          }
          await controller.editItem(
            activeSessionId ?? "",
            editingDraftItemId,
            lineEdit.stored,
            config,
          );
        } else {
          await controller.addItem(pickerItemId, config);
        }
        setIsPickerOpen(false);
      } catch (err) {
        setErrorMessage(messageForError(err));
      }
    });
  };

  const changeQuantity = async (itemId: string, nextQty: number) => {
    setErrorMessage(null);
    try {
      await track(() => controller.changeQuantity(activeSessionId ?? "", itemId, nextQty));
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  const removeItem = async (itemId: string) => {
    setErrorMessage(null);
    try {
      await track(() => controller.removeItem(activeSessionId ?? "", itemId));
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  return {
    menu: categories,
    pickerProps: {
      item: picker.item,
      soldOut: picker.soldOut,
      initialValues: lineEdit?.prefill,
      dropped: lineEdit?.dropped,
      isOpen: isPickerOpen,
      onClose: () => setIsPickerOpen(false),
      onConfirm: confirmPicker,
      isSubmitting: pendingCount > 0,
      confirmLabel: editingDraftItemId ? "Cập nhật món" : "Thêm vào đơn",
    },
    isPickerOpen,
    isEditing: pendingCount > 0,
    selectItem,
    editDraftItem,
    changeQuantity,
    removeItem,
  };
}
