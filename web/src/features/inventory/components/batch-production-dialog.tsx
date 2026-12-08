import { useCallback, useRef, useState, type ReactElement } from "react";
import { CookingPot, Minus, Plus } from "lucide-react";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import { BTN_PRIMARY, BTN_SECONDARY, FormAlert, ModalShell } from "@/features/staff/components/toggle-enabled-dialog";
import { useFeatureEnabled } from "@/features/store-features/api/use-store-features";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";
import { cn } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { useBatchOptions, useInventoryCommands } from "../api/use-inventory";
import { MAX_BATCHES, MIN_BATCHES, batchPreview, batchSavedMessage, stepBatches, type BatchOptionItem } from "../lib/batch-production";
import { inventoryErrorMessage } from "../lib/errors";
import { requestIdFor, type PendingRequest } from "../lib/request-id";
import { formatQty } from "../lib/units";

const STEP_BUTTON =
  "flex h-12 w-12 min-w-[48px] items-center justify-center rounded-xl border border-border bg-card text-foreground hover:bg-muted disabled:opacity-50";

export interface BatchProductionPanelProps {
  options: BatchOptionItem[];
  loading: boolean;
  selectedId: string | null;
  batches: number;
  busy: boolean;
  error: string | null;
  onSelect: (id: string) => void;
  onStep: (direction: 1 | -1) => void;
  onConfirm: () => void;
  onClose: () => void;
}

/** Nấu mẻ (spec §7.2). Quantities only: a Barista never sees a cost. */
export function BatchProductionPanel({ options, loading, selectedId, batches, busy, error, onSelect, onStep, onConfirm, onClose }: BatchProductionPanelProps): ReactElement {
  const selected = options.find((o) => o.id === selectedId);
  const preview = selected ? batchPreview(selected, batches) : null;
  return (
    <ModalShell labelledBy="batch-title">
      <h2 id="batch-title" className="text-base font-bold text-foreground">
        Nấu mẻ
      </h2>
      {loading ? (
        <p className="text-sm text-muted-foreground">Đang tải…</p>
      ) : options.length === 0 ? (
        // A failed load also leaves the list empty; the alert below says why instead.
        !error && <p className="text-sm text-muted-foreground">Chưa có bán thành phẩm nào có công thức mẻ. Nhờ quản lý thêm công thức ở mục Nguyên liệu.</p>
      ) : (
        <div className="grid grid-cols-2 gap-2">
          {options.map((o) => (
            <button
              key={o.id}
              type="button"
              aria-pressed={o.id === selectedId}
              onClick={() => onSelect(o.id)}
              className={cn(
                "min-h-[64px] rounded-xl border px-3 text-sm font-bold transition active:scale-[0.98]",
                o.id === selectedId ? "border-primary bg-primary-soft text-foreground ring-2 ring-primary/20" : "border-border bg-card text-foreground hover:bg-muted",
              )}
            >
              {o.name}
            </button>
          ))}
        </div>
      )}

      {preview && (
        <dl className="grid grid-cols-[auto_1fr] items-center gap-x-3 gap-y-2 text-sm">
          <dt className="font-semibold text-muted-foreground">Số mẻ:</dt>
          <dd className="flex items-center gap-3">
            <button type="button" aria-label="Bớt nửa mẻ" disabled={busy || batches <= MIN_BATCHES} onClick={() => onStep(-1)} className={STEP_BUTTON}>
              <Minus className="h-4 w-4" />
            </button>
            <span className="min-w-12 text-center font-mono text-lg font-bold text-foreground">{formatQty(batches)}</span>
            <button type="button" aria-label="Thêm nửa mẻ" disabled={busy || batches >= MAX_BATCHES} onClick={() => onStep(1)} className={STEP_BUTTON}>
              <Plus className="h-4 w-4" />
            </button>
          </dd>
          <dt className="font-semibold text-muted-foreground">Được:</dt>
          <dd className="font-semibold text-foreground">{preview.yieldLabel}</dd>
          {preview.inputsLabel && (
            <>
              <dt className="font-semibold text-muted-foreground">Dùng:</dt>
              <dd className="text-foreground">{preview.inputsLabel}</dd>
            </>
          )}
          <dt className="font-semibold text-muted-foreground">Tồn hiện tại:</dt>
          <dd className="font-mono text-foreground">{preview.stockLabel}</dd>
        </dl>
      )}

      <FormAlert message={error} />
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
          Hủy
        </button>
        <button type="button" onClick={onConfirm} disabled={busy || !selected} className={BTN_PRIMARY}>
          {busy ? "Đang ghi…" : "Xác nhận"}
        </button>
      </div>
    </ModalShell>
  );
}

export function BatchProductionDialog({ onClose, onSaved }: { onClose: () => void; onSaved: (message: string) => void }): ReactElement {
  const { options, isPending, error: loadError } = useBatchOptions(true);
  const { recordProduction } = useInventoryCommands();
  const [chosenId, setChosenId] = useState<string | null>(null);
  const [batches, setBatches] = useState(1);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pending = useRef<PendingRequest | null>(null);
  // With a single option there is nothing to choose.
  const selectedId = chosenId ?? (options.length === 1 ? options[0].id : null);
  const selected = options.find((o) => o.id === selectedId);

  const confirm = async () => {
    if (!selected) return;
    setBusy(true);
    setError(null);
    pending.current = requestIdFor(pending.current, { ingredientId: selected.id, batches });
    const result = await recordProduction(selected.id, batches, pending.current.id);
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    pending.current = null;
    onSaved(batchSavedMessage(selected.name, batches));
    onClose();
  };

  return (
    <BatchProductionPanel
      options={options}
      loading={isPending && !loadError}
      selectedId={selectedId}
      batches={batches}
      busy={busy}
      error={loadError ? inventoryErrorMessage(loadError) : error}
      onSelect={setChosenId}
      onStep={(direction) => setBatches((b) => stepBatches(b, direction))}
      onConfirm={() => void confirm()}
      onClose={onClose}
    />
  );
}

/**
 * The KDS header button (spec §7.2): shown while the inventory Store Feature
 * is on and the session holds inventory.record_batches. The /kds route passes
 * it into KdsView, so the Core KDS never imports the extension.
 */
export function BatchProductionButton(): ReactElement | null {
  const featureOn = useFeatureEnabled(INVENTORY_FEATURE);
  const allowed = useSessionStore((s) => s.state === "authenticated" && s.capabilities.includes("inventory.record_batches"));
  const [openKey, setOpenKey] = useState<number | null>(null);
  const [toast, setToast] = useState<StockToastMessage | null>(null);
  const dismissToast = useCallback(() => setToast(null), []);
  if (!featureOn || !allowed) return null;
  return (
    <>
      <button
        type="button"
        onClick={() => setOpenKey(Date.now())}
        className="flex h-12 min-h-[48px] shrink-0 items-center gap-2 whitespace-nowrap rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground shadow-2xs hover:bg-muted"
      >
        <CookingPot className="h-4 w-4" />
        Nấu mẻ
      </button>
      {openKey !== null && (
        <BatchProductionDialog key={openKey} onClose={() => setOpenKey(null)} onSaved={(text) => setToast({ text, tone: "success" })} />
      )}
      <StockToast toast={toast} onDismiss={dismissToast} />
    </>
  );
}
