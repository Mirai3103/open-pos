import { useCallback, useState, type ReactElement } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Button } from "@/components/ui/button";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playTapChirp } from "@/lib/sound";
import { useSessionStore } from "@/stores/use-session-store";
import { useAvailabilityMenu, useSetAvailability } from "../api/use-availability";
import { AvailabilityBoard } from "./availability-board";
import type { CatalogDeepLinkTarget } from "./availability-item-card";
import { RestoreAvailabilityDialog } from "./restore-availability-dialog";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import {
  EMPTY_FILTER,
  TOPPINGS_SCOPE,
  toAvailabilityView,
  type AvailabilityFilter,
  type AvailabilityKind,
} from "../lib/availability";
import { RESTORE_SUCCESS_MESSAGE, toggleSuccessMessage } from "../lib/stock-messages";

export interface AvailabilityViewProps {
  initialFilter?: AvailabilityFilter;
}

export function AvailabilityView({ initialFilter }: AvailabilityViewProps = {}): ReactElement {
  const menu = useAvailabilityMenu();
  const { setAvailability } = useSetAvailability();
  const navigate = useNavigate();
  const canAdministerCatalog = useSessionStore((s) => s.capabilities.includes("catalog.administer_structure"));
  const [filter, setFilter] = useState<AvailabilityFilter>(() => initialFilter ?? EMPTY_FILTER);
  const [toast, setToast] = useState<StockToastMessage | null>(null);
  const [restoreOpen, setRestoreOpen] = useState(false);
  const dismissToast = useCallback(() => setToast(null), []);
  const handleInspectGroupOptions = useCallback(
    (groupName: string) => setFilter({ scope: TOPPINGS_SCOPE, query: groupName, onlyUnavailable: true }),
    [],
  );
  const handleOpenCatalog = useCallback(
    (target: CatalogDeepLinkTarget) => void navigate({ to: "/manage/catalog", search: target }),
    [navigate],
  );

  if (menu.isPending) {
    return (
      <div className="space-y-5">
        <div className="grid grid-cols-1 gap-3.5 @min-[40rem]/manage:grid-cols-2 @7xl/manage:grid-cols-4">
          {Array.from({ length: 4 }, (_, i) => (
            <div key={i} className="h-[114px] animate-pulse rounded-2xl bg-muted" />
          ))}
        </div>
        <div className="h-[150px] animate-pulse rounded-2xl bg-muted" />
        <div className="grid grid-cols-1 gap-3.5 @3xl/manage:grid-cols-2 @min-[96rem]/manage:grid-cols-3 @min-[108rem]/manage:grid-cols-4 @min-[136rem]/manage:grid-cols-5">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="h-[138px] animate-pulse rounded-2xl bg-muted" />
          ))}
        </div>
      </div>
    );
  }

  if (menu.isError && !menu.data) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-2xl border border-border bg-card p-12 text-center">
        <p role="alert" className="text-sm font-semibold text-destructive">{messageForError(menu.error)}</p>
        <Button onClick={() => void menu.refetch()} className="h-12 min-h-[48px] rounded-xl px-6">Thử lại</Button>
      </div>
    );
  }

  const view = toAvailabilityView(menu.data);

  const handleToggle = (kind: AvailabilityKind, id: string, next: boolean, name: string) => {
    playTapChirp();
    setToast(null);
    setAvailability(kind, id, next)
      .then(() => setToast({ text: toggleSuccessMessage(name, next), tone: "success" }))
      .catch((err: unknown) => {
        playErrorBuzz();
        setToast({ text: messageForError(err), tone: "error" });
      });
  };

  return (
    <>
      <AvailabilityBoard
        view={view}
        filter={filter}
        onFilterChange={setFilter}
        onToggle={handleToggle}
        onRestore={() => setRestoreOpen(true)}
        canAdministerCatalog={canAdministerCatalog}
        onInspectGroupOptions={handleInspectGroupOptions}
        onOpenCatalog={canAdministerCatalog ? handleOpenCatalog : undefined}
      />
      <RestoreAvailabilityDialog
        open={restoreOpen}
        refs={view.unavailableRefs}
        onClose={() => setRestoreOpen(false)}
        onRestored={() => setToast({ text: RESTORE_SUCCESS_MESSAGE, tone: "success" })}
      />
      <StockToast toast={toast} onDismiss={dismissToast} />
    </>
  );
}
