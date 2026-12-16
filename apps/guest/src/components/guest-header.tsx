import { Tabs } from "@base-ui/react/tabs";
import { BRAND_LOGO_MARK, BRAND_NAME, type BrandLogoAsset } from "@/lib/brand";

export type GuestTab = "menu" | "orders";

export interface GuestHeaderProps {
  storeName: string;
  tableName: string;
  /** Number of active/pending items or rounds on the table; badge shown when > 0. */
  ordersCount?: number;
}

export interface BrandMarkProps {
  className?: string;
  assetOverride?: BrandLogoAsset;
}

export function BrandMark({ className = "w-6 h-6", assetOverride }: BrandMarkProps) {
  const logo = assetOverride ?? BRAND_LOGO_MARK;
  if (logo.kind === "img") {
    return (
      <img
        src={logo.src}
        alt={BRAND_NAME}
        className={`shrink-0 object-contain ${className}`}
      />
    );
  }
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={logo.viewBox}
      fill="currentColor"
      aria-hidden="true"
      className={`shrink-0 text-primary ${className}`}
      dangerouslySetInnerHTML={{ __html: logo.innerHtml }}
    />
  );
}

/** @deprecated Use BrandMark instead. */
export const MayBrandMark = BrandMark;

/**
 * Sticky Zen Specialty top bar with inline brand mark, serif store title,
 * table label, and Base UI architectural underline navigation tabs (`Thực đơn` / `Đơn của bàn`).
 * Must be rendered inside a Base UI `<Tabs.Root>`.
 */
export function GuestHeader({
  storeName,
  tableName,
  ordersCount = 0,
}: GuestHeaderProps) {
  return (
    <header className="bg-surface sticky top-0 z-20">
      <div className="px-page-margin h-12 pt-2 flex items-center justify-between gap-3">
        <div className="flex items-center gap-2 min-w-0">
          <BrandMark className="w-6 h-6" />
          <span className="font-headline text-headline-sm text-on-surface tracking-tight truncate">
            {storeName}
          </span>
        </div>
        <span className="font-label text-label-md text-on-surface-variant shrink-0">
          {tableName}
        </span>
      </div>

      <div className="px-page-margin">
        <Tabs.List
          activateOnFocus
          aria-label="Điều hướng bàn"
          className="relative flex items-center gap-6 border-b border-outline-variant"
        >
          <Tabs.Tab
            id="tab-menu"
            value="menu"
            className="min-h-11 py-2.5 whitespace-nowrap text-on-surface-variant hover:text-on-surface data-active:text-on-surface transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-xs"
          >
            <span className="font-label text-label-lg">Thực đơn</span>
          </Tabs.Tab>

          <Tabs.Tab
            id="tab-table-orders"
            value="orders"
            className="min-h-11 py-2.5 whitespace-nowrap text-on-surface-variant hover:text-on-surface data-active:text-on-surface transition-colors duration-state-change ease-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-xs"
          >
            <span className="font-label text-label-lg inline-flex items-center gap-1.5">
              <span>Đơn của bàn</span>
              {ordersCount > 0 && (
                <>
                  <span className="tabular-nums" aria-hidden="true">
                    ({ordersCount})
                  </span>
                  <span className="sr-only"> ({ordersCount} món)</span>
                </>
              )}
            </span>
          </Tabs.Tab>

          <Tabs.Indicator
            aria-hidden="true"
            className="pointer-events-none absolute bottom-0 left-0 h-0.5 w-(--active-tab-width) translate-x-(--active-tab-left) bg-primary transition-[transform,width] duration-200 ease-surface-enter"
          />
        </Tabs.List>
      </div>
    </header>
  );
}
