import * as React from "react";
import { ChevronDown, Lock, LogOut } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useLock, useSignOut } from "@/features/auth/api/use-auth";
import { useSessionStore } from "@/stores/use-session-store";
import { playTapChirp } from "@/lib/sound";
import { cn } from "@/lib/utils";
import { initialsOf } from "./header-controls";

const WORKSPACE_LABELS: Record<string, string> = {
  cashier: "Quầy thu ngân",
  preparation: "Khu pha chế",
  manager: "Quản lý",
};

const ROW =
  "flex min-h-[48px] w-full items-center gap-3 rounded-xl px-3 text-sm font-semibold text-foreground hover:bg-muted disabled:opacity-50 outline-none focus-visible:ring-2 focus-visible:ring-ring";

/**
 * Who is signed in, with Khóa màn hình and Đăng xuất behind it. `expanded` is
 * the full-width form that always shows the name; the default hides it below 2xl.
 */
export function UserMenu({ expanded = false }: { expanded?: boolean }) {
  const displayName = useSessionStore((s) => s.displayName);
  const workspace = useSessionStore((s) => s.workspace);
  const lock = useLock();
  const signOut = useSignOut();
  const [open, setOpen] = React.useState(false);
  const name = displayName ?? "—";
  const workspaceLabel = workspace ? WORKSPACE_LABELS[workspace] : "Chưa chọn khu vực";

  // Close first: the popover would otherwise sit above the lock overlay.
  const run = (action: () => void) => {
    playTapChirp();
    setOpen(false);
    action();
  };

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        title={name}
        className={cn(
          "flex h-12 shrink-0 items-center gap-2 rounded-xl border border-border bg-card px-2 hover:bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring",
          expanded && "w-full",
        )}
      >
        <span className={expanded ? "order-2 min-w-0 flex-1 text-left" : "sr-only 2xl:not-sr-only 2xl:text-right"}>
          <span className="block truncate text-sm font-semibold leading-tight text-foreground">{name}</span>
          <span className="block text-2xs text-muted-foreground">{workspaceLabel}</span>
        </span>
        <span aria-hidden="true" className={cn("flex size-8 shrink-0 items-center justify-center rounded-lg bg-muted text-xs font-bold text-foreground", expanded && "order-1")}>
          {initialsOf(displayName)}
        </span>
        <ChevronDown aria-hidden="true" className={cn("size-4 shrink-0 text-muted-foreground", expanded && "order-3")} />
      </PopoverTrigger>
      <PopoverContent align={expanded ? "start" : "end"} className="w-60 gap-1 p-2">
        <div className="border-b border-border px-3 pb-2 pt-1">
          <p className="truncate text-sm font-semibold">{name}</p>
          <p className="text-2xs text-muted-foreground">{workspaceLabel}</p>
        </div>
        <button type="button" className={ROW} disabled={lock.isPending} onClick={() => run(() => lock.mutate())}>
          <Lock className="size-5" />
          Khóa màn hình
        </button>
        <button type="button" className={ROW} disabled={signOut.isPending} onClick={() => run(() => signOut.mutate())}>
          <LogOut className="size-5" />
          Đăng xuất
        </button>
      </PopoverContent>
    </Popover>
  );
}
