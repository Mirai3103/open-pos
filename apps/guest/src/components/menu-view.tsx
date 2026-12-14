import { Button } from "@base-ui/react/button";
import { Tabs } from "@base-ui/react/tabs";
import { ArrowRight, Clock, Coffee, Plus } from "lucide-react";
import { useState } from "react";
import type { GuestMenuItem, GuestMenuResponse } from "../lib/api";
import { formatVND } from "../lib/format";
import { calculateItemDisplayPrice, itemNeedsCustomization } from "../lib/pricing";
import { hasMultipleSizePrices } from "./menu-helpers";

export interface MenuViewProps {
  menu: GuestMenuResponse;
  cartItemCount: number;
  cartTotalVnd: number;
  onSelectItem: (item: GuestMenuItem) => void;
  onQuickAdd: (item: GuestMenuItem) => void;
  onOpenCart: () => void;
}

interface MenuItemImageProps {
  src: string | null;
  alt: string;
  className: string;
  iconClassName?: string;
}

function MenuItemImage({
  src,
  alt,
  className,
  iconClassName = "w-6 h-6",
}: MenuItemImageProps) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const showImage = Boolean(src) && failedSrc !== src;

  if (!showImage || !src) {
    return (
      <div
        aria-hidden="true"
        className={`bg-surface-container flex items-center justify-center text-outline ${className}`}
      >
        <Coffee className={iconClassName} strokeWidth={1.5} />
      </div>
    );
  }

  return (
    <img
      src={src}
      alt={alt}
      width={96}
      height={96}
      loading="lazy"
      decoding="async"
      onError={() => setFailedSrc(src)}
      className={`object-cover bg-surface-container ${className}`}
    />
  );
}

interface ItemPriceDisplayProps {
  item: GuestMenuItem;
  muted?: boolean;
}

function ItemPriceDisplay({ item, muted = false }: ItemPriceDisplayProps) {
  const displayPrice = calculateItemDisplayPrice(item);
  if (displayPrice === null) {
    return null;
  }
  const isStartingPrice = hasMultipleSizePrices(item);

  return (
    <span
      className={`inline-flex items-baseline gap-1 font-title text-title-sm tabular-nums mt-1 ${
        muted ? "text-on-surface-variant" : "text-on-surface"
      }`}
    >
      {isStartingPrice && (
        <span className="font-body text-body-sm font-normal text-on-surface-variant">
          Từ
        </span>
      )}
      <span>{formatVND(displayPrice)}</span>
    </span>
  );
}

/**
 * Zen Specialty (Tokyo Kissaten) table menu view:
 * calm shift-paused banner when applicable, sticky underline category tabs,
 * hairline-divided flat menu list, and floating cart bar.
 */
export function MenuView({
  menu,
  cartItemCount,
  cartTotalVnd,
  onSelectItem,
  onQuickAdd,
  onOpenCart,
}: MenuViewProps) {
  const [selectedCategoryId, setSelectedCategoryId] = useState<string>("ALL");

  const nonEmptyCategories = menu.categories.filter((category) => category.items.length > 0);
  const activeCategoryId =
    selectedCategoryId === "ALL" ||
    nonEmptyCategories.some((category) => category.id === selectedCategoryId)
      ? selectedCategoryId
      : "ALL";

  const visibleCategories =
    activeCategoryId === "ALL"
      ? nonEmptyCategories
      : nonEmptyCategories.filter((category) => category.id === activeCategoryId);

  const showPausedBanner =
    menu.unavailable_reason === "SHIFT_CLOSED" || !menu.accepting_orders;
  const isShiftClosed = menu.unavailable_reason === "SHIFT_CLOSED";
  const showCategorySubheadings =
    activeCategoryId === "ALL" && visibleCategories.length > 1;

  function handleQuickAction(item: GuestMenuItem) {
    if (!item.available || !menu.accepting_orders) {
      return;
    }
    if (itemNeedsCustomization(item)) {
      onSelectItem(item);
    } else {
      onQuickAdd(item);
    }
  }

  return (
    <main
      className={`flex-1 flex flex-col ${
        cartItemCount >= 1
          ? "pb-[calc(6.5rem+env(safe-area-inset-bottom))]"
          : "pb-10"
      }`}
    >
      <h1 className="sr-only">
        Thực đơn {menu.store_name} · {menu.table_name}
      </h1>

      {showPausedBanner && (
        <div className="px-page-margin pt-4 pb-2">
          <div
            role="status"
            className="px-3.5 py-3 rounded-card bg-warning-container border border-warning/25 text-on-warning-container flex items-start gap-2.5"
          >
            <Clock
              className="w-4 h-4 shrink-0 mt-0.5 text-warning"
              strokeWidth={1.5}
              aria-hidden="true"
            />
            <div className="min-w-0">
              <p className="font-label text-label-md">
                {isShiftClosed
                  ? "Quán hiện tạm nghỉ nhận đơn"
                  : "Tạm ngưng đặt món qua QR"}
              </p>
              <p className="font-body text-body-sm mt-0.5 opacity-90 text-pretty">
                {isShiftClosed
                  ? "Bạn vẫn có thể xem trước thực đơn; nhân viên sẽ phục vụ ngay khi quán mở ca."
                  : "Bạn vẫn có thể xem thực đơn và gọi trực tiếp nhân viên phục vụ tại bàn."}
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Sticky Underline Category Tabs + Hairline-Divided Flat Editorial Menu List */}
      <Tabs.Root
        value={activeCategoryId}
        onValueChange={(nextValue) => {
          if (typeof nextValue === "string") {
            setSelectedCategoryId(nextValue);
          }
        }}
        className="flex-1 flex flex-col"
      >
        {nonEmptyCategories.length > 0 && (
          <nav
            aria-label="Danh mục thức uống"
            className="sticky top-[93px] z-10 bg-surface px-page-margin border-b border-outline-variant"
          >
            <Tabs.List
              activateOnFocus={false}
              className="relative flex items-center gap-6 overflow-x-auto no-scrollbar"
            >
              <Tabs.Tab
                value="ALL"
                className="min-h-11 py-3 whitespace-nowrap shrink-0 text-on-surface-variant hover:text-on-surface data-active:text-on-surface transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-xs"
              >
                <span className="font-label text-label-md">Tất cả</span>
              </Tabs.Tab>

              {nonEmptyCategories.map((category) => (
                <Tabs.Tab
                  key={category.id}
                  value={category.id}
                  className="min-h-11 py-3 whitespace-nowrap shrink-0 text-on-surface-variant hover:text-on-surface data-active:text-on-surface transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-xs"
                >
                  <span className="font-label text-label-md">{category.name}</span>
                </Tabs.Tab>
              ))}

              <Tabs.Indicator
                aria-hidden="true"
                className="pointer-events-none absolute bottom-0 left-0 h-0.5 w-(--active-tab-width) translate-x-(--active-tab-left) bg-primary transition-[transform,width] duration-200 ease-surface-enter"
              />
            </Tabs.List>
          </nav>
        )}

        <Tabs.Panel value={activeCategoryId} className="px-page-margin flex-1 outline-none">
          {visibleCategories.length === 0 ? (
            <div className="py-section-lg text-center">
              <p className="font-body text-body-md text-on-surface-variant">
                Hiện chưa có món nào trong thực đơn.
              </p>
            </div>
          ) : (
            visibleCategories.map((category) => (
              <div key={category.id}>
                {showCategorySubheadings && (
                  <div className="pt-6 pb-1 flex items-baseline justify-between border-b border-outline-variant">
                    <h2 className="font-headline text-headline-sm text-on-surface">
                      {category.name}
                    </h2>
                    <span className="font-body text-body-sm text-on-surface-variant tabular-nums">
                      {category.items.length}
                    </span>
                  </div>
                )}

                <ul className="divide-y divide-outline-variant">
                  {category.items.map((item) => {
                    const canOrder = item.available && menu.accepting_orders;
                    const badgeText = item.badge?.trim() ?? "";

                    const infoContent = (
                      <>
                        <div className="flex items-center gap-2 flex-wrap">
                          <h3
                            className={`font-title text-title-md ${
                              item.available ? "text-on-surface" : "text-on-surface-variant"
                            }`}
                          >
                            {item.name}
                          </h3>
                          {!item.available ? (
                            <span className="px-2 py-0.5 rounded-xs bg-error-container text-on-error-container font-label text-label-sm">
                              Tạm hết
                            </span>
                          ) : (
                            badgeText && (
                              <span className="px-2 py-0.5 rounded-xs bg-primary-container text-primary font-label text-label-sm">
                                {badgeText}
                              </span>
                            )
                          )}
                        </div>

                        {item.description?.trim() && (
                          <p className="font-body text-body-sm text-on-surface-variant line-clamp-2">
                            {item.description}
                          </p>
                        )}

                        <ItemPriceDisplay item={item} muted={!item.available} />
                      </>
                    );

                    return (
                      <li
                        key={item.id}
                        className={`py-5 ${!item.available ? "opacity-75" : ""}`}
                      >
                        {canOrder ? (
                          <div className="relative">
                            <Button
                              type="button"
                              onClick={() => onSelectItem(item)}
                              className="w-full flex items-start justify-between gap-4 text-left rounded-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                            >
                              <div className="flex flex-col gap-1.5 min-w-0 flex-1 pt-0.5">
                                {infoContent}
                              </div>

                              <div
                                aria-hidden="true"
                                className="w-24 h-24 shrink-0 rounded-card overflow-hidden"
                              >
                                <MenuItemImage
                                  src={item.image_url}
                                  alt=""
                                  className="w-24 h-24 rounded-card"
                                />
                              </div>
                            </Button>

                            <Button
                              type="button"
                              onClick={() => handleQuickAction(item)}
                              aria-label={`Thêm ${item.name}`}
                              className="absolute top-[58px] -right-1.5 z-10 w-11 h-11 rounded-sm bg-surface-container-lowest border border-outline-variant text-on-surface hover:bg-primary-container hover:border-primary active:scale-95 active:bg-primary-container focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-[color,background-color,border-color,transform] duration-state-change ease-state-change inline-flex items-center justify-center"
                            >
                              <Plus
                                className="w-[18px] h-[18px]"
                                strokeWidth={1.5}
                                aria-hidden="true"
                              />
                            </Button>
                          </div>
                        ) : (
                          <div className="flex items-start justify-between gap-4">
                            <div className="flex flex-col gap-1.5 min-w-0 flex-1 pt-0.5">
                              {infoContent}
                            </div>

                            <div
                              className={`w-24 h-24 shrink-0 rounded-card overflow-hidden ${
                                !item.available ? "opacity-50" : ""
                              }`}
                            >
                              <MenuItemImage
                                src={item.image_url}
                                alt={item.name}
                                className="w-24 h-24 rounded-card"
                              />
                            </div>
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))
          )}
        </Tabs.Panel>
      </Tabs.Root>

      {/* Edge-Inset Floating Bottom Cart Bar */}
      {cartItemCount >= 1 && (
        <div className="fixed bottom-4 left-0 right-0 z-30 max-w-md mx-auto px-page-margin pointer-events-none pb-[env(safe-area-inset-bottom)]">
          <Button
            type="button"
            onClick={onOpenCart}
            aria-label={`Mở giỏ hàng, ${cartItemCount} món, tổng ${formatVND(cartTotalVnd)}`}
            className="pointer-events-auto w-full h-12 px-5 rounded-md bg-espresso-dark text-on-espresso-dark flex items-center justify-between transition-[color,background-color,border-color,transform] duration-state-change ease-state-change hover:bg-primary active:bg-primary-pressed active:scale-[0.98] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
          >
            <div className="flex items-center gap-3">
              <span className="font-label text-label-lg tabular-nums">
                {cartItemCount} món
              </span>
              <span className="text-on-espresso-dark/40" aria-hidden="true">
                ·
              </span>
              <span className="font-label text-label-lg tabular-nums">
                {formatVND(cartTotalVnd)}
              </span>
            </div>
            <ArrowRight className="w-5 h-5" strokeWidth={1.5} aria-hidden="true" />
          </Button>
        </div>
      )}
    </main>
  );
}
