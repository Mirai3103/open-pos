import { useState, type ReactElement } from "react";
import { Search } from "lucide-react";
import { KIND_LABEL } from "../lib/ingredients";
import { filterStock, type StockItem } from "../lib/stock";

const PICKER_LIMIT = 8;

/** Any Ingredient, retired ones included, so a Manager can bring one to zero (spec §3.4). */
export function StockPicker({ items, onPick }: { items: StockItem[]; onPick: (item: StockItem) => void }): ReactElement {
  const [query, setQuery] = useState("");
  const picks = query.trim() ? filterStock(items, { query, kind: "all", showRetired: true }).slice(0, PICKER_LIMIT) : [];
  return (
    <div className="space-y-2">
      <label className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-input bg-card px-3 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
        <Search className="h-4 w-4 text-muted-foreground" />
        <input
          aria-label="Tìm nguyên liệu"
          placeholder="Tìm nguyên liệu…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="w-full bg-transparent text-sm outline-none"
        />
      </label>
      {query.trim() !== "" &&
        (picks.length === 0 ? (
          <p className="text-xs text-muted-foreground">Không tìm thấy nguyên liệu phù hợp.</p>
        ) : (
          <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border">
            {picks.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  onClick={() => onPick(item)}
                  className="flex min-h-[48px] w-full items-center justify-between gap-3 px-3 text-left text-sm hover:bg-primary-soft"
                >
                  <span className="font-semibold text-foreground">{item.name}</span>
                  <span className="text-2xs text-muted-foreground">{item.retired ? "Ngừng dùng" : KIND_LABEL[item.kind]}</span>
                </button>
              </li>
            ))}
          </ul>
        ))}
    </div>
  );
}
