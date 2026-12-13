import { Check, Coffee, Minus, Plus, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import type { GuestMenuItem } from "../lib/api";
import type { AddCartItemInput, CartItem } from "../lib/cart-store";
import { formatSurchargeVND, formatVND } from "../lib/format";
import {
  MAX_ITEM_QUANTITY,
  MAX_PREPARATION_NOTE_LENGTH,
  calculateLineTotal,
  calculateLineUnitPrice,
  validateItemSelection,
} from "../lib/pricing";
import {
  buildCartInputFromSelection,
  clampPreparationNote,
  formatModifierGroupHint,
  getInitialCustomizerState,
  toggleModifierSelection,
} from "./menu-helpers";

export interface ItemCustomizerSheetProps {
  item: GuestMenuItem | null;
  /** When set, pre-fills selection/quantity/note to edit an existing cart line. */
  initialCartItem?: CartItem | null;
  onClose: () => void;
  /** Called with normalized cart line payload when user taps Add or Update. */
  onConfirm: (input: AddCartItemInput, editingCartKey?: string) => void;
}

interface SheetContentProps {
  item: GuestMenuItem;
  initialCartItem: CartItem | null;
  onClose: () => void;
  onConfirm: (input: AddCartItemInput, editingCartKey?: string) => void;
}

const NOTE_COUNTER_THRESHOLD = 140;
const FOCUSABLE_SELECTOR =
  'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

function ItemCustomizerSheetContent({
  item,
  initialCartItem,
  onClose,
  onConfirm,
}: SheetContentProps) {
  const initialState = getInitialCustomizerState(item, initialCartItem);
  const [sizeId, setSizeId] = useState<string | null>(initialState.sizeId);
  const [modifierOptionIds, setModifierOptionIds] = useState<string[]>(
    initialState.modifierOptionIds,
  );
  const [quantity, setQuantity] = useState<number>(initialState.quantity);
  const [note, setNote] = useState<string>(initialState.note);
  const [failedImageSrc, setFailedImageSrc] = useState<string | null>(null);

  const dialogRef = useRef<HTMLElement | null>(null);
  const onCloseRef = useRef(onClose);
  const titleId = useId();
  const noteInputId = useId();

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  // Lock body scroll, capture & restore focus, close on Escape, and trap Tab focus (mount-only).
  useEffect(() => {
    const previousFocus =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    dialogRef.current?.focus();

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onCloseRef.current();
        return;
      }

      if (event.key !== "Tab") {
        return;
      }

      const dialog = dialogRef.current;
      if (!dialog) {
        return;
      }

      const focusables = Array.from(
        dialog.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
      ).filter(
        (element) =>
          element.tabIndex >= 0 && !element.closest('[hidden], [aria-hidden="true"]'),
      );

      if (focusables.length === 0) {
        event.preventDefault();
        dialog.focus();
        return;
      }

      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active =
        document.activeElement instanceof HTMLElement ? document.activeElement : null;
      const activeInside = active !== null && dialog.contains(active);

      if (event.shiftKey) {
        if (!activeInside || active === dialog || active === first) {
          event.preventDefault();
          last.focus();
        }
      } else if (!activeInside || active === dialog || active === last) {
        event.preventDefault();
        first.focus();
      }
    }

    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
      document.body.style.overflow = previousOverflow;
      previousFocus?.focus();
    };
  }, []);

  const unitPriceVnd = calculateLineUnitPrice(item, sizeId, modifierOptionIds);
  const lineTotalVnd = calculateLineTotal(unitPriceVnd, quantity);
  const validation = validateItemSelection(item, sizeId, modifierOptionIds);
  const isEditing = Boolean(initialCartItem && initialCartItem.menuItemId === item.id);
  const noteCharCount = Array.from(note).length;
  const showHeroImage = Boolean(item.image_url) && failedImageSrc !== item.image_url;

  function handleConfirm() {
    if (!validation.valid) {
      return;
    }
    const payload = buildCartInputFromSelection(
      item,
      sizeId,
      modifierOptionIds,
      quantity,
      note,
    );
    onConfirm(payload, isEditing ? initialCartItem?.key : undefined);
  }

  return (
    <div
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onClose();
        }
      }}
      className="fixed inset-0 z-40 bg-espresso-dark/45 flex flex-col justify-end items-center"
    >
      <section
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        className="w-full max-w-md bg-surface-container-lowest text-on-surface rounded-t-lg flex flex-col max-h-[92dvh] overflow-hidden outline-none"
      >
        {/* Minimal Top Handle & Close */}
        <div className="pt-3 pb-2 px-page-margin flex items-center justify-between shrink-0">
          <div className="w-11" aria-hidden="true" />
          <div className="w-9 h-1 rounded-full bg-outline-variant" aria-hidden="true" />
          <button
            type="button"
            onClick={onClose}
            aria-label="Đóng bảng tùy chỉnh"
            className="w-11 h-11 -mr-2 rounded-sm text-on-surface-variant hover:text-on-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary inline-flex items-center justify-center transition-colors duration-state-change ease-state-change"
          >
            <X className="w-5 h-5" strokeWidth={1.5} aria-hidden="true" />
          </button>
        </div>

        {/* Scrollable Sheet Content */}
        <div className="flex-1 overflow-y-auto px-page-margin pb-6">
          {/* Wide Drink Photo & Title */}
          <div className="pb-5 border-b border-outline-variant">
            <div className="w-full aspect-[16/10] rounded-card overflow-hidden bg-surface-container mb-4">
              {showHeroImage && item.image_url ? (
                <img
                  src={item.image_url}
                  alt={item.name}
                  onError={() => setFailedImageSrc(item.image_url)}
                  className="w-full h-full object-cover"
                />
              ) : (
                <div
                  aria-hidden="true"
                  className="w-full h-full flex items-center justify-center text-outline"
                >
                  <Coffee className="w-10 h-10" strokeWidth={1.5} />
                </div>
              )}
            </div>

            <div className="flex items-baseline justify-between gap-4">
              <h1 id={titleId} className="font-headline text-headline-md text-on-surface">
                {item.name}
              </h1>
              <span className="font-title text-title-md text-on-surface tabular-nums shrink-0">
                {formatVND(unitPriceVnd)}
              </span>
            </div>

            {item.description?.trim() && (
              <p className="font-body text-body-sm text-on-surface-variant mt-1 text-pretty">
                {item.description}
              </p>
            )}
          </div>

          {/* 1. Kích cỡ (Bắt buộc) */}
          {item.sizes.length > 0 && (
            <div className="py-5 border-b border-outline-variant">
              <div className="flex items-baseline justify-between gap-3 mb-3">
                <h2 className="font-title text-title-sm text-on-surface">Kích cỡ</h2>
                <span
                  className={`font-label text-label-sm ${
                    validation.missingSize ? "text-error" : "text-primary"
                  }`}
                >
                  Bắt buộc
                </span>
              </div>

              <div
                role="radiogroup"
                aria-label="Kích cỡ"
                className="grid grid-cols-2 gap-2.5"
              >
                {item.sizes.map((size) => {
                  const selected = sizeId === size.id;
                  const disabled = !size.available;

                  return (
                    <button
                      key={size.id}
                      type="button"
                      role="radio"
                      aria-checked={selected}
                      disabled={disabled}
                      onClick={() => setSizeId(size.id)}
                      className={`min-h-11 px-3 py-2 rounded-sm flex items-center justify-between gap-2 text-left transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                        disabled
                          ? "bg-surface-container/60 border border-outline-variant text-on-surface-variant opacity-50 cursor-not-allowed"
                          : selected
                            ? "bg-primary-container border-2 border-primary text-on-primary-container"
                            : "bg-surface-container-lowest border border-outline-variant text-on-surface hover:border-outline"
                      }`}
                    >
                      <span className="font-label text-label-md truncate">{size.name}</span>
                      <span
                        className={`font-body text-body-sm tabular-nums shrink-0 ${
                          selected ? "text-on-primary-container" : "text-on-surface-variant"
                        }`}
                      >
                        {disabled ? "Tạm hết" : formatVND(size.price_vnd)}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          {/* 2. Modifier Groups */}
          {item.modifier_groups.map((group) => {
            const isSingleSelect = group.max_selections <= 1;
            const groupOptionIds = new Set(group.options.map((option) => option.id));
            const selectedInGroupCount = modifierOptionIds.reduce(
              (count, id) => (groupOptionIds.has(id) ? count + 1 : count),
              0,
            );
            const isMissing = validation.missingGroupIds.includes(group.id);
            const hint = formatModifierGroupHint(group);

            const hasAnySurcharge = group.options.some(
              (option) => option.surcharge_vnd > 0 || !option.available,
            );
            const singleSelectGridClass =
              !hasAnySurcharge && group.options.length >= 3
                ? "grid grid-cols-3 gap-2"
                : "grid grid-cols-2 gap-2.5";

            return (
              <div key={group.id} className="py-5 border-b border-outline-variant">
                <div className="flex items-baseline justify-between gap-3 mb-3">
                  <h2 className="font-title text-title-sm text-on-surface">
                    {group.name}
                  </h2>
                  <span
                    className={`font-label text-label-sm ${
                      isMissing
                        ? "text-error"
                        : group.min_selections > 0
                          ? "text-primary"
                          : "text-on-surface-variant"
                    }`}
                  >
                    {hint}
                  </span>
                </div>

                {isSingleSelect ? (
                  <div
                    role="radiogroup"
                    aria-label={group.name}
                    className={singleSelectGridClass}
                  >
                    {group.options.map((option) => {
                      const selected = modifierOptionIds.includes(option.id);
                      const disabled = !option.available && !selected;
                      const surchargeLabel = formatSurchargeVND(option.surcharge_vnd);
                      const centeredChip = !hasAnySurcharge && group.options.length >= 3;

                      return (
                        <button
                          key={option.id}
                          type="button"
                          role="radio"
                          aria-checked={selected}
                          disabled={disabled}
                          onClick={() =>
                            setModifierOptionIds((prev) =>
                              toggleModifierSelection(prev, group, option.id),
                            )
                          }
                          className={`min-h-11 px-3 py-2 rounded-sm flex items-center gap-2 transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                            centeredChip ? "justify-center text-center" : "justify-between text-left"
                          } ${
                            disabled
                              ? "bg-surface-container/60 border border-outline-variant text-on-surface-variant opacity-50 cursor-not-allowed"
                              : selected
                                ? "bg-primary-container border-2 border-primary text-on-primary-container"
                                : "bg-surface-container-lowest border border-outline-variant text-on-surface hover:border-outline"
                          }`}
                        >
                          <span className="font-label text-label-md">{option.name}</span>
                          {!option.available ? (
                            <span className="font-body text-body-sm text-on-surface-variant shrink-0">
                              Tạm hết
                            </span>
                          ) : (
                            surchargeLabel && (
                              <span
                                className={`font-body text-body-sm tabular-nums shrink-0 ${
                                  selected
                                    ? "text-on-primary-container"
                                    : "text-on-surface-variant"
                                }`}
                              >
                                {surchargeLabel}
                              </span>
                            )
                          )}
                        </button>
                      );
                    })}
                  </div>
                ) : (
                  <div role="group" aria-label={group.name} className="flex flex-col gap-2">
                    {group.options.map((option) => {
                      const selected = modifierOptionIds.includes(option.id);
                      const maxReached =
                        !selected && selectedInGroupCount >= group.max_selections;
                      const disabled = (!option.available && !selected) || maxReached;
                      const surchargeLabel = formatSurchargeVND(option.surcharge_vnd);

                      return (
                        <button
                          key={option.id}
                          type="button"
                          role="checkbox"
                          aria-checked={selected}
                          disabled={disabled}
                          onClick={() =>
                            setModifierOptionIds((prev) =>
                              toggleModifierSelection(prev, group, option.id),
                            )
                          }
                          className={`min-h-11 px-3.5 py-2.5 rounded-sm flex items-center justify-between gap-3 text-left transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                            disabled
                              ? "bg-surface-container/60 border border-outline-variant text-on-surface-variant opacity-50 cursor-not-allowed"
                              : selected
                                ? "bg-primary-container border-2 border-primary text-on-primary-container"
                                : "bg-surface-container-lowest border border-outline-variant text-on-surface hover:border-outline"
                          }`}
                        >
                          <span className="inline-flex items-center gap-2.5 min-w-0">
                            <span
                              aria-hidden="true"
                              className={`w-4 h-4 rounded-xs border flex items-center justify-center shrink-0 ${
                                selected
                                  ? "bg-primary border-primary text-on-primary"
                                  : "border-outline bg-surface-container-lowest"
                              }`}
                            >
                              {selected && <Check className="w-3 h-3" strokeWidth={2} />}
                            </span>
                            <span className="font-label text-label-md truncate">
                              {option.name}
                            </span>
                          </span>

                          {!option.available ? (
                            <span className="font-body text-body-sm text-on-surface-variant shrink-0">
                              Tạm hết
                            </span>
                          ) : (
                            surchargeLabel && (
                              <span
                                className={`font-body text-body-sm tabular-nums shrink-0 ${
                                  selected
                                    ? "text-on-primary-container"
                                    : "text-on-surface-variant"
                                }`}
                              >
                                {surchargeLabel}
                              </span>
                            )
                          )}
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}

          {/* Minimalist Underline Note Input */}
          <div className="pt-5 pb-2">
            <div className="flex items-baseline justify-between gap-3 mb-2">
              <label
                htmlFor={noteInputId}
                className="block font-title text-title-sm text-on-surface"
              >
                Ghi chú cho pha chế
              </label>
              {noteCharCount >= NOTE_COUNTER_THRESHOLD && (
                <span
                  className={`font-label text-label-sm tabular-nums ${
                    noteCharCount >= MAX_PREPARATION_NOTE_LENGTH
                      ? "text-error"
                      : noteCharCount >= 180
                        ? "text-warning"
                        : "text-on-surface-variant"
                  }`}
                >
                  {noteCharCount}/{MAX_PREPARATION_NOTE_LENGTH}
                </span>
              )}
            </div>

            <input
              id={noteInputId}
              type="text"
              value={note}
              maxLength={MAX_PREPARATION_NOTE_LENGTH}
              onChange={(event) => setNote(clampPreparationNote(event.target.value))}
              placeholder="Ví dụ: ít đá hơn bình thường, không khuấy..."
              className="w-full min-h-11 px-0 py-2 bg-transparent border-0 border-b border-outline-variant focus:border-primary focus:outline-none font-body text-body-md text-on-surface placeholder:text-on-surface-variant transition-colors duration-state-change"
            />
          </div>
        </div>

        {/* Clean Flat Sticky Footer */}
        <footer className="px-page-margin py-4 pb-[max(16px,env(safe-area-inset-bottom))] border-t border-outline-variant bg-surface-container-lowest shrink-0">
          {!validation.valid && validation.errors.length > 0 && (
            <p role="alert" className="font-body text-body-sm text-error mb-2.5">
              {validation.errors[0].message}
            </p>
          )}

          <div className="flex items-center gap-3">
            {/* Stepper (1..20, 44x44 touch targets) */}
            <div className="h-12 px-1 rounded-card border border-outline-variant flex items-center gap-0.5 shrink-0">
              <button
                type="button"
                aria-label="Giảm số lượng"
                disabled={quantity <= 1}
                onClick={() => setQuantity((q) => Math.max(1, q - 1))}
                className="w-11 h-11 rounded-sm text-on-surface-variant hover:text-on-surface disabled:opacity-40 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary inline-flex items-center justify-center transition-colors duration-state-change"
              >
                <Minus className="w-[18px] h-[18px]" strokeWidth={1.5} aria-hidden="true" />
              </button>

              <span
                aria-live="polite"
                className="w-7 text-center font-label text-label-lg text-on-surface tabular-nums"
              >
                {quantity}
              </span>

              <button
                type="button"
                aria-label="Tăng số lượng"
                disabled={quantity >= MAX_ITEM_QUANTITY}
                onClick={() => setQuantity((q) => Math.min(MAX_ITEM_QUANTITY, q + 1))}
                className="w-11 h-11 rounded-sm text-on-surface hover:text-primary disabled:opacity-40 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary inline-flex items-center justify-center transition-colors duration-state-change"
              >
                <Plus className="w-[18px] h-[18px]" strokeWidth={1.5} aria-hidden="true" />
              </button>
            </div>

            {/* Primary CTA */}
            <button
              type="button"
              disabled={!validation.valid}
              onClick={handleConfirm}
              className="flex-1 min-h-12 px-4 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed disabled:opacity-45 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center"
            >
              <span className="font-label text-label-lg tabular-nums">
                {isEditing ? "Cập nhật" : "Thêm vào giỏ"} · {formatVND(lineTotalVnd)}
              </span>
            </button>
          </div>
        </footer>
      </section>
    </div>
  );
}

/**
 * Accessible Zen Specialty bottom sheet for customizing a menu item (size, single/multi
 * modifier groups, barista note, quantity 1..20) or editing an existing cart line.
 */
export function ItemCustomizerSheet({
  item,
  initialCartItem = null,
  onClose,
  onConfirm,
}: ItemCustomizerSheetProps) {
  if (!item) {
    return null;
  }

  return (
    <ItemCustomizerSheetContent
      key={`${item.id}:${initialCartItem?.key ?? "new"}`}
      item={item}
      initialCartItem={initialCartItem}
      onClose={onClose}
      onConfirm={onConfirm}
    />
  );
}
