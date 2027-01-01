import { XCircle } from "lucide-react";
import type { SalesPreparationUnitResponse } from "@/api/generated/models";

export interface CancellableUnitsListProps {
  units: readonly SalesPreparationUnitResponse[];
  onRequestCancelUnit: (unit: SalesPreparationUnitResponse) => void;
}

/**
 * Lists QUEUED preparation units that can still be cancelled individually from POS,
 * showing `#unit_number`, compact modifier names, and preparation note so duplicate
 * items in the same order can be told apart before cancelling.
 */
export function CancellableUnitsList({
  units,
  onRequestCancelUnit,
}: CancellableUnitsListProps) {
  if (units.length === 0) return null;

  return (
    <div className="space-y-1 pt-1">
      <p className="text-2xs font-bold uppercase tracking-wider text-muted-foreground">
        Món chờ pha (có thể hủy)
      </p>
      {units.map((unit) => {
        const modifierNames = (unit.modifiers ?? [])
          .map((m) => m.option_name?.trim() ?? "")
          .filter(Boolean);
        const note = unit.preparation_note?.trim() ?? "";
        const title = `${unit.item_name ?? ""}${unit.size_name ? ` (${unit.size_name})` : ""}`;

        return (
          <div
            key={unit.id}
            className="flex items-center justify-between gap-2 rounded-xl border border-border/70 bg-card px-3 py-2"
          >
            <div className="min-w-0 flex-1 space-y-0.5">
              <p className="truncate text-xs font-medium text-foreground">
                {unit.unit_number != null && (
                  <span className="mr-1.5 font-mono text-2xs font-bold text-muted-foreground">
                    {`#${unit.unit_number}`}
                  </span>
                )}
                <span>{title}</span>
              </p>
              {modifierNames.length > 0 && (
                <p className="truncate text-2xs text-muted-foreground">
                  {modifierNames.join(", ")}
                </p>
              )}
              {note && (
                <p className="truncate text-2xs italic text-muted-foreground">
                  {note}
                </p>
              )}
            </div>
            <button
              type="button"
              onClick={() => onRequestCancelUnit(unit)}
              className="inline-flex h-8 items-center gap-1 rounded-lg border border-destructive/30 px-2.5 text-2xs font-semibold text-destructive hover:bg-destructive-soft transition shrink-0 cursor-pointer pointer-coarse:h-12 pointer-coarse:min-h-[48px]"
            >
              <XCircle aria-hidden className="h-3.5 w-3.5" />
              <span>Hủy món</span>
            </button>
          </div>
        );
      })}
    </div>
  );
}
