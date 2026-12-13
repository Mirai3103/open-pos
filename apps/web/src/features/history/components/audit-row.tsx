import type { ReactElement } from "react";
import { ChevronDown } from "lucide-react";
import type { AuditAuditEventResponse } from "@/api/generated/models";
import { cn } from "@/lib/utils";
import { auditEventLabel } from "../lib/audit-labels";
import { detailEntries, formatAuditTimestamp, type DetailEntry } from "../lib/audit-details";

export interface AuditEventRowProps {
  event: AuditAuditEventResponse;
  expanded: boolean;
  onToggle: (id: string) => void;
}

function DetailList({ entries }: { entries: readonly DetailEntry[] }): ReactElement {
  return (
    <dl className="space-y-1">
      {entries.map((entry) => (
        <div key={entry.key} className="flex gap-2">
          <dt className="w-40 shrink-0 text-xs text-muted-foreground">{entry.label}</dt>
          {typeof entry.value === "string" ? (
            <dd className="min-w-0 flex-1 break-words text-xs text-foreground">{entry.value}</dd>
          ) : (
            <dd className="min-w-0 flex-1">
              <DetailList entries={entry.value} />
            </dd>
          )}
        </div>
      ))}
    </dl>
  );
}

/** One Audit Event: local time, actor, Vietnamese label, linked bill number; expands to `details`. */
export function AuditEventRow({ event, expanded, onToggle }: AuditEventRowProps): ReactElement {
  const entries = expanded ? detailEntries(event.details) : [];

  return (
    <div className={cn("overflow-hidden rounded-xl border border-border bg-card", expanded && "bg-muted/20")}>
      <button
        type="button"
        aria-expanded={expanded}
        onClick={() => {
          if (event.id) onToggle(event.id);
        }}
        className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition hover:bg-muted active:scale-[0.995]"
      >
        <span className="w-40 shrink-0 font-mono text-xs tabular-nums text-muted-foreground">
          {formatAuditTimestamp(event.occurred_at)}
        </span>
        <span className="w-24 shrink-0 truncate text-xs text-muted-foreground">
          {event.actor?.display_name?.trim() || "Không rõ"}
        </span>
        <span className="min-w-0 flex-1 truncate font-semibold text-foreground">
          {auditEventLabel(event.event_type ?? "")}
        </span>
        {event.service_number && (
          <span className="shrink-0 font-mono text-xs font-bold text-foreground">{event.service_number}</span>
        )}
        <ChevronDown
          aria-hidden="true"
          className={cn("h-4 w-4 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-180")}
        />
      </button>
      {expanded && (
        <div className="border-t border-border px-4 py-3">
          {entries.length > 0 ? (
            <DetailList entries={entries} />
          ) : (
            <p className="text-xs text-muted-foreground">Không có chi tiết</p>
          )}
        </div>
      )}
    </div>
  );
}
