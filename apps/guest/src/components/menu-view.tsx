import { ArrowRight, Clock, Coffee, Plus } from "lucide-react";
import { useState } from "react";
import type { GuestMenuItem, GuestMenuResponse } from "../lib/api";
import { formatVND } from "../lib/format";
import { calculateItemDisplayPrice, itemNeedsCustomization } from "../lib/pricing";
import { getFeaturedItems, hasMultipleSizePrices } from "./menu-helpers";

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
      loading="lazy"
      onError={() => setFailedSrc(src)}
      className={`object-cover bg-surface-container ${className}`}
    />
  );
}

interface ItemPriceDisplayProps {
  item: GuestMenuItem;
  muted?: boolean;
  size?: "sm" | "md";
}

function ItemPriceDisplay({ item, muted = false, size = "sm" }: ItemPriceDisplayProps) {
  const displayPrice = calculateItemDisplayPrice(item);
  if (displayPrice === null) {
    return null;
  }
  const isStartingPrice = hasMultipleSizePrices(item);
  const priceTextClass = size === "md" ? "text-title-md" : "text-title-sm";

  return (
    <span
      className={`inline-flex items-baseline gap-1 font-title ${priceTextClass} tabular-nums mt-1 ${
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
 * editorial greeting, calm shift-paused banner when applicable, Tuyển chọn spotlight,
 * sticky underline category tabs, hairline-divided flat menu list, and floating cart bar.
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

  const featuredItems = getFeaturedItems(nonEmptyCategories);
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
    <main className={`flex-1 flex flex-col ${cartItemCount >= 1 ? "pb-24" : "pb-10"}`}>
      {/* Quiet Editorial Header */}
      <section className="px-page-margin pt-section-md pb-6 border-b border-outline-variant">
        <p className="font-label text-label-md text-on-surface-variant mb-1">
          {menu.store_name} · {menu.table_name}
        </p>
        <h1 className="font-headline text-headline-lg text-on-surface text-balance mb-2">
          Hương vị hôm nay
        </h1>
        <p className="font-body text-body-md text-on-surface-variant text-pretty">
          Chọn món bạn thích, phục vụ sẽ lại bàn xác nhận trước khi pha chế.
        </p>

        {showPausedBanner && (
          <div
            role="status"
            className="mt-4 px-3.5 py-3 rounded-card bg-warning-container border border-warning/25 text-on-warning-container flex items-start gap-2.5"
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
        )}
      </section>

      {/* Featured Spotlight ('Tuyển chọn') */}
      {featuredItems.length > 0 && (
        <section
          aria-label="Món tuyển chọn"
          className="px-page-margin py-section-md border-b border-outline-variant"
        >
          <div className="flex items-baseline justify-between mb-4">
            <h2 className="font-label text-label-md text-on-surface-variant uppercase tracking-wider">
              Tuyển chọn
            </h2>
            <span className="font-body text-body-sm text-on-surface-variant tabular-nums">
              {featuredItems.length === 1
                ? "01"
                : `01 — ${String(featuredItems.length).padStart(2, "0")}`}
            </span>
          </div>

          <div
            className={
              featuredItems.length > 1
                ? "flex gap-4 overflow-x-auto no-scrollbar snap-x snap-mandatory -mx-page-margin px-page-margin"
                : ""
            }
          >
            {featuredItems.map((item, index) => {
              const indexLabel = String(index + 1).padStart(2, "0");
              const canOrder = item.available && menu.accepting_orders;
              const badgeText = item.badge?.trim() ?? "";

              return (
                <article
                  key={item.id}
                  className={`flex flex-col gap-4 ${
                    featuredItems.length > 1 ? "w-[86%] shrink-0 snap-start" : "w-full"
                  }`}
                >
                  {canOrder ? (
                    <button
                      type="button"
                      onClick={() => onSelectItem(item)}
                      aria-label={`Xem chi tiết ${item.name}`}
                      className="w-full aspect-[4/3] overflow-hidden rounded-card bg-surface-container text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      <MenuItemImage
                        src={item.image_url}
                        alt={item.name}
                        className="w-full h-full"
                        iconClassName="w-9 h-9"
                      />
                    </button>
                  ) : (
                    <div
                      className={`w-full aspect-[4/3] overflow-hidden rounded-card bg-surface-container ${
                        !item.available ? "opacity-50" : ""
                      }`}
                    >
                      <MenuItemImage
                        src={item.image_url}
                        alt={item.name}
                        className="w-full h-full"
                        iconClassName="w-9 h-9"
                      />
                    </div>
                  )}

                  <div className="flex items-end justify-between gap-4">
                    {canOrder ? (
                      <button
                        type="button"
                        onClick={() => onSelectItem(item)}
                        className="flex flex-col gap-1 min-w-0 flex-1 text-left rounded-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                      >
                        <div className="flex items-baseline gap-2.5 flex-wrap">
                          <span className="font-label text-label-md text-primary tabular-nums">
                            {indexLabel}
                          </span>
                          <h3 className="font-headline text-headline-md text-on-surface">
                            {item.name}
                          </h3>
                          {badgeText && (
                            <span className="px-2 py-0.5 rounded-xs bg-primary-container text-primary font-label text-label-sm">
                              {badgeText}
                            </span>
                          )}
                        </div>
                        {item.description?.trim() && (
                          <p className="font-body text-body-sm text-on-surface-variant line-clamp-2">
                            {item.description}
                          </p>
                        )}
                        <ItemPriceDisplay item={item} size="md" />
                      </button>
                    ) : (
                      <div className="flex flex-col gap-1 min-w-0 flex-1">
                        <div className="flex items-baseline gap-2.5 flex-wrap">
                          <span className="font-label text-label-md text-primary tabular-nums">
                            {indexLabel}
                          </span>
                          <h3
                            className={`font-headline text-headline-md ${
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
                        <ItemPriceDisplay item={item} muted={!item.available} size="md" />
                      </div>
                    )}

                    {canOrder && (
                      <button
                        type="button"
                        onClick={() => handleQuickAction(item)}
                        aria-label={`Thêm ${item.name}`}
                        className="w-11 h-11 shrink-0 rounded-sm bg-surface-container-lowest border border-outline-variant text-on-surface hover:bg-primary-container hover:border-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center"
                      >
                        <Plus className="w-5 h-5" strokeWidth={1.5} aria-hidden="true" />
                      </button>
                    )}
                  </div>
                </article>
              );
            })}
          </div>
        </section>
      )}

      {/* Sticky Underline Category Tabs */}
      {nonEmptyCategories.length > 0 && (
        <nav
          aria-label="Danh mục thức uống"
          className="sticky top-[92px] z-10 bg-surface px-page-margin border-b border-outline-variant"
        >
          <div className="flex items-center gap-6 overflow-x-auto no-scrollbar">
            <button
              type="button"
              aria-current={activeCategoryId === "ALL" ? "true" : undefined}
              onClick={() => setSelectedCategoryId("ALL")}
              className={`min-h-11 py-3 border-b-2 whitespace-nowrap shrink-0 transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                activeCategoryId === "ALL"
                  ? "border-primary text-on-surface"
                  : "border-transparent text-on-surface-variant hover:text-on-surface"
              }`}
            >
              <span className="font-label text-label-md">Tất cả</span>
            </button>

            {nonEmptyCategories.map((category) => {
              const isSelected = activeCategoryId === category.id;
              return (
                <button
                  key={category.id}
                  type="button"
                  aria-current={isSelected ? "true" : undefined}
                  onClick={() => setSelectedCategoryId(category.id)}
                  className={`min-h-11 py-3 border-b-2 whitespace-nowrap shrink-0 transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                    isSelected
                      ? "border-primary text-on-surface"
                      : "border-transparent text-on-surface-variant hover:text-on-surface"
                  }`}
                >
                  <span className="font-label text-label-md">{category.name}</span>
                </button>
              );
            })}
          </div>
        </nav>
      )}

      {/* Hairline-Divided Flat Editorial Menu List */}
      <section className="px-page-margin flex-1">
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
                      className={`py-5 flex items-start justify-between gap-4 ${
                        !item.available ? "opacity-75" : ""
                      }`}
                    >
                      {canOrder ? (
                        <button
                          type="button"
                          onClick={() => onSelectItem(item)}
                          className="flex flex-col gap-1.5 min-w-0 flex-1 pt-0.5 text-left rounded-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                        >
                          {infoContent}
                        </button>
                      ) : (
                        <div className="flex flex-col gap-1.5 min-w-0 flex-1 pt-0.5">
                          {infoContent}
                        </div>
                      )}

                      <div
                        className={`relative w-24 h-24 shrink-0 ${
                          !item.available ? "opacity-50" : ""
                        }`}
                      >
                        {canOrder ? (
                          <button
                            type="button"
                            onClick={() => onSelectItem(item)}
                            aria-label={`Tùy chỉnh ${item.name}`}
                            className="block w-24 h-24 rounded-card overflow-hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                          >
                            <MenuItemImage
                              src={item.image_url}
                              alt={item.name}
                              className="w-24 h-24 rounded-card"
                            />
                          </button>
                        ) : (
                          <div className="w-24 h-24 rounded-card overflow-hidden">
                            <MenuItemImage
                              src={item.image_url}
                              alt={item.name}
                              className="w-24 h-24 rounded-card"
                            />
                          </div>
                        )}

                        {canOrder && (
                          <button
                            type="button"
                            onClick={() => handleQuickAction(item)}
                            aria-label={`Thêm ${item.name}`}
                            className="absolute -bottom-1.5 -right-1.5 w-11 h-11 rounded-sm bg-surface-container-lowest border border-outline-variant text-on-surface hover:bg-primary-container hover:border-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center"
                          >
                            <Plus
                              className="w-[18px] h-[18px]"
                              strokeWidth={1.5}
                              aria-hidden="true"
                            />
                          </button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))
        )}
      </section>

      {/* Edge-Inset Floating Bottom Cart Bar */}
      {cartItemCount >= 1 && (
        <div className="fixed bottom-4 left-0 right-0 z-30 max-w-md mx-auto px-page-margin pointer-events-none pb-[env(safe-area-inset-bottom)]">
          <button
            type="button"
            onClick={onOpenCart}
            aria-label={`Mở giỏ hàng, ${cartItemCount} món, tổng ${formatVND(cartTotalVnd)}`}
            className="pointer-events-auto w-full h-12 px-5 rounded-md bg-espresso-dark text-on-espresso-dark flex items-center justify-between transition-colors duration-state-change ease-state-change hover:bg-primary active:bg-primary-pressed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-surface"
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
          </button>
        </div>
      )}
    </main>
  );
}
