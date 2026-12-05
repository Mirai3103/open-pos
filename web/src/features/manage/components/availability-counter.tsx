import type { ReactElement } from "react";
import { cn } from "@/lib/utils";
import { useAvailabilityMenu } from "../api/use-availability";
import { toAvailabilityView } from "../lib/availability";
import { summarizeCards, toStockCards } from "../lib/availability-cards";

/** A counter inside the active manage tab (`aria-selected` on its `group` link) sits on the Inverse fill. */
const ACTIVE_TAB_COUNTER =
  "group-aria-selected:border-background/30 group-aria-selected:bg-background/15 group-aria-selected:text-background group-aria-selected:shadow-none";

/**
 * The stock tab's badge: success at zero, destructive while anything is off
 * (design). Inside the active (Inverse) tab it turns neutral, so it stays
 * legible on the foreground fill in both themes.
 */
export function TabCounter({ count }: { count: number }): ReactElement {
  return (
    <span
      className={cn(
        "rounded-full border px-2 py-0.5 font-mono text-2xs font-bold",
        count > 0
          ? "border-destructive bg-destructive text-destructive-foreground shadow-xs"
          : "border-success/80 bg-success/80 text-success-foreground",
        ACTIVE_TAB_COUNTER,
      )}
    >
      {`${count} tạm hết`}
    </span>
  );
}

/** The catalog tab's badge: how many Menu Items exist. */
export function ItemCountBadge({ count }: { count: number }): ReactElement {
  return (
    <span
      className={cn(
        "rounded-full border border-primary/30 bg-primary-soft px-2 py-0.5 font-mono text-2xs font-bold text-primary",
        ACTIVE_TAB_COUNTER,
      )}
    >
      {`${count} món`}
    </span>
  );
}

function useStockSummary() {
  const { data } = useAvailabilityMenu();
  return summarizeCards(toStockCards(toAvailabilityView(data)));
}

/** Shares the tab's query cache, so it costs no extra request. */
export function AvailabilityCounter(): ReactElement {
  return <TabCounter count={useStockSummary().unavailable} />;
}

export function CatalogItemCounter(): ReactElement {
  return <ItemCountBadge count={useStockSummary().items} />;
}
