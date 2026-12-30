import * as React from "react";
import { Coffee, Minus, Plus, X } from "lucide-react";
import { Modal } from "@/components/ui/modal";
import type { CatalogSellableItemResponse } from "@/api/generated/models";
import {
  resolveInitialSelection,
  toggleModifierOption,
  isSelectionValid,
  normalizePreparationNote,
  MAX_PREPARATION_NOTE_LENGTH,
  findLostSelection,
  type LostSelection,
} from "../lib/selection";
import type { DroppedSelection } from "../api/sales-session-command";
import { calculateItemUnitPrice, calculateLineTotal } from "../lib/pricing";
import { formatVND } from "@/lib/utils";
import { playTapChirp } from "@/lib/sound";

export interface ItemPickerConfig {
  sizeId?: string;
  selectedOptionIds: string[];
  preparationNote: string;
  quantity: number;
}

export interface ItemPickerDialogProps {
  item: CatalogSellableItemResponse | null;
  /** The item left the menu while the dialog was open. */
  soldOut?: boolean;
  initialValues?: Partial<ItemPickerConfig>;
  /** Choices a reopened draft line held that the menu no longer offers. */
  dropped?: DroppedSelection;
  isOpen: boolean;
  onClose: () => void;
  onConfirm: (config: ItemPickerConfig) => void;
  isSubmitting?: boolean;
  confirmLabel?: string;
}

function getInitialConfig(
  item: CatalogSellableItemResponse | null,
  initialValues?: Partial<ItemPickerConfig>,
  dropped?: DroppedSelection,
): ItemPickerConfig {
  if (!item) {
    return {
      sizeId: initialValues?.sizeId,
      selectedOptionIds: initialValues?.selectedOptionIds ?? [],
      preparationNote: initialValues?.preparationNote ?? "",
      quantity: initialValues?.quantity ?? 1,
    };
  }
  const defaults = resolveInitialSelection(item);
  return {
    // A dropped Size is the cashier's to replace, never a silent default.
    sizeId: dropped?.size ? undefined : (initialValues?.sizeId ?? defaults.sizeId),
    selectedOptionIds:
      initialValues?.selectedOptionIds ?? defaults.selectedOptionIds,
    preparationNote: initialValues?.preparationNote ?? defaults.note,
    quantity: initialValues?.quantity ?? defaults.quantity,
  };
}

export interface PickerStockNoticeProps {
  soldOut: boolean;
  lost: LostSelection;
  onDropOptions: () => void;
}

/**
 * Names what sold out while the picker was open. Options are dropped only by
 * the cashier's tap, so an order never loses a topping unnoticed.
 */
export function PickerStockNotice({ soldOut, lost, onDropOptions }: PickerStockNoticeProps) {
  if (!soldOut && !lost.sizeName && lost.options.length === 0) return null;

  return (
    <div
      role="alert"
      className="mx-4 mb-3 shrink-0 space-y-2 rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-semibold text-destructive"
    >
      {soldOut ? (
        <p>Món này vừa hết hoặc ngừng bán.</p>
      ) : (
        <>
          {lost.sizeName && <p>{`${lost.sizeName} vừa hết, vui lòng chọn kích cỡ khác.`}</p>}
          {lost.options.length > 0 && (
            <div className="flex items-center justify-between gap-3">
              <p>{`${lost.options.map((o) => o.name).join(", ")} vừa hết.`}</p>
              <button
                type="button"
                onClick={onDropOptions}
                className="min-h-[48px] h-12 shrink-0 rounded-xl border border-destructive/30 bg-card px-4 font-bold text-foreground hover:bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                Bỏ khỏi món
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}

/** Names what a reopened draft line lost, so staff choose again. */
function DroppedSelectionNotice({ dropped }: { dropped?: DroppedSelection }) {
  if (!dropped || (dropped.gone.length === 0 && dropped.temporary.length === 0)) return null;
  const quoted = (names: string[]) => names.map((name) => `“${name}”`).join(", ");

  return (
    <div
      role="alert"
      className="mx-4 mb-3 shrink-0 space-y-1 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs font-semibold text-warning"
    >
      {dropped.gone.length > 0 && <p>{`${quoted(dropped.gone)} không còn bán. Vui lòng chọn lại.`}</p>}
      {dropped.temporary.length > 0 && <p>{`${quoted(dropped.temporary)} tạm hết. Vui lòng chọn lại.`}</p>}
    </div>
  );
}

export interface ItemPickerBodyProps {
  item: CatalogSellableItemResponse;
  soldOut?: boolean;
  initialValues?: Partial<ItemPickerConfig>;
  dropped?: DroppedSelection;
  onConfirm: (config: ItemPickerConfig) => void;
  isSubmitting?: boolean;
  confirmLabel?: string;
}

/**
 * Size, modifier, note, and quantity controls with the confirm footer. State
 * initializes on mount, so callers remount it with `key` to reset it. The
 * slice 9b Batch Linker renders it as a live preview.
 */
export function ItemPickerBody({
  item,
  soldOut = false,
  initialValues,
  dropped,
  onConfirm,
  isSubmitting = false,
  confirmLabel = "Thêm vào đơn",
}: ItemPickerBodyProps) {
  const [initial] = React.useState(() => getInitialConfig(item, initialValues, dropped));
  const [openedItem] = React.useState(item);
  const [sizeId, setSizeId] = React.useState<string | undefined>(initial.sizeId);
  const [selectedOptionIds, setSelectedOptionIds] = React.useState<string[]>(initial.selectedOptionIds);
  const [note, setNote] = React.useState<string>(initial.preparationNote);
  const [quantity, setQuantity] = React.useState<number>(initial.quantity);

  const hasSizes = Boolean(item.sizes && item.sizes.length > 0);
  const selectedSize = item.sizes?.find((s) => s.id === sizeId);
  const basePrice = selectedSize?.price_vnd ?? item.price_vnd ?? 0;

  const selectedOptionSurcharges: number[] = [];
  if (item.modifier_groups) {
    for (const group of item.modifier_groups) {
      for (const opt of group.options ?? []) {
        if (opt.id && selectedOptionIds.includes(opt.id)) {
          selectedOptionSurcharges.push(opt.surcharge_vnd ?? 0);
        }
      }
    }
  }

  const unitPrice = calculateItemUnitPrice(basePrice, selectedOptionSurcharges);
  const lineTotal = calculateLineTotal(unitPrice, quantity);
  const lost = findLostSelection(openedItem, item, sizeId, selectedOptionIds);
  const isValid =
    !soldOut &&
    !lost.sizeName &&
    lost.options.length === 0 &&
    isSelectionValid(item, sizeId, selectedOptionIds);

  const dropLostOptions = () => {
    playTapChirp();
    const lostIds = new Set(lost.options.map((o) => o.id));
    setSelectedOptionIds((prev) => prev.filter((id) => !lostIds.has(id)));
  };

  const handleConfirm = () => {
    if (!isValid || isSubmitting) return;
    playTapChirp();
    onConfirm({
      sizeId,
      selectedOptionIds,
      preparationNote: normalizePreparationNote(note),
      quantity,
    });
  };

  return (
    <>
      {/* Dialog Scrollable Content */}
      <div className="flex-1 overflow-y-auto p-5 space-y-5">
        {/* Sizes Selection (>= 48px touch chips) */}
        {hasSizes && (
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                Kích cỡ <span className="text-destructive">*</span>
              </span>
              <span className="text-2xs text-muted-foreground">Bắt buộc chọn 1</span>
            </div>
            <div className="grid grid-cols-3 gap-2">
              {item.sizes?.map((size) => {
                const isSelected = sizeId === size.id;
                return (
                  <button
                    key={size.id}
                    type="button"
                    onClick={() => {
                      playTapChirp();
                      setSizeId(size.id);
                    }}
                    className={`min-h-[48px] h-12 px-3 rounded-xl border flex flex-col items-center justify-center transition-all select-none active:scale-[0.98] ${
                      isSelected
                        ? "border-primary bg-primary-soft text-primary font-bold ring-2 ring-primary/20"
                        : "border-border bg-card text-foreground hover:bg-muted"
                    }`}
                  >
                    <span className="text-xs font-bold leading-tight">{size.name}</span>
                    <span className="font-mono text-2xs text-muted-foreground">
                      {formatVND(size.price_vnd ?? 0)}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {/* Modifier Groups Selection (>= 48px touch chips) */}
        {item.modifier_groups?.map((group) => {
          const min = group.min_selections ?? 0;
          const max = group.max_selections ?? 1;
          const ruleText =
            min > 0 && max === 1
              ? "Bắt buộc chọn 1"
              : min > 0
                ? `Chọn tối thiểu ${min}, tối đa ${max}`
                : `Tùy chọn (tối đa ${max})`;

          return (
            <div key={group.id} className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                  {group.name} {min > 0 && <span className="text-destructive">*</span>}
                </span>
                <span className="text-2xs text-muted-foreground">{ruleText}</span>
              </div>
              <div className="grid grid-cols-2 gap-2">
                {group.options?.map((opt) => {
                  const isSelected = selectedOptionIds.includes(opt.id ?? "");
                  const surcharge = opt.surcharge_vnd ?? 0;

                  return (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => {
                        playTapChirp();
                        setSelectedOptionIds((prev) =>
                          toggleModifierOption(group.id ?? "", opt.id ?? "", prev, group),
                        );
                      }}
                      className={`min-h-[48px] h-12 px-3 rounded-xl border flex items-center justify-between text-xs transition-all select-none active:scale-[0.98] ${
                        isSelected
                          ? "border-primary bg-primary-soft text-primary font-bold ring-2 ring-primary/20"
                          : "border-border bg-card text-foreground hover:bg-muted"
                      }`}
                    >
                      <span className="truncate pr-1">{opt.name}</span>
                      {surcharge > 0 && (
                        <span className="font-mono font-semibold text-success shrink-0">
                          +{formatVND(surcharge)}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            </div>
          );
        })}

        {/* Preparation Note (max 200 code points) */}
        <div className="space-y-1.5">
          <div className="flex items-center justify-between">
            <label
              htmlFor="item-picker-note"
              className="text-xs font-bold uppercase tracking-wider text-muted-foreground"
            >
              Ghi chú pha chế
            </label>
            <span className="text-2xs font-mono text-muted-foreground">
              {`${Array.from(note).length}/${MAX_PREPARATION_NOTE_LENGTH}`}
            </span>
          </div>
          <input
            id="item-picker-note"
            type="text"
            value={note}
            maxLength={MAX_PREPARATION_NOTE_LENGTH}
            onChange={(e) => setNote(e.target.value)}
            placeholder="Ví dụ: Ít ngọt, nhiều đá, để riêng sốt..."
            className="h-12 w-full rounded-xl border border-border bg-card px-3.5 text-sm font-medium text-foreground placeholder:text-muted-foreground focus:border-primary focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
        </div>
      </div>

      {/* Outside the scroll area: these explain why the confirm button is disabled. */}
      <DroppedSelectionNotice dropped={dropped} />
      <PickerStockNotice soldOut={soldOut} lost={lost} onDropOptions={dropLostOptions} />

      {/* Dialog Footer (Quantity Stepper & Confirm CTA) */}
      <div className="flex items-center justify-between border-t border-border p-4 bg-muted/20 gap-4">
        {/* Stepper (min-w-[48px] min-h-[48px]) */}
        <div className="flex items-center rounded-xl border border-border bg-card p-0.5">
          <button
            type="button"
            disabled={quantity <= 1}
            onClick={() => {
              playTapChirp();
              setQuantity((q) => Math.max(1, q - 1));
            }}
            className="h-12 w-12 min-h-[48px] min-w-[48px] rounded-lg text-foreground hover:bg-muted disabled:opacity-30 disabled:hover:bg-transparent flex items-center justify-center select-none active:scale-[0.98] transition"
            aria-label="Giảm số lượng"
          >
            <Minus className="h-4 w-4" />
          </button>
          <span className="w-10 text-center font-mono text-base font-bold text-foreground tabular-nums">
            {quantity}
          </span>
          <button
            type="button"
            disabled={quantity >= 9999}
            onClick={() => {
              playTapChirp();
              setQuantity((q) => Math.min(9999, q + 1));
            }}
            className="h-12 w-12 min-h-[48px] min-w-[48px] rounded-lg text-foreground hover:bg-muted disabled:opacity-30 disabled:hover:bg-transparent flex items-center justify-center select-none active:scale-[0.98] transition"
            aria-label="Tăng số lượng"
          >
            <Plus className="h-4 w-4" />
          </button>
        </div>

        {/* Confirm Button */}
        <button
          type="button"
          disabled={!isValid || isSubmitting}
          onClick={handleConfirm}
          className="min-h-[48px] h-12 flex-1 rounded-xl bg-primary hover:bg-primary-hover disabled:bg-muted disabled:text-muted-foreground text-primary-foreground font-bold text-sm shadow-xs transition-all active:scale-[0.98] flex items-center justify-between px-5 select-none"
        >
          <span>{confirmLabel}</span>
          <span className="font-mono text-base font-bold tabular-nums">
            {formatVND(lineTotal)}
          </span>
        </button>
      </div>
    </>
  );
}

export function ItemPickerDialog({
  item,
  soldOut = false,
  initialValues,
  dropped,
  isOpen,
  onClose,
  onConfirm,
  isSubmitting = false,
  confirmLabel = "Thêm vào đơn",
}: ItemPickerDialogProps) {
  if (!isOpen || !item) return null;

  return (
    <Modal
      labelledBy="picker-dialog-title"
      onClose={onClose}
      dismissible={!isSubmitting}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/40 backdrop-blur-xs animate-in fade-in duration-150"
      panelClassName="flex flex-col w-full max-w-lg max-h-[90vh] rounded-2xl border border-border bg-card shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150"
    >
        {/* Dialog Header */}
        <div className="flex items-center justify-between border-b border-border p-4 bg-muted/20">
          <div className="flex items-center gap-3">
            <div className="h-10 w-10 rounded-xl bg-primary-soft text-primary flex items-center justify-center">
              <Coffee className="h-5 w-5" />
            </div>
            <div>
              <h2 id="picker-dialog-title" className="text-base font-bold text-foreground truncate">
                {item.name}
              </h2>
              <p className="text-2xs text-muted-foreground">Tùy chọn kích cỡ, topping & ghi chú</p>
            </div>
          </div>
          <button
            type="button"
            onClick={() => {
              playTapChirp();
              onClose();
            }}
            className="h-12 w-12 min-h-[48px] min-w-[48px] rounded-xl text-muted-foreground hover:text-foreground hover:bg-muted flex items-center justify-center select-none active:scale-[0.98] transition"
            aria-label="Đóng"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <ItemPickerBody
          key={item.id}
          item={item}
          soldOut={soldOut}
          initialValues={initialValues}
          dropped={dropped}
          onConfirm={onConfirm}
          isSubmitting={isSubmitting}
          confirmLabel={confirmLabel}
        />
    </Modal>
  );
}
