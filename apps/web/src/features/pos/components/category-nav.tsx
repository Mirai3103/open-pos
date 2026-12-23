import type { CatalogSellableCategoryResponse } from "@/api/generated/models";
import { playTapChirp } from "@/lib/sound";

export interface CategoryNavProps {
  categories: CatalogSellableCategoryResponse[];
  /** null is "Tất cả". */
  selectedId: string | null;
  onSelect: (id: string | null) => void;
}

/**
 * The menu categories: a left rail when the menu area is wide enough, a
 * scrolling row of pills when it is not (container queries on the menu panel).
 */
export function CategoryNav({ categories, selectedId, onSelect }: CategoryNavProps) {
  const total = categories.reduce((sum, cat) => sum + (cat.items?.length ?? 0), 0);
  const entries = [
    { id: null as string | null, name: "Tất cả", count: total },
    ...categories.map((cat) => ({ id: cat.id ?? null, name: cat.name ?? "", count: cat.items?.length ?? 0 })),
  ];

  return (
    <nav
      aria-label="Danh mục"
      className="flex shrink-0 items-center gap-2 overflow-x-auto no-scrollbar border-b border-border bg-card px-4 py-2 @min-[640px]:w-44 @min-[640px]:flex-col @min-[640px]:items-stretch @min-[640px]:overflow-x-hidden @min-[640px]:overflow-y-auto @min-[640px]:border-b-0 @min-[640px]:border-r @min-[640px]:px-3 @min-[640px]:py-3"
    >
      <p className="hidden px-1 text-2xs font-bold uppercase tracking-wider text-muted-foreground @min-[640px]:block">
        Danh mục
      </p>
      {entries.map((entry) => {
        const isSelected = selectedId === entry.id;
        return (
          <button
            key={entry.id ?? "all"}
            type="button"
            aria-pressed={isSelected}
            onClick={() => {
              playTapChirp();
              onSelect(entry.id);
            }}
            className={`min-h-[48px] shrink-0 inline-flex items-center justify-between gap-2 rounded-xl px-4 text-sm font-semibold transition-all select-none outline-none focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.98] @min-[640px]:px-3 @min-[640px]:py-2 @min-[640px]:text-left ${
              isSelected
                ? "bg-primary text-primary-foreground shadow-xs"
                : "border border-border bg-card text-foreground hover:bg-muted"
            }`}
          >
            <span>{entry.name}</span>
            <span
              className={`rounded-full px-2 py-0.5 text-2xs font-mono font-bold ${
                isSelected ? "bg-primary-foreground/20 text-primary-foreground" : "bg-muted text-muted-foreground"
              }`}
            >
              {entry.count}
            </span>
          </button>
        );
      })}
    </nav>
  );
}
