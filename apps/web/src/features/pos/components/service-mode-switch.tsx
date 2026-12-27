import type { ReactNode } from "react";
import { ShoppingBag, Utensils } from "lucide-react";
import type { ServiceMode } from "../lib/dine-in";

export interface ServiceModeSwitchProps {
  mode: ServiceMode;
  onChange: (mode: ServiceMode) => void;
  locked: boolean;
  disabled?: boolean;
  /** The action beside the switch (Hủy đơn or Đơn mới). */
  children?: ReactNode;
}

const SEGMENT =
  "min-h-[44px] rounded-lg px-3 text-xs flex items-center justify-center gap-1.5 select-none outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50 disabled:cursor-not-allowed";
const ACTIVE = `${SEGMENT} font-bold bg-selected text-selected-foreground shadow-xs`;
const IDLE = `${SEGMENT} font-medium text-foreground hover:bg-card`;
const LOCKED_TITLE = "Đơn đã chốt hoặc đã gửi bếp, không đổi hình thức được";

/** "Tại chỗ | Mang về" at the top of the order panel. */
export function ServiceModeSwitch({
  mode,
  onChange,
  locked,
  disabled = false,
  children,
}: ServiceModeSwitchProps) {
  const isDineIn = mode === "DINE_IN";
  const dineInDisabled = disabled || (locked && !isDineIn);
  const takeawayDisabled = disabled || (locked && isDineIn);

  return (
    <div className="flex items-center gap-2">
      <div
        role="group"
        aria-label="Hình thức phục vụ"
        className="grid flex-1 grid-cols-2 gap-1.5 rounded-xl border border-border bg-muted p-1"
      >
        <button
          type="button"
          aria-pressed={isDineIn}
          disabled={dineInDisabled}
          title={locked && !isDineIn ? LOCKED_TITLE : undefined}
          onClick={() => onChange("DINE_IN")}
          className={isDineIn ? ACTIVE : IDLE}
        >
          <Utensils className="h-3.5 w-3.5" />
          <span>Tại chỗ</span>
        </button>
        <button
          type="button"
          aria-pressed={!isDineIn}
          disabled={takeawayDisabled}
          title={locked && isDineIn ? LOCKED_TITLE : undefined}
          onClick={() => onChange("TAKEAWAY")}
          className={!isDineIn ? ACTIVE : IDLE}
        >
          <ShoppingBag className="h-3.5 w-3.5" />
          <span>Mang về</span>
        </button>
      </div>
      {children}
    </div>
  );
}
