import type { ReactElement } from "react";
import { Coffee, Flame, Layers, LayoutGrid, Plus, Utensils, Zap, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

export const CATALOG_VIEWS = ["items", "categories", "groups", "linker"] as const;

export type CatalogViewKey = (typeof CATALOG_VIEWS)[number];

export function parseCatalogView(value: unknown): CatalogViewKey {
  return CATALOG_VIEWS.includes(value as CatalogViewKey) ? (value as CatalogViewKey) : "items";
}

export interface CatalogCounts {
  items: number;
  categories: number;
  groups: number;
}

const PILLS: { view: CatalogViewKey; label: string; icon: LucideIcon; count?: (c: CatalogCounts) => string }[] = [
  { view: "items", label: "Món & Định giá", icon: Coffee, count: (c) => `${c.items} món` },
  { view: "categories", label: "Danh mục món", icon: LayoutGrid, count: (c) => `${c.categories} danh mục` },
  { view: "groups", label: "Nhóm Topping", icon: Layers, count: (c) => `${c.groups} nhóm` },
  { view: "linker", label: "Ma trận Gán Topping", icon: Zap },
];

export function CatalogHeader({
  canAdd,
  onNewItem,
  onManageStations,
}: {
  canAdd: boolean;
  onNewItem: () => void;
  onManageStations?: () => void;
}): ReactElement {
  return (
    <div className="flex flex-col justify-between gap-4 rounded-2xl border border-border bg-card p-5 shadow-2xs @min-[40rem]/manage:flex-row @min-[40rem]/manage:items-center">
      <div className="flex items-center gap-3.5">
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-primary/30 bg-primary-soft text-primary">
          <Utensils className="h-6 w-6" />
        </div>
        <div>
          <h2 className="font-display text-xl leading-tight font-semibold text-foreground sm:text-2xl">
            Trung tâm Quản lý Thực đơn & Nhóm Topping
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Thiết lập món, định giá đa kích cỡ (S/M/L), nhóm tùy chọn và ma trận gán topping hàng loạt cho quầy thu ngân.
          </p>
        </div>
      </div>
      <div className="flex shrink-0 flex-wrap items-center gap-2.5">
        {onManageStations && (
          <button
            type="button"
            onClick={onManageStations}
            className="flex h-12 min-h-[48px] shrink-0 items-center justify-center gap-2 rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground shadow-2xs transition hover:bg-muted active:scale-[0.98] sm:text-sm"
          >
            <Flame className="h-4 w-4 text-primary" />
            Quầy pha chế
          </button>
        )}
        <button
          type="button"
          disabled={!canAdd}
          title={canAdd ? undefined : "Tạo danh mục trước"}
          onClick={onNewItem}
          className="flex h-12 min-h-[48px] shrink-0 items-center justify-center gap-2 rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] disabled:opacity-50 sm:text-sm"
        >
          <Plus className="h-4 w-4" />+ THÊM MÓN MỚI (Ctrl+N)
        </button>
      </div>
    </div>
  );
}

export function CatalogPills({
  view,
  counts,
  onChange,
}: {
  view: CatalogViewKey;
  counts: CatalogCounts;
  onChange: (view: CatalogViewKey) => void;
}): ReactElement {
  return (
    <div className="rounded-2xl border border-border bg-card p-2 shadow-2xs">
      <div role="group" aria-label="Phân hệ thực đơn" className="flex items-center gap-2 overflow-x-auto">
        {PILLS.map(({ view: key, label, icon: Icon, count }) => {
          const active = key === view;
          return (
            <button
              key={key}
              type="button"
              aria-pressed={active}
              onClick={() => onChange(key)}
              className={cn(
                "flex h-12 min-h-[48px] shrink-0 items-center gap-2 rounded-xl px-4 text-xs whitespace-nowrap transition select-none outline-none focus-visible:ring-2 focus-visible:ring-ring sm:text-sm",
                active
                  ? "bg-selected font-bold text-selected-foreground shadow-xs"
                  : "font-semibold text-muted-foreground hover:bg-muted",
              )}
            >
              <Icon className={cn("h-4 w-4", active ? "text-selected-foreground" : "text-muted-foreground")} />
              <span>{label}</span>
              {count && (
                <span
                  className={cn(
                    "rounded-full px-2 py-0.5 font-mono text-2xs font-bold",
                    active ? "bg-background/15 text-selected-foreground" : "bg-muted text-muted-foreground",
                  )}
                >
                  {count(counts)}
                </span>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
}
