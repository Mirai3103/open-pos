import * as React from "react";
import { useHotkeys } from "react-hotkeys-hook";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { mergeConfirmLine, toMergeCandidate, type MergeCandidate } from "../lib/session-actions";

export interface MergeSessionDialogProps {
  /** The Session being absorbed. Null keeps the dialog closed. */
  session: SalesServiceSessionResponse | null;
  candidates: MergeCandidate[];
  isPending: boolean;
  onMerge: (intoSessionId: string) => void;
  onClose: () => void;
  /** Starts with this candidate picked; lets a static render show the confirm step. */
  initialSelectedId?: string;
}

/**
 * Gộp bàn: which other served table this party joins, then the guard sentence
 * before anything runs. It only collects the choice; the caller runs the
 * merge and decides whether the server accepts it.
 */
export function MergeSessionDialog({ session, onClose, isPending, ...rest }: MergeSessionDialogProps) {
  useHotkeys(
    "escape",
    (event) => {
      event.preventDefault();
      if (!isPending) onClose();
    },
    { enabled: session !== null, enableOnFormTags: true },
  );

  if (!session) return null;
  // The form mounts per opening, so a reopened dialog starts with nothing picked.
  return <MergeSessionForm session={session} isPending={isPending} onClose={onClose} {...rest} />;
}

function MergeSessionForm({
  session,
  candidates,
  isPending,
  onMerge,
  onClose,
  initialSelectedId,
}: Omit<MergeSessionDialogProps, "session"> & { session: SalesServiceSessionResponse }) {
  const [selectedId, setSelectedId] = React.useState<string | null>(initialSelectedId ?? null);
  const from = toMergeCandidate(session);
  // The list is polled: a table that stopped being a candidate cannot stay picked.
  const into = candidates.find((candidate) => candidate.sessionId === selectedId) ?? null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs animate-in fade-in duration-150">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="merge-session-title"
        className="flex w-full max-w-md flex-col gap-4 rounded-2xl border border-border bg-card p-6 shadow-xl"
      >
        <h2 id="merge-session-title" className="text-base font-bold text-foreground">
          {`Gộp ${from.tableLabel} vào bàn nào?`}
        </h2>

        {candidates.length === 0 ? (
          <p className="rounded-xl bg-muted px-3 py-3 text-sm text-muted-foreground">
            Không có bàn nào khác đang phục vụ
          </p>
        ) : (
          <div className="grid max-h-64 grid-cols-1 gap-2 overflow-y-auto">
            {candidates.map((candidate) => {
              const isOn = candidate.sessionId === into?.sessionId;
              return (
                <button
                  key={candidate.sessionId}
                  type="button"
                  aria-pressed={isOn}
                  disabled={isPending}
                  onClick={() => setSelectedId(candidate.sessionId)}
                  className={`min-h-[48px] rounded-xl border px-3 py-2 text-left text-sm font-semibold disabled:opacity-50 disabled:cursor-not-allowed ${
                    isOn ? "border-primary bg-primary-soft" : "border-border hover:bg-muted"
                  }`}
                >
                  {`${candidate.tableLabel} · ${candidate.rounds} đợt · ${formatVND(candidate.openTotalVnd)}`}
                </button>
              );
            })}
          </div>
        )}

        {into && <p className="text-sm font-semibold text-foreground">{mergeConfirmLine(from, into)}</p>}

        <div className="grid grid-cols-2 gap-2.5">
          <button
            type="button"
            autoFocus
            onClick={onClose}
            disabled={isPending}
            className="min-h-[48px] h-12 rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            Hủy
          </button>
          {into && (
            <button
              type="button"
              onClick={() => onMerge(into.sessionId)}
              disabled={isPending}
              className="min-h-[48px] h-12 rounded-xl bg-primary text-sm font-bold text-primary-foreground hover:bg-primary/90 disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
            >
              {isPending ? "Đang xử lý..." : "Xác nhận gộp"}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
