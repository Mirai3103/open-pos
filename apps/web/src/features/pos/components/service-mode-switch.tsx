import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { ShoppingBag, Utensils } from "lucide-react";

export interface ServiceModeSwitchProps {
  mode: "TAKEAWAY" | "DINE_IN";
  /** DINE_IN only: leave this table's Session open and start on a takeaway. */
  onTakeaway?: () => void;
  /** The action beside the switch (Hủy đơn). */
  children?: ReactNode;
}

const SEGMENT =
  "min-h-[44px] rounded-lg px-3 text-xs flex items-center justify-center gap-1.5 select-none outline-none focus-visible:ring-2 focus-visible:ring-ring";
const ACTIVE = `${SEGMENT} font-bold bg-selected text-selected-foreground shadow-xs`;
const IDLE = `${SEGMENT} font-medium text-foreground hover:bg-card`;

/** "Tại bàn | Mang đi" at the top of the order panel. */
export function ServiceModeSwitch({ mode, onTakeaway, children }: ServiceModeSwitchProps) {
  const dineIn = (
    <>
      <Utensils className="h-3.5 w-3.5" />
      <span>Tại bàn</span>
    </>
  );
  const takeaway = (
    <>
      <ShoppingBag className="h-3.5 w-3.5" />
      <span>Mang đi</span>
    </>
  );

  return (
    <div className="flex items-center gap-2">
      <div role="group" aria-label="Hình thức phục vụ" className="grid flex-1 grid-cols-2 gap-1.5 rounded-xl border border-border bg-muted p-1">
        {mode === "DINE_IN" ? (
          <>
            <div aria-current="true" className={ACTIVE}>{dineIn}</div>
            <button type="button" onClick={onTakeaway} className={IDLE}>{takeaway}</button>
          </>
        ) : (
          <>
            <Link to="/tables" className={IDLE}>{dineIn}</Link>
            <div aria-current="true" className={ACTIVE}>{takeaway}</div>
          </>
        )}
      </div>
      {children}
    </div>
  );
}
