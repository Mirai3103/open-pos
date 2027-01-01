import { useEffect, useState, type ReactElement } from "react";
import { Check, ChevronDown, Copy } from "lucide-react";
import type { AuditAuditEventResponse } from "@/api/generated/models";
import { cn } from "@/lib/utils";
import { auditEventLabel } from "../lib/audit-labels";
import { detailEntries, formatAuditTimestamp, type DetailEntry } from "../lib/audit-details";

export interface AuditEventRowProps {
  event: AuditAuditEventResponse;
  expanded: boolean;
  onToggle: (id: string) => void;
}

/** Copies a whole id the row shows shortened; the icon confirms for a moment. */
function CopyIdButton({ value }: { value: string }): ReactElement {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 1500);
    return () => clearTimeout(timer);
  }, [copied]);

  return (
    <button
      type="button"
      aria-label={copied ? "Đã sao chép mã" : `Sao chép mã ${value}`}
      title={value}
      onClick={() => {
        void navigator.clipboard?.writeText(value).then(() => setCopied(true));
      }}
      className="inline-flex h-11 w-11 min-h-[44px] min-w-[44px] shrink-0 items-center justify-center rounded-lg text-muted-foreground transition hover:bg-muted hover:text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {copied ? <Check aria-hidden="true" className="h-3.5 w-3.5" /> : <Copy aria-hidden="true" className="h-3.5 w-3.5" />}
    </button>
  );
}

function DetailList({ entries }: { entries: readonly DetailEntry[] }): ReactElement {
  return (
    <dl className="space-y-1">
      {entries.map((entry) => (
        <div key={entry.key} className="flex gap-2">
          <dt className="w-40 shrink-0 text-xs text-muted-foreground">{entry.label}</dt>
          {typeof entry.value === "string" ? (
            <dd className="flex min-w-0 flex-1 items-center gap-1 break-words text-xs text-foreground">
              {entry.fullValue ? (
                <>
                  <span className="font-mono" title={entry.fullValue}>
                    {entry.value}
                  </span>
                  <CopyIdButton value={entry.fullValue} />
                </>
              ) : (
                entry.value
              )}
            </dd>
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

/** A reset made on the host PC has no Staff Identity behind it (ADR-085). */
function actorName(event: AuditAuditEventResponse): string {
  const name = event.actor?.display_name?.trim();
  if (name) return name;
  const details = event.details as { source?: unknown } | undefined;
  return !event.actor && details?.source === "launcher" ? "Launcher trên máy chủ" : "Không rõ";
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
        className="flex min-h-[48px] w-full items-center gap-3 px-4 py-3 text-left text-sm transition hover:bg-muted active:scale-[0.995]"
      >
        <span className="w-40 shrink-0 font-mono text-xs tabular-nums text-muted-foreground">
          {formatAuditTimestamp(event.occurred_at)}
        </span>
        <span className="w-36 shrink-0 truncate text-xs text-muted-foreground">
          {actorName(event)}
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
