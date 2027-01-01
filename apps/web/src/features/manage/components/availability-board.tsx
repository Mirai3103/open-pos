import type { ReactElement } from "react";
import { Filter, Inbox, LayoutGrid, RotateCcw, Search, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { StockCard, type CatalogDeepLinkTarget } from "./availability-item-card";
import { AvailabilityStats } from "./availability-stats";
import { StockIconGlyph } from "./stock-icon";
import {
  ALL_SCOPE,
  EMPTY_FILTER,
  TOPPINGS_SCOPE,
  hasUnavailableOptionInGroup,
  type AvailabilityFilter,
  type AvailabilityKind,
  type AvailabilityView,
} from "../lib/availability";
import { categoryIcon, filterCards, summarizeCards, toStockCards, type StockIcon } from "../lib/availability-cards";

export interface AvailabilityBoardProps {
  view: AvailabilityView;
  filter: AvailabilityFilter;
  onFilterChange: (filter: AvailabilityFilter) => void;
  onToggle: (kind: AvailabilityKind, id: string, next: boolean, name: string) => void;
  onRestore: () => void;
  canAdministerCatalog?: boolean;
  onInspectGroupOptions?: (groupName: string) => void;
  onOpenCatalog?: (target: CatalogDeepLinkTarget) => void;
}

function Pill({ active, label, icon, onClick }: { active: boolean; label: string; icon?: StockIcon | "all"; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        "flex h-12 min-h-[48px] shrink-0 cursor-pointer items-center gap-2 rounded-xl px-4 text-xs transition select-none outline-none focus-visible:ring-2 focus-visible:ring-ring sm:text-sm",
        active
          ? "bg-selected font-bold text-selected-foreground shadow-xs"
          : "border border-border font-medium text-muted-foreground hover:bg-muted hover:text-foreground",
      )}
    >
      {icon === "all" ? <LayoutGrid className="h-4 w-4" /> : icon ? <StockIconGlyph icon={icon} className="h-4 w-4" /> : null}
      <span>{label}</span>
    </button>
  );
}

function EmptyPanel({ title, hint, action }: { title: string; hint: string; action?: ReactElement }): ReactElement {
  return (
    <div className="col-span-full flex flex-col items-center justify-center rounded-2xl border border-border bg-card p-8 py-16 text-center text-muted-foreground">
      <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-muted text-muted-foreground">
        <Inbox className="h-6 w-6 stroke-[1.5]" />
      </div>
      <h3 className="text-sm font-bold text-foreground">{title}</h3>
      <p className="mt-1 max-w-sm text-xs text-muted-foreground">{hint}</p>
      {action}
    </div>
  );
}

export function AvailabilityBoard({
  view,
  filter,
  onFilterChange,
  onToggle,
  onRestore,
  canAdministerCatalog = false,
  onInspectGroupOptions,
  onOpenCatalog,
}: AvailabilityBoardProps): ReactElement {
  const allCards = toStockCards(view);
  const summary = summarizeCards(allCards);
  const set = (patch: Partial<AvailabilityFilter>) => onFilterChange({ ...filter, ...patch });

  if (allCards.length === 0) {
    return (
      <section className="space-y-5">
        <h2 className="sr-only">Danh sách món và tùy chọn</h2>
        <AvailabilityStats summary={summary} restoreCount={view.unavailableRefs.length} onRestore={onRestore} />
        <EmptyPanel title="Chưa có món nào trong thực đơn" hint="Thêm món ở mục Thực đơn & Topping để bật/tắt tại đây." />
      </section>
    );
  }

  const cards = filterCards(allCards, filter);

  return (
    <section className="space-y-5">
      <h2 className="sr-only">Danh sách món và tùy chọn</h2>
      <AvailabilityStats summary={summary} restoreCount={view.unavailableRefs.length} onRestore={onRestore} />

      <div className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-card">
        <div className="flex flex-col items-stretch gap-3 @3xl/manage:flex-row @3xl/manage:items-center">
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <input
              type="text"
              value={filter.query}
              onChange={(e) => set({ query: e.target.value })}
              aria-label="Tìm món hoặc topping"
              placeholder="Tìm theo tên món hoặc mã (cfsd, bạc xỉu, trà đào, topping...)"
              className="h-12 min-h-[48px] w-full rounded-xl border border-input bg-muted pr-10 pl-10 text-sm font-medium text-foreground transition outline-none placeholder:text-muted-foreground focus:border-ring focus:bg-card focus-visible:ring-2 focus-visible:ring-ring"
            />
            {filter.query && (
              <button
                type="button"
                aria-label="Xóa tìm kiếm"
                onClick={() => set({ query: "" })}
                className="absolute inset-y-0 right-0 flex h-12 min-h-[48px] w-12 min-w-[48px] cursor-pointer items-center justify-center text-muted-foreground hover:text-foreground"
              >
                <X className="h-4 w-4" />
              </button>
            )}
          </div>
          <button
            type="button"
            aria-pressed={filter.onlyUnavailable}
            onClick={() => set({ onlyUnavailable: !filter.onlyUnavailable })}
            className={cn(
              "flex h-12 min-h-[48px] cursor-pointer items-center justify-center gap-2 rounded-xl px-4 text-xs transition select-none sm:text-sm",
              filter.onlyUnavailable
                ? "border-2 border-destructive bg-destructive-soft font-bold text-destructive shadow-xs"
                : "border border-border bg-card font-semibold text-foreground shadow-2xs hover:bg-muted",
            )}
          >
            <Filter className={cn("h-4 w-4", filter.onlyUnavailable ? "text-destructive" : "text-muted-foreground")} />
            <span>{filter.onlyUnavailable ? "Đang lọc: Chỉ món Tạm hết" : "Chỉ xem món Tạm hết"}</span>
          </button>
        </div>

        <div role="group" aria-label="Danh mục" className="flex items-center gap-2 overflow-x-auto pt-1 pb-1">
          <Pill active={filter.scope === ALL_SCOPE} label="Tất cả" icon="all" onClick={() => set({ scope: ALL_SCOPE })} />
          {view.categories.map((cat) => (
            <Pill key={cat.id} active={filter.scope === cat.id} label={cat.name} icon={categoryIcon(cat.name)} onClick={() => set({ scope: cat.id })} />
          ))}
          {view.groups.length > 0 && (
            <Pill active={filter.scope === TOPPINGS_SCOPE} label="Topping" icon="layers" onClick={() => set({ scope: TOPPINGS_SCOPE })} />
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3.5 @3xl/manage:grid-cols-2 @min-[96rem]/manage:grid-cols-3 @min-[108rem]/manage:grid-cols-4 @min-[136rem]/manage:grid-cols-5">
        {cards.length === 0 ? (
          <EmptyPanel
            title="Không tìm thấy món hoặc topping phù hợp"
            hint="Thử thay đổi từ khóa tìm kiếm hoặc chọn danh mục khác."
            action={
              <button
                type="button"
                onClick={() => onFilterChange(EMPTY_FILTER)}
                className="mt-4 flex h-12 min-h-[48px] cursor-pointer items-center gap-1.5 rounded-xl border border-primary/30 bg-primary-soft/60 px-5 text-xs font-bold text-primary transition select-none hover:border-primary/60 hover:bg-primary-soft"
              >
                <RotateCcw className="h-4 w-4" />
                <span>Xóa bộ lọc & Hiển thị tất cả</span>
              </button>
            }
          />
        ) : (
          cards.map((card) => (
            <StockCard
              key={`${card.kind}:${card.id}`}
              card={card}
              onToggle={onToggle}
              canAdministerCatalog={canAdministerCatalog}
              hasOffOptionForGroup={
                card.unorderable?.reason === "GROUP_UNSATISFIABLE"
                  ? hasUnavailableOptionInGroup(view, card.unorderable.groupId)
                  : false
              }
              onInspectGroupOptions={onInspectGroupOptions}
              onOpenCatalog={onOpenCatalog}
            />
          ))
        )}
      </div>
    </section>
  );
}
