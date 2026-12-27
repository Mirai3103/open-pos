import { useMemo, useState, type ReactElement } from "react";
import { Search } from "lucide-react";
import { Switch } from "@/components/ui/switch";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import type { CatalogModel } from "@/features/catalog/lib/catalog-model";
import { matchesSearch } from "@/lib/search";
import { cn } from "@/lib/utils";

export interface TargetPickerProps {
  wholeMenu: boolean;
  categoryIds: string[];
  menuItemIds: string[];
  catalog: CatalogModel;
  error?: string;
  disabled?: boolean;
  onChange: (patch: { wholeMenu?: boolean; categoryIds?: string[]; menuItemIds?: string[] }) => void;
}

function toggleId(ids: readonly string[], id: string): string[] {
  return ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id];
}

export function TargetPicker({
  wholeMenu,
  categoryIds,
  menuItemIds,
  catalog,
  error,
  disabled,
  onChange,
}: TargetPickerProps): ReactElement {
  const [query, setQuery] = useState("");

  const categoryNameById = useMemo(
    () => new Map(catalog.categories.map((c) => [c.id, c.name])),
    [catalog.categories],
  );

  const visibleItems = useMemo(() => {
    const trimmed = query.trim();
    if (!trimmed) return catalog.items;
    return catalog.items.filter((item) => matchesSearch(trimmed, item.name, categoryNameById.get(item.categoryId)));
  }, [catalog.items, query, categoryNameById]);

  return (
    <div className="space-y-3 rounded-xl border border-border bg-muted/30 p-3.5">
      <div className="flex min-h-[48px] items-center justify-between gap-3">
        <div>
          <span className="text-xs font-bold text-foreground sm:text-sm">Áp dụng cho toàn menu</span>
          <p className="text-2xs text-muted-foreground">Tự động áp dụng cho mọi danh mục và món đang bán.</p>
        </div>
        <Switch
          checked={wholeMenu}
          disabled={disabled}
          aria-label="Áp dụng cho toàn menu"
          onCheckedChange={(checked) =>
            onChange({ wholeMenu: checked, categoryIds: [], menuItemIds: [] })
          }
        />
      </div>

      {!wholeMenu && (
        <div className="space-y-3 border-t border-border pt-3">
          <div className="space-y-2">
            <div className="text-xs font-bold text-foreground">Danh mục ({categoryIds.length})</div>
            {catalog.categories.length === 0 ? (
              <p className="text-xs text-muted-foreground">Chưa có danh mục nào trong thực đơn.</p>
            ) : (
              <div className="flex flex-wrap gap-2">
                {catalog.categories.map((cat) => (
                  <Chip
                    key={cat.id}
                    active={categoryIds.includes(cat.id)}
                    disabled={disabled}
                    onClick={() => onChange({ categoryIds: toggleId(categoryIds, cat.id) })}
                  >
                    {cat.name}
                  </Chip>
                ))}
              </div>
            )}
          </div>

          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs font-bold text-foreground">Món lẻ ({menuItemIds.length})</span>
              <div className="relative w-full sm:w-56">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <input
                  type="search"
                  value={query}
                  disabled={disabled}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Tìm món…"
                  aria-label="Tìm món áp dụng"
                  className={cn(INPUT_CLASS, "pl-9")}
                />
              </div>
            </div>
            {visibleItems.length === 0 ? (
              <p className="text-xs text-muted-foreground">Không tìm thấy món phù hợp.</p>
            ) : (
              <div className="flex max-h-48 flex-wrap gap-2 overflow-y-auto py-0.5">
                {visibleItems.map((item) => (
                  <Chip
                    key={item.id}
                    active={menuItemIds.includes(item.id)}
                    disabled={disabled}
                    onClick={() => onChange({ menuItemIds: toggleId(menuItemIds, item.id) })}
                  >
                    {item.name}
                  </Chip>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {error && (
        <p role="alert" className="text-2xs font-semibold text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
