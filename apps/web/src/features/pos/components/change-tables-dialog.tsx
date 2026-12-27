import { useState, type ReactElement } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { useRetryableRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { isConflictError } from "@/lib/unwrap";
import {
  toFloorTables,
  toggleSelection,
  useSetSessionTables,
  useStartDineInSession,
  useTablesOverview,
  type FloorTable,
} from "@/features/tables";

export interface ChangeTablesChoicesProps {
  tables: FloorTable[];
  /** This Session; its own occupancy is not "another party". */
  sessionId: string;
  currentIds: string[];
  selected: string[];
  onToggle: (id: string) => void;
}

/** Held Tables plus every available one; sharing a Table with another party is legal. */
export function ChangeTablesChoices({ tables, sessionId, currentIds, selected, onToggle }: ChangeTablesChoicesProps) {
  const choices = tables.filter((t) => currentIds.includes(t.id) || t.available);
  return (
    <div className="grid grid-cols-2 gap-2">
      {choices.map((t) => {
        const isOn = selected.includes(t.id);
        const others = t.occupants.filter((o) => o.sessionId !== sessionId);
        return (
          <button
            key={t.id}
            type="button"
            aria-pressed={isOn}
            onClick={() => onToggle(t.id)}
            className={`min-h-[48px] rounded-xl border px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring ${isOn ? "border-primary bg-primary-soft" : "border-border"}`}
          >
            <span className="block text-sm font-semibold">{t.name}</span>
            {others.length > 0 && (
              <span className="block font-mono text-2xs text-muted-foreground">
                {others.map((o) => `#${o.serviceNumber}`).join(" ")}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

export interface ChangeTablesDialogProps {
  isOpen: boolean;
  session: SalesServiceSessionResponse | null;
  onClose: () => void;
  onOpened: (sessionId: string) => void;
}

export function ChangeTablesDialog({ isOpen, session, onClose, onOpened }: ChangeTablesDialogProps): ReactElement | null {
  if (!isOpen) return null;
  return <ChangeTablesForm key={session?.id ?? "new"} session={session} onClose={onClose} onOpened={onOpened} />;
}

function ChangeTablesForm({
  session,
  onClose,
  onOpened,
}: {
  session: SalesServiceSessionResponse | null;
  onClose: () => void;
  onOpened: (sessionId: string) => void;
}) {
  const queryClient = useQueryClient();
  const overview = useTablesOverview();
  const { setTables, isPending: isSettingTables } = useSetSessionTables();
  const { startDineIn, isPending: isStartingDineIn } = useStartDineInSession();
  const isPending = isSettingTables || isStartingDineIn;
  const currentIds = (session?.tables ?? []).map((t) => t.id ?? "").filter(Boolean);
  const [selected, setSelected] = useState<string[]>(currentIds);
  const [error, setError] = useState<string | null>(null);
  // The form is keyed by the session (or "new"), so each opening holds its retryable id.
  const requestId = useRetryableRequestId();
  const hasTables = currentIds.length > 0;

  async function handleSave() {
    if (isPending || selected.length === 0) return;
    setError(null);
    try {
      if (session?.id) {
        await setTables(session.id, selected, requestId.idFor(session.id));
        onClose();
      } else {
        const sortedKey = [...selected].sort().join(",");
        const opened = await startDineIn(selected, requestId.idFor(sortedKey));
        if (opened.id) {
          onOpened(opened.id);
        }
        onClose();
      }
    } catch (err) {
      setError(messageForError(err));
      if (isConflictError(err)) {
        requestId.reset();
        void queryClient.invalidateQueries({ queryKey: getGetTablesOverviewQueryKey() });
      }
    }
  }

  return (
    <Modal
      labelledBy="change-tables-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs"
      panelClassName="flex w-full max-w-md flex-col gap-4 rounded-2xl border border-border bg-card p-6 shadow-xl"
    >
        <div className="flex items-start justify-between">
          <div>
            <h2 id="change-tables-title" className="text-base font-bold">
              {hasTables ? "Đổi bàn" : "Chọn bàn"}
            </h2>
            <p className="text-xs text-muted-foreground">Chọn các bàn khách đang ngồi. Cần ít nhất một bàn.</p>
          </div>
          <button type="button" aria-label="Đóng" onClick={onClose} disabled={isPending} className="flex h-12 w-12 min-h-[48px] min-w-[48px] items-center justify-center rounded-xl hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
            <X className="h-4 w-4" />
          </button>
        </div>
        <ChangeTablesChoices
          tables={toFloorTables(overview.data)}
          sessionId={session?.id ?? ""}
          currentIds={currentIds}
          selected={selected}
          onToggle={(id) => setSelected((ids) => toggleSelection(ids, id))}
        />
        {error && <p role="alert" className="text-xs font-semibold text-destructive">{error}</p>}
        <Button onClick={handleSave} disabled={isPending || selected.length === 0} className="h-12 min-h-[48px] rounded-xl font-bold">
          {isPending ? "Đang lưu..." : "Lưu"}
        </Button>
    </Modal>
  );
}
