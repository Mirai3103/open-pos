import { useState, type ReactElement } from "react";
import { Check, Search } from "lucide-react";
import type { StoreBank } from "@/api/generated/models";
import { cn } from "@/lib/utils";
import { filterBanks } from "../lib/store-form";

export interface BankPickerProps {
  banks: readonly StoreBank[];
  value: string;
  onChange: (bin: string) => void;
  invalid?: boolean;
}

/** A search box over the embedded bank list; the selected bank stays on top. */
export function BankPicker({ banks, value, onChange, invalid = false }: BankPickerProps): ReactElement {
  const [query, setQuery] = useState("");
  const selected = banks.find((b) => b.bin === value) ?? null;
  const matches = filterBanks(banks, query).filter((b) => b.bin !== value);

  return (
    <div className={cn("rounded-xl border bg-card focus-within:ring-2 focus-within:ring-ring", invalid ? "border-destructive" : "border-border focus-within:border-ring")}>
      <div className="flex items-center gap-2 border-b border-border px-3">
        <Search className="h-4 w-4 text-muted-foreground" />
        <input
          aria-label="Tìm ngân hàng"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Tìm theo tên hoặc mã ngân hàng"
          className="min-h-[44px] w-full bg-transparent text-sm outline-none"
        />
      </div>
      <ul role="listbox" aria-label="Ngân hàng thụ hưởng" className="max-h-56 overflow-y-auto p-1">
        {selected && (
          <li role="option" aria-selected>
            <span className="flex min-h-[44px] items-center justify-between rounded-lg bg-primary-soft px-3 text-sm font-bold text-primary">
              <span>
                {selected.short_name} <span className="font-mono text-2xs">BIN {selected.bin}</span>
              </span>
              <Check className="h-4 w-4" />
            </span>
          </li>
        )}
        {matches.map((bank) => (
          <li key={bank.bin} role="option" aria-selected={false}>
            <button
              type="button"
              onClick={() => onChange(bank.bin ?? "")}
              className="flex min-h-[44px] w-full flex-col items-start justify-center rounded-lg px-3 text-left hover:bg-muted"
            >
              <span className="text-sm font-semibold text-foreground">{bank.short_name}</span>
              <span className="text-2xs text-muted-foreground">{bank.name}</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
