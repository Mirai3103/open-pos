import * as React from "react";
import { Search, X, Coffee } from "lucide-react";
import type {
  CatalogSellableCategoryResponse,
  CatalogSellableItemResponse,
} from "@/api/generated/models";
import { CategoryNav } from "./category-nav";
import { MenuItemCard } from "./menu-item-card";
import { filterSellableItems } from "../lib/search";

export interface MenuGridProps {
  categories?: CatalogSellableCategoryResponse[];
  onSelectItem: (item: CatalogSellableItemResponse) => void;
  headerAction?: React.ReactNode;
  disabled?: boolean;
  /** Per menu item id, how many the drafted round already holds. */
  orderedQuantities?: ReadonlyMap<string, number>;
}

export function MenuGrid({
  categories = [],
  onSelectItem,
  headerAction,
  disabled = false,
  orderedQuantities,
}: MenuGridProps) {
  const [selectedCategoryId, setSelectedCategoryId] = React.useState<string | null>(
    null,
  );
  const [searchQuery, setSearchQuery] = React.useState("");
  const searchInputRef = React.useRef<HTMLInputElement>(null);

  // Global shortcut '/' to focus search input
  React.useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (
        e.key === "/" &&
        document.activeElement?.tagName !== "INPUT" &&
        document.activeElement?.tagName !== "TEXTAREA"
      ) {
        e.preventDefault();
        searchInputRef.current?.focus();
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, []);

  const filteredItems = React.useMemo(() => {
    return filterSellableItems(categories, selectedCategoryId, searchQuery);
  }, [categories, selectedCategoryId, searchQuery]);

  // Find category name for item
  const categoryNameMap = React.useMemo(() => {
    const map = new Map<string, string>();
    for (const cat of categories) {
      for (const item of cat.items ?? []) {
        if (item.id && cat.name) {
          map.set(item.id, cat.name);
        }
      }
    }
    return map;
  }, [categories]);

  return (
    <section className="@container flex flex-1 flex-col overflow-hidden bg-background">
      <div className="flex min-h-0 flex-1 flex-col @min-[640px]:flex-row">
        <CategoryNav categories={categories} selectedId={selectedCategoryId} onSelect={setSelectedCategoryId} />

        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          {/* Top Search Toolbar */}
          <div className="flex flex-col gap-2.5 border-b border-border bg-card px-4 py-3 shrink-0 shadow-2xs">
            {/* Search Input Bar + Optional Action */}
            <div className="flex items-center gap-2.5">
              <div className="relative flex-1 min-w-0">
                <Search className="absolute left-3.5 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground pointer-events-none" />
                <input
                  ref={searchInputRef}
                  type="text"
                  aria-label="Tìm món nhanh"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="Tìm món nhanh (tên món, viết tắt: cfsd, bx)... [/]"
                  className="h-12 w-full rounded-xl border border-border bg-muted/40 pl-10 pr-12 text-sm font-medium text-foreground placeholder:text-muted-foreground focus:border-primary focus:bg-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring transition-all"
                />
                {searchQuery ? (
                  <button
                    type="button"
                    aria-label="Xóa tìm kiếm"
                    onClick={() => {
                      setSearchQuery("");
                      searchInputRef.current?.focus();
                    }}
                    className="absolute right-1 top-1/2 -translate-y-1/2 h-11 w-11 min-h-[44px] min-w-[44px] rounded-lg flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <X className="h-4 w-4" />
                  </button>
                ) : (
                  <kbd className="absolute right-3 top-1/2 -translate-y-1/2 pointer-events-none rounded border border-border bg-card px-1.5 py-0.5 font-mono text-2xs text-muted-foreground shadow-2xs">
                    /
                  </kbd>
                )}
              </div>
              {headerAction && <div className="shrink-0">{headerAction}</div>}
            </div>
          </div>

          {/* Product Card Grid Container */}
          <div className="flex-1 overflow-y-auto p-4">
            {filteredItems.length > 0 ? (
              <div className="grid grid-cols-[repeat(auto-fill,minmax(180px,1fr))] sm:grid-cols-[repeat(auto-fill,minmax(190px,1fr))] 2xl:grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-3 sm:gap-3.5">
                {filteredItems.map((item) => (
                  <MenuItemCard
                    key={item.id}
                    item={item}
                    categoryName={item.id ? categoryNameMap.get(item.id) : undefined}
                    onSelect={onSelectItem}
                    disabled={disabled}
                    orderedQuantity={item.id ? orderedQuantities?.get(item.id) : undefined}
                  />
                ))}
              </div>
            ) : (
              <div className="flex h-full flex-col items-center justify-center p-8 text-center text-muted-foreground gap-3">
                <div className="h-16 w-16 rounded-2xl bg-muted/60 flex items-center justify-center text-muted-foreground/60 border border-border">
                  <Coffee className="h-8 w-8" />
                </div>
                <div className="space-y-1">
                  <p className="text-sm font-bold text-foreground">Không tìm thấy món phù hợp</p>
                  <p className="text-xs text-muted-foreground">
                    Thử đổi từ khóa tìm kiếm hoặc chọn danh mục khác
                  </p>
                </div>
              </div>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}
