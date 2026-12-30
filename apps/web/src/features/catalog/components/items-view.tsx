// apps/web/src/features/catalog/components/items-view.tsx
import { useState, type ReactElement } from "react";
import { AlertTriangle, Plus, Search, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { filterItems, type CatalogModel } from "../lib/catalog-model";
import { effectiveGroupIds, inheritedGroupIds } from "../lib/item-editor-model";
import { INPUT_CLASS } from "./form-bits";
import { ItemCard } from "./item-card";

export interface ItemsViewProps {
  model: CatalogModel;
  /** Null creates a new item. */
  onOpenItem: (itemId: string | null) => void;
}

export function ItemsView({ model, onOpenItem }: ItemsViewProps): ReactElement {
  const [query, setQuery] = useState("");
  const [categoryId, setCategoryId] = useState("all");
  const [onlyUnorderable, setOnlyUnorderable] = useState(false);
  const unorderableCount = model.items.filter((i) => i.unorderable !== null).length;
  const activeFilter = onlyUnorderable && unorderableCount > 0;
  const baseVisible = filterItems(model, query, categoryId);
  const visible = activeFilter ? baseVisible.filter((i) => i.unorderable !== null) : baseVisible;
  const categoryName = new Map(model.categories.map((c) => [c.id, c.name]));
  const canAdd = model.categories.length > 0;

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs @7xl/manage:flex-row @7xl/manage:items-center">
        <div className="flex flex-1 flex-col gap-3 @min-[40rem]/manage:flex-row">
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <input
              aria-label="Tìm món"
              className={`${INPUT_CLASS} pr-12 pl-10`}
              value={query}
              placeholder="Tìm món nhanh (tên món, viết tắt: cfsd, tdcs)..."
              onChange={(e) => setQuery(e.target.value)}
            />
            {query && (
              <button
                type="button"
                aria-label="Xóa tìm kiếm"
                onClick={() => setQuery("")}
                className="absolute top-0 right-0 flex h-12 w-12 items-center justify-center text-muted-foreground hover:text-foreground"
              >
                <X className="h-4 w-4" />
              </button>
            )}
          </div>
          <select
            aria-label="Lọc theo danh mục"
            className={`${INPUT_CLASS} @min-[40rem]/manage:w-56`}
            value={categoryId}
            onChange={(e) => setCategoryId(e.target.value)}
          >
            <option value="all">Tất cả danh mục</option>
            {model.categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
        <button
          type="button"
          disabled={!canAdd}
          title={canAdd ? undefined : "Tạo danh mục trước"}
          onClick={() => onOpenItem(null)}
          className="flex h-12 min-h-[48px] items-center justify-center gap-2 rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] disabled:opacity-50 sm:text-sm"
        >
          <Plus className="h-4 w-4" />+ THÊM MÓN MỚI (Ctrl+N)
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <p className="text-xs text-muted-foreground">
          Hiển thị: <span className="font-mono font-bold text-foreground">{visible.length} món</span>
        </p>
        {unorderableCount > 0 && (
          <button
            type="button"
            aria-pressed={activeFilter}
            onClick={() => setOnlyUnorderable((v) => !v)}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1.5 rounded-xl border px-3 py-1.5 text-2xs font-bold transition select-none",
              activeFilter
                ? "border-warning bg-warning-soft text-warning shadow-2xs"
                : "border-warning/40 bg-card text-warning hover:bg-warning-soft/60",
            )}
          >
            <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
            <span>
              {activeFilter
                ? `Đang lọc: Món đang ẩn (${unorderableCount})`
                : `Đang ẩn trên POS (${unorderableCount})`}
            </span>
          </button>
        )}
      </div>

      {model.items.length === 0 ? (
        <p className="rounded-2xl border border-dashed border-border p-10 text-center text-sm text-muted-foreground">
          Chưa có món nào trong thực đơn
        </p>
      ) : visible.length === 0 ? (
        <p className="rounded-2xl border border-dashed border-border p-10 text-center text-sm text-muted-foreground">
          Không tìm thấy món phù hợp
        </p>
      ) : (
        <div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2 @7xl/manage:grid-cols-3 @min-[108rem]/manage:grid-cols-4 @min-[136rem]/manage:grid-cols-5">
          {visible.map((item) => (
            <ItemCard
              key={item.id}
              item={item}
              categoryName={categoryName.get(item.categoryId) ?? ""}
              groupCount={
                effectiveGroupIds(inheritedGroupIds(model.categories, item.categoryId), item.directGroupIds, item.excludedGroupIds)
                  .length
              }
              onOpen={() => onOpenItem(item.id)}
            />
          ))}
        </div>
      )}
    </div>
  );
}
