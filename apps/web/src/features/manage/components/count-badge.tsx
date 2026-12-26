import type { ReactElement } from "react";
import { cn } from "@/lib/utils";

/** A counter inside the active sidebar item (`aria-current="page"` on its `group` link) sits on the Inverse fill. */
export const ACTIVE_TAB_COUNTER =
  "group-aria-[current=page]:border-background/30 group-aria-[current=page]:bg-background/15 group-aria-[current=page]:text-background group-aria-[current=page]:shadow-none";

/**
 * A sidebar item's plain count (menu items, staff): neutral, and neutral on the
 * Inverse fill when its item is active, so it reads in both themes.
 */
export function CountBadge({ label }: { label: string }): ReactElement {
  return (
    <span
      className={cn(
        "rounded-full border border-border bg-muted px-2 py-0.5 font-mono text-2xs font-bold text-muted-foreground",
        ACTIVE_TAB_COUNTER,
      )}
    >
      {label}
    </span>
  );
}
