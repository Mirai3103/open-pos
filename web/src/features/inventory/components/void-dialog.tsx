import { useRef, useState, type ReactElement } from "react";
import type { InventoryProductionResponse, InventoryReceiptResponse } from "@/api/generated/models";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { BTN_DANGER, BTN_SECONDARY, FormAlert, ModalShell } from "@/features/staff/components/toggle-enabled-dialog";
import { useInventoryCommands } from "../api/use-inventory";
import { requestIdFor, type PendingRequest } from "../lib/request-id";
import { checkNote, namesSetAfter, voidKeepsStockNotice, type StockItem } from "../lib/stock";

/** A receipt or production to void. at is its effective instant (spec §3.1). */
export interface VoidTarget {
  kind: "receipt" | "production";
  id: string;
  title: string;
  ingredientIds: string[];
  at: string;
}

export function receiptVoidTarget(r: InventoryReceiptResponse): VoidTarget {
  return {
    kind: "receipt",
    id: r.id ?? "",
    title: "Hủy phiếu nhập?",
    ingredientIds: (r.lines ?? []).map((l) => l.ingredient_id ?? ""),
    at: r.occurred_at ?? "",
  };
}

/** A production moves its prepared Ingredient and every raw input. */
export function productionVoidTarget(p: InventoryProductionResponse): VoidTarget {
  return {
    kind: "production",
    id: p.id ?? "",
    title: `Hủy mẻ ${p.ingredient_name ?? ""}?`,
    ingredientIds: [p.ingredient_id ?? "", ...(p.lines ?? []).map((l) => l.ingredient_id ?? "")],
    at: p.recorded_at ?? "",
  };
}

const MISSING_REASON = "Nhập lý do hủy.";

export interface VoidPanelProps {
  title: string;
  /** "Đã chốt tồn sau phiếu này; …", or null. */
  notice: string | null;
  reason: string;
  busy: boolean;
  error: string | null;
  onChange: (reason: string) => void;
  onConfirm: () => void;
  onClose: () => void;
}

export function VoidPanel({ title, notice, reason, busy, error, onChange, onConfirm, onClose }: VoidPanelProps): ReactElement {
  const check = checkNote(reason, MISSING_REASON);
  return (
    <ModalShell labelledBy="void-title">
      <div>
        <h2 id="void-title" className="text-base font-bold text-foreground">
          {title}
        </h2>
        <p className="mt-1 text-xs text-muted-foreground">Không xoá được: bản ghi được giữ lại, gạch ngang và không còn tính vào tồn kho.</p>
      </div>
      {notice && <p className="rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs font-semibold text-warning">{notice}</p>}
      <label className="block space-y-1">
        <span className="text-xs font-bold text-foreground">Lý do hủy</span>
        <input value={reason} onChange={(e) => onChange(e.target.value)} className={INPUT_CLASS} />
      </label>
      {!check.ok && reason.trim() !== "" && (
        <p role="alert" className="text-xs font-semibold text-destructive">
          {check.error}
        </p>
      )}
      <FormAlert message={error} />
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
          Không hủy
        </button>
        <button type="button" onClick={onConfirm} disabled={busy || !check.ok} className={BTN_DANGER}>
          {busy ? "Đang hủy…" : "Xác nhận hủy"}
        </button>
      </div>
    </ModalShell>
  );
}

/** Only Managers void (spec §11.4). */
export function VoidDialog({
  target,
  stockById,
  onClose,
  onDone,
}: {
  target: VoidTarget;
  stockById: ReadonlyMap<string, StockItem>;
  onClose: () => void;
  onDone: (message: string) => void;
}): ReactElement {
  const { voidReceipt, voidProduction } = useInventoryCommands();
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pending = useRef<PendingRequest | null>(null);
  const notice = voidKeepsStockNotice(namesSetAfter(target.ingredientIds, target.at, stockById));

  const confirm = async () => {
    const check = checkNote(reason, MISSING_REASON);
    if (!check.ok) {
      setError(check.error);
      return;
    }
    setBusy(true);
    setError(null);
    const send = target.kind === "receipt" ? voidReceipt : voidProduction;
    const voidReason = check.value ?? "";
    pending.current = requestIdFor(pending.current, { id: target.id, reason: voidReason });
    const result = await send(target.id, voidReason, pending.current.id);
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    pending.current = null;
    onDone(target.kind === "receipt" ? "Đã hủy phiếu nhập" : "Đã hủy mẻ nấu");
    onClose();
  };

  return (
    <VoidPanel
      title={target.title}
      notice={notice}
      reason={reason}
      busy={busy}
      error={error}
      onChange={setReason}
      onConfirm={() => void confirm()}
      onClose={onClose}
    />
  );
}
