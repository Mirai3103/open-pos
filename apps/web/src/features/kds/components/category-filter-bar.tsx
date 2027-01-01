import type { ReactElement } from "react";
import { Coffee, Layers } from "lucide-react";
import { cn } from "@/lib/utils";

export interface CategoryFilterBarProps {
  categories: string[];
  active: string | null;
  onSelect: (category: string | null) => void;
}

export function CategoryFilterBar({ categories, active, onSelect }: CategoryFilterBarProps): ReactElement | null {
  if (categories.length === 0) return null;

  return (
    <div className="flex items-center gap-2 bg-muted/90 p-1.5 rounded-2xl border border-border/80 overflow-x-auto shrink-0">
      <button
        type="button"
        aria-pressed={active === null}
        onClick={() => onSelect(null)}
        className={cn(
          "min-h-[48px] h-12 px-4 rounded-xl text-xs font-semibold transition flex items-center gap-2 cursor-pointer shrink-0",
          active === null
            ? "bg-selected text-selected-foreground border border-selected shadow-xs font-bold"
            : "text-muted-foreground hover:text-foreground hover:bg-card/60",
        )}
      >
        <Layers className={cn("w-4 h-4", active === null ? "text-selected-foreground" : "text-primary")} />
        <span>Tất cả</span>
      </button>
      {categories.map((category) => (
        <button
          key={category}
          type="button"
          aria-pressed={active === category}
          onClick={() => onSelect(category)}
          className={cn(
            "min-h-[48px] h-12 px-4 rounded-xl text-xs font-semibold transition flex items-center gap-2 cursor-pointer shrink-0",
            active === category
              ? "bg-selected text-selected-foreground border border-selected shadow-xs font-bold"
              : "text-muted-foreground hover:text-foreground hover:bg-card/60",
          )}
        >
          <Coffee className={cn("w-4 h-4", active === category ? "text-selected-foreground" : "text-muted-foreground")} />
          <span>{category}</span>
        </button>
      ))}
    </div>
  );
}
