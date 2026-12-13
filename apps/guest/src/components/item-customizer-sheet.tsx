import { Button } from "@base-ui/react/button";
import { Checkbox } from "@base-ui/react/checkbox";
import { CheckboxGroup } from "@base-ui/react/checkbox-group";
import { Drawer } from "@base-ui/react/drawer";
import { Field } from "@base-ui/react/field";
import { NumberField } from "@base-ui/react/number-field";
import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import { Check, Coffee, Minus, Plus, X } from "lucide-react";
import { useState } from "react";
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

interface SheetTarget {
  item: GuestMenuItem;
  initialCartItem: CartItem | null;
}

interface SheetContentProps {
  item: GuestMenuItem;
  initialCartItem: CartItem | null;
  onConfirm: (input: AddCartItemInput, editingCartKey?: string) => void;
}

const NOTE_COUNTER_THRESHOLD = 140;

const OPTION_CARD_BASE_CLASS =
  "min-h-11 px-3 py-2 rounded-sm flex items-center gap-2 cursor-pointer transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary bg-surface-container-lowest border border-outline-variant text-on-surface hover:border-outline";

const RADIO_OPTION_STATE_CLASS =
  "data-checked:bg-primary-container data-checked:border-2 data-checked:border-primary data-checked:text-on-primary-container data-disabled:bg-surface-container/60 data-disabled:border data-disabled:border-outline-variant data-disabled:text-on-surface-variant data-disabled:opacity-50 data-disabled:cursor-not-allowed";

const TOGGLE_OPTION_STATE_CLASS =
  "data-pressed:bg-primary-container data-pressed:border-2 data-pressed:border-primary data-pressed:text-on-primary-container data-disabled:bg-surface-container/60 data-disabled:border data-disabled:border-outline-variant data-disabled:text-on-surface-variant data-disabled:opacity-50 data-disabled:cursor-not-allowed";

function ItemCustomizerSheetContent({
  item,
  initialCartItem,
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
    <>
      {/* Swipe Handle & Close Header (outside Drawer.Content so vertical swipe always grabs cleanly) */}
      <div className="pt-3 pb-2 px-page-margin flex items-center justify-between shrink-0 cursor-grab active:cursor-grabbing">
        <div className="w-11" aria-hidden="true" />
        <div className="w-9 h-1 rounded-full bg-outline-variant" aria-hidden="true" />
        <Drawer.Close
          aria-label="Đóng bảng tùy chỉnh"
          className="w-11 h-11 -mr-2 rounded-sm text-on-surface-variant hover:text-on-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary inline-flex items-center justify-center transition-colors duration-state-change ease-state-change"
        >
          <X className="w-5 h-5" strokeWidth={1.5} aria-hidden="true" />
        </Drawer.Close>
      </div>

      {/* Scrollable Sheet Content */}
      <Drawer.Content className="flex-1 min-h-0 overflow-y-auto overscroll-contain px-page-margin pb-6 select-text data-swiping:select-none">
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
            <Drawer.Title className="font-headline text-headline-md text-on-surface">
              {item.name}
            </Drawer.Title>
            <span className="font-title text-title-md text-on-surface tabular-nums shrink-0">
              {formatVND(unitPriceVnd)}
            </span>
          </div>

          {item.description?.trim() && (
            <Drawer.Description className="font-body text-body-sm text-on-surface-variant mt-1 text-pretty">
              {item.description}
            </Drawer.Description>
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

            <RadioGroup
              aria-label="Kích cỡ"
              value={sizeId ?? ""}
              onValueChange={(nextValue) => {
                if (typeof nextValue === "string" && nextValue) {
                  setSizeId(nextValue);
                }
              }}
              className="grid grid-cols-2 gap-2.5"
            >
              {item.sizes.map((size) => {
                const selected = sizeId === size.id;
                const disabled = !size.available;

                return (
                  <Radio.Root
                    key={size.id}
                    value={size.id}
                    disabled={disabled}
                    className={`${OPTION_CARD_BASE_CLASS} ${RADIO_OPTION_STATE_CLASS} justify-between text-left`}
                  >
                    <span className="font-label text-label-md text-pretty">{size.name}</span>
                    <span
                      className={`font-body text-body-sm tabular-nums shrink-0 ${
                        selected ? "text-on-primary-container" : "text-on-surface-variant"
                      }`}
                    >
                      {disabled ? "Tạm hết" : formatVND(size.price_vnd)}
                    </span>
                  </Radio.Root>
                );
              })}
            </RadioGroup>
          </div>
        )}

        {/* 2. Modifier Groups */}
        {item.modifier_groups.map((group) => {
          const isSingleSelect = group.max_selections <= 1;
          const isRequiredSingle = isSingleSelect && group.min_selections > 0;
          const groupOptionIds = new Set(group.options.map((option) => option.id));
          const selectedInGroupIds = modifierOptionIds.filter((id) => groupOptionIds.has(id));
          const selectedSingleId = selectedInGroupIds[0] ?? null;
          const selectedInGroupCount = selectedInGroupIds.length;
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
                <h2 className="font-title text-title-sm text-on-surface">{group.name}</h2>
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

              {isRequiredSingle ? (
                <RadioGroup
                  aria-label={group.name}
                  value={selectedSingleId ?? ""}
                  onValueChange={(nextId) => {
                    if (typeof nextId === "string" && nextId) {
                      setModifierOptionIds((prev) =>
                        toggleModifierSelection(prev, group, nextId),
                      );
                    }
                  }}
                  className={singleSelectGridClass}
                >
                  {group.options.map((option) => {
                    const selected = selectedSingleId === option.id;
                    const disabled = !option.available && !selected;
                    const surchargeLabel = formatSurchargeVND(option.surcharge_vnd);
                    const centeredChip = !hasAnySurcharge && group.options.length >= 3;

                    return (
                      <Radio.Root
                        key={option.id}
                        value={option.id}
                        disabled={disabled}
                        className={`${OPTION_CARD_BASE_CLASS} ${RADIO_OPTION_STATE_CLASS} ${
                          centeredChip ? "justify-center text-center" : "justify-between text-left"
                        }`}
                      >
                        <span className="font-label text-label-md text-pretty">
                          {option.name}
                        </span>
                        {!option.available ? (
                          <span className="font-body text-body-sm text-on-surface-variant shrink-0">
                            Tạm hết
                          </span>
                        ) : (
                          surchargeLabel && (
                            <span
                              className={`font-body text-body-sm tabular-nums shrink-0 ${
                                selected ? "text-on-primary-container" : "text-on-surface-variant"
                              }`}
                            >
                              {surchargeLabel}
                            </span>
                          )
                        )}
                      </Radio.Root>
                    );
                  })}
                </RadioGroup>
              ) : isSingleSelect ? (
                <ToggleGroup
                  multiple={false}
                  aria-label={group.name}
                  value={selectedSingleId ? [selectedSingleId] : []}
                  onValueChange={(nextValues) => {
                    const nextId = nextValues[0];
                    if (nextId) {
                      setModifierOptionIds((prev) =>
                        toggleModifierSelection(prev, group, nextId),
                      );
                    } else if (selectedSingleId) {
                      setModifierOptionIds((prev) =>
                        toggleModifierSelection(prev, group, selectedSingleId),
                      );
                    }
                  }}
                  className={singleSelectGridClass}
                >
                  {group.options.map((option) => {
                    const selected = selectedSingleId === option.id;
                    const disabled = !option.available && !selected;
                    const surchargeLabel = formatSurchargeVND(option.surcharge_vnd);
                    const centeredChip = !hasAnySurcharge && group.options.length >= 3;

                    return (
                      <Toggle
                        key={option.id}
                        value={option.id}
                        disabled={disabled}
                        className={`${OPTION_CARD_BASE_CLASS} ${TOGGLE_OPTION_STATE_CLASS} ${
                          centeredChip ? "justify-center text-center" : "justify-between text-left"
                        }`}
                      >
                        <span className="font-label text-label-md text-pretty">
                          {option.name}
                        </span>
                        {!option.available ? (
                          <span className="font-body text-body-sm text-on-surface-variant shrink-0">
                            Tạm hết
                          </span>
                        ) : (
                          surchargeLabel && (
                            <span
                              className={`font-body text-body-sm tabular-nums shrink-0 ${
                                selected ? "text-on-primary-container" : "text-on-surface-variant"
                              }`}
                            >
                              {surchargeLabel}
                            </span>
                          )
                        )}
                      </Toggle>
                    );
                  })}
                </ToggleGroup>
              ) : (
                <CheckboxGroup
                  aria-label={group.name}
                  value={selectedInGroupIds}
                  onValueChange={(nextGroupIds) => {
                    const availableIds = new Set(
                      group.options
                        .filter((opt) => opt.available || selectedInGroupIds.includes(opt.id))
                        .map((opt) => opt.id),
                    );
                    const filtered = nextGroupIds
                      .filter((id) => availableIds.has(id))
                      .slice(0, group.max_selections);
                    setModifierOptionIds((prev) => [
                      ...prev.filter((id) => !groupOptionIds.has(id)),
                      ...filtered,
                    ]);
                  }}
                  className="flex flex-col gap-2"
                >
                  {group.options.map((option) => {
                    const selected = selectedInGroupIds.includes(option.id);
                    const maxReached =
                      !selected && selectedInGroupCount >= group.max_selections;
                    const disabled = (!option.available && !selected) || maxReached;
                    const surchargeLabel = formatSurchargeVND(option.surcharge_vnd);

                    return (
                      <Checkbox.Root
                        key={option.id}
                        value={option.id}
                        disabled={disabled}
                        className="min-h-11 px-3.5 py-2.5 rounded-sm flex items-center justify-between gap-3 text-left cursor-pointer transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary bg-surface-container-lowest border border-outline-variant text-on-surface hover:border-outline data-checked:bg-primary-container data-checked:border-2 data-checked:border-primary data-checked:text-on-primary-container data-disabled:bg-surface-container/60 data-disabled:border data-disabled:border-outline-variant data-disabled:text-on-surface-variant data-disabled:opacity-50 data-disabled:cursor-not-allowed"
                      >
                        <span className="inline-flex items-center gap-2.5 min-w-0">
                          <span
                            aria-hidden="true"
                            className="w-4 h-4 rounded-xs border flex items-center justify-center shrink-0 border-on-surface-variant bg-surface-container-lowest in-data-checked:bg-primary in-data-checked:border-primary in-data-checked:text-on-primary"
                          >
                            <Checkbox.Indicator className="inline-flex items-center justify-center">
                              <Check className="w-3 h-3" strokeWidth={2} />
                            </Checkbox.Indicator>
                          </span>
                          <span className="font-label text-label-md text-pretty">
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
                                selected ? "text-on-primary-container" : "text-on-surface-variant"
                              }`}
                            >
                              {surchargeLabel}
                            </span>
                          )
                        )}
                      </Checkbox.Root>
                    );
                  })}
                </CheckboxGroup>
              )}
            </div>
          );
        })}

        {/* Minimalist Underline Note Input via Base UI Field */}
        <Field.Root className="pt-5 pb-2">
          <div className="flex items-baseline justify-between gap-3 mb-2">
            <Field.Label className="block font-title text-title-sm text-on-surface">
              Ghi chú cho pha chế
            </Field.Label>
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

          <Field.Control
            type="text"
            value={note}
            maxLength={MAX_PREPARATION_NOTE_LENGTH}
            onChange={(event) => setNote(clampPreparationNote(event.target.value))}
            placeholder="Ví dụ: ít đá hơn bình thường, không khuấy..."
            className="w-full min-h-11 px-0 py-2 bg-transparent border-0 border-b border-outline-variant focus:border-primary focus:outline-none font-body text-body-md text-on-surface placeholder:text-on-surface-variant transition-colors duration-state-change"
          />
        </Field.Root>
      </Drawer.Content>

      {/* Clean Flat Sticky Footer */}
      <footer className="px-page-margin py-4 pb-[max(16px,env(safe-area-inset-bottom))] border-t border-outline-variant bg-surface-container-lowest shrink-0">
        {!validation.valid && validation.errors.length > 0 && (
          <p role="alert" className="font-body text-body-sm text-error mb-2.5">
            {validation.errors[0].message}
          </p>
        )}

        <div className="flex items-center gap-3">
          {/* Base UI NumberField Stepper (1..20, 44x44 touch targets) */}
          <NumberField.Root
            value={quantity}
            min={1}
            max={MAX_ITEM_QUANTITY}
            onValueChange={(nextValue) => {
              if (typeof nextValue === "number" && Number.isFinite(nextValue)) {
                setQuantity(Math.min(MAX_ITEM_QUANTITY, Math.max(1, Math.trunc(nextValue))));
              }
            }}
          >
            <NumberField.Group className="h-12 px-1 rounded-card border border-outline-variant flex items-center gap-0.5 shrink-0">
              <NumberField.Decrement
                aria-label="Giảm số lượng"
                className="w-11 h-11 rounded-sm text-on-surface-variant hover:text-on-surface active:bg-surface-container disabled:opacity-40 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary inline-flex items-center justify-center transition-colors duration-state-change"
              >
                <Minus className="w-[18px] h-[18px]" strokeWidth={1.5} aria-hidden="true" />
              </NumberField.Decrement>

              <NumberField.Input
                readOnly
                aria-label="Số lượng"
                className="w-7 bg-transparent text-center font-label text-label-lg text-on-surface tabular-nums focus:outline-none"
              />

              <NumberField.Increment
                aria-label="Tăng số lượng"
                className="w-11 h-11 rounded-sm text-on-surface hover:text-primary active:bg-surface-container disabled:opacity-40 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary inline-flex items-center justify-center transition-colors duration-state-change"
              >
                <Plus className="w-[18px] h-[18px]" strokeWidth={1.5} aria-hidden="true" />
              </NumberField.Increment>
            </NumberField.Group>
          </NumberField.Root>

          {/* Primary CTA */}
          <Button
            type="button"
            disabled={!validation.valid}
            onClick={handleConfirm}
            className="flex-1 min-h-12 px-4 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed active:scale-[0.98] disabled:opacity-45 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-[color,background-color,border-color,transform] duration-state-change ease-state-change inline-flex items-center justify-center"
          >
            <span className="font-label text-label-lg tabular-nums">
              {isEditing ? "Cập nhật" : "Thêm vào giỏ"} · {formatVND(lineTotalVnd)}
            </span>
          </Button>
        </div>
      </footer>
    </>
  );
}

/**
 * Accessible, swipe-to-dismiss Zen Specialty bottom sheet powered by Base UI Drawer,
 * RadioGroup, ToggleGroup, CheckboxGroup, NumberField, and Field.
 */
export function ItemCustomizerSheet({
  item,
  initialCartItem = null,
  onClose,
  onConfirm,
}: ItemCustomizerSheetProps) {
  const [mountedTarget, setMountedTarget] = useState<SheetTarget | null>(() =>
    item ? { item, initialCartItem } : null,
  );

  if (
    item &&
    (mountedTarget?.item !== item || mountedTarget?.initialCartItem !== initialCartItem)
  ) {
    setMountedTarget({ item, initialCartItem });
  }

  return (
    <Drawer.Root
      open={Boolean(item)}
      swipeDirection="down"
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          onClose();
        }
      }}
      onOpenChangeComplete={(nextOpen) => {
        if (!nextOpen && !item) {
          setMountedTarget(null);
        }
      }}
    >
      <Drawer.VirtualKeyboardProvider>
        <Drawer.Portal>
          <Drawer.Backdrop className="fixed inset-0 z-40 min-h-dvh bg-espresso-dark/45 opacity-[calc(1-var(--drawer-swipe-progress,0))] transition-opacity duration-300 ease-[cubic-bezier(0.32,0.72,0,1)] select-none data-starting-style:opacity-0 data-ending-style:opacity-0 data-ending-style:pointer-events-none data-ending-style:duration-[calc(var(--drawer-swipe-strength,1)*320ms)] data-swiping:duration-0" />
          <Drawer.Viewport className="fixed inset-0 z-40 flex items-end justify-center pointer-events-none select-none">
            <Drawer.Popup className="pointer-events-auto relative w-full max-w-md max-h-[92dvh] bg-surface-container-lowest text-on-surface rounded-t-lg flex flex-col overflow-hidden outline-none shadow-lg transform-[translate3d(0,var(--drawer-swipe-movement-y,0px),0)] transition-transform duration-350 ease-[cubic-bezier(0.22,1,0.36,1)] will-change-transform after:pointer-events-none after:absolute after:inset-x-0 after:top-full after:h-12 after:bg-surface-container-lowest data-starting-style:transform-[translate3d(0,calc(100%+2px),0)] data-ending-style:transform-[translate3d(0,calc(100%+2px),0)] data-ending-style:duration-[calc(var(--drawer-swipe-strength,1)*320ms)] data-swiping:duration-0">
              {mountedTarget && (
                <ItemCustomizerSheetContent
                  key={`${mountedTarget.item.id}:${mountedTarget.initialCartItem?.key ?? "new"}`}
                  item={mountedTarget.item}
                  initialCartItem={mountedTarget.initialCartItem}
                  onConfirm={onConfirm}
                />
              )}
            </Drawer.Popup>
          </Drawer.Viewport>
        </Drawer.Portal>
      </Drawer.VirtualKeyboardProvider>
    </Drawer.Root>
  );
}
