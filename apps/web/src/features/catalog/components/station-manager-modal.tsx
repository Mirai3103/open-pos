// apps/web/src/features/catalog/components/station-manager-modal.tsx
import { useMemo, useState, type ReactElement } from "react";
import { Check, Flame, Pencil, Plus, Trash2, X } from "lucide-react";
import { Modal } from "@/components/ui/modal";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import {
  useActiveStations,
  useCreateStation,
  useRetireStation,
  useUpdateStation,
  type PreparationStation,
} from "../api/use-stations";
import { RETIRE_REASONS, type CatCategory, type RetireReason, type Retirement } from "../lib/catalog-model";
import {
  countAssignedCategories,
  MAX_STATION_NAME,
  nextStationDisplayOrder,
  retireStationWarning,
  validateStationDraft,
  type StationDraft,
} from "../lib/stations";
import { hasErrors, type FieldErrors } from "../lib/validation";
import { Chip, Field, INPUT_CLASS, readNumber } from "./form-bits";
import { NOTE_REQUIRED } from "./retire-dialog";

const STATION_RETIRE_REASON_LABELS: Record<RetireReason, string> = {
  NO_LONGER_OFFERED: "Không còn sử dụng",
  MENU_RESTRUCTURE: "Sắp xếp lại quầy / thực đơn",
  OTHER: "Khác",
};

const INITIAL_RETIREMENT: Retirement = { reason: "NO_LONGER_OFFERED", note: "" };

export interface RetireStationPanelProps {
  station: PreparationStation;
  assignedCount: number;
  value: Retirement;
  error: string | null;
  busy: boolean;
  onChange: (value: Retirement) => void;
  onConfirm: () => void;
  onClose: () => void;
}

export function RetireStationPanel({
  station,
  assignedCount,
  value,
  error,
  busy,
  onChange,
  onConfirm,
  onClose,
}: RetireStationPanelProps): ReactElement {
  return (
    <Modal
      labelledBy="retire-station-title"
      onClose={onClose}
      dismissible={!busy}
      overlayClassName="fixed inset-0 z-[60] flex items-center justify-center bg-scrim/40 p-4 backdrop-blur-xs"
      panelClassName="flex w-full max-w-md flex-col gap-4 rounded-2xl border border-border bg-card p-5 shadow-modal animate-in fade-in zoom-in-95"
    >
      <div className="flex items-start gap-3">
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft text-destructive">
          <Trash2 className="h-5 w-5" />
        </div>
        <div>
          <h2 id="retire-station-title" className="text-base font-bold text-foreground">
            Ngừng sử dụng “{station.name}”
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">{retireStationWarning(assignedCount)}</p>
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        {RETIRE_REASONS.map((reason) => (
          <Chip key={reason} active={value.reason === reason} onClick={() => onChange({ ...value, reason })}>
            {STATION_RETIRE_REASON_LABELS[reason]}
          </Chip>
        ))}
      </div>
      <textarea
        aria-label="Ghi chú"
        rows={2}
        value={value.note}
        placeholder="Ghi chú (bắt buộc khi chọn Khác)"
        onChange={(e) => onChange({ ...value, note: e.target.value })}
        className="min-h-[72px] w-full resize-none rounded-xl border border-input bg-card p-3 text-xs text-foreground outline-none transition focus:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      />
      {error && (
        <p role="alert" className="rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-semibold text-destructive">
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <button
          type="button"
          onClick={onClose}
          disabled={busy}
          className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-5 text-xs font-bold text-foreground hover:bg-muted sm:text-sm"
        >
          Hủy bỏ
        </button>
        <button
          type="button"
          onClick={onConfirm}
          disabled={busy}
          className="h-12 min-h-[48px] rounded-xl bg-destructive px-6 text-xs font-bold text-destructive-foreground hover:bg-destructive/90 disabled:opacity-60 sm:text-sm"
        >
          {busy ? "Đang xử lý…" : "Ngừng sử dụng"}
        </button>
      </div>
    </Modal>
  );
}

export interface StationManagerPanelProps {
  stations: readonly PreparationStation[];
  assignedCounts: ReadonlyMap<string, number>;
  isPending: boolean;
  loadError: string | null;
  busy: boolean;
  actionError: string | null;
  createDraft: StationDraft;
  createErrors: FieldErrors;
  editingId: string | null;
  editDraft: StationDraft;
  editErrors: FieldErrors;
  onCreateDraftChange: (next: StationDraft) => void;
  onCreateSubmit: () => void;
  onStartEdit: (station: PreparationStation) => void;
  onEditDraftChange: (next: StationDraft) => void;
  onEditSubmit: () => void;
  onEditCancel: () => void;
  onStartRetire: (station: PreparationStation) => void;
  onRetry: () => void;
  onClose: () => void;
}

export function StationManagerPanel(p: StationManagerPanelProps): ReactElement {
  return (
    <Modal
      labelledBy="station-manager-title"
      onClose={p.onClose}
      dismissible={!p.busy}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center overflow-y-auto bg-scrim/40 p-3 backdrop-blur-xs sm:p-4"
      panelClassName="flex max-h-[92vh] w-full max-w-xl flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-modal animate-in fade-in zoom-in-95"
    >
      <div className="flex items-start justify-between gap-3 border-b border-border p-4 sm:p-5">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-primary/30 bg-primary-soft text-primary shadow-2xs">
            <Flame className="h-5 w-5" />
          </div>
          <div>
            <h2 id="station-manager-title" className="text-base leading-tight font-bold text-foreground sm:text-lg">
              Quản lý Quầy pha chế / Bếp
            </h2>
            <p className="mt-0.5 text-xs text-muted-foreground">
              Tạo và sắp xếp các quầy chế biến để lọc Bếp KDS và tách phiếu bếp theo từng khu vực.
            </p>
          </div>
        </div>
        <button
          type="button"
          aria-label="Đóng"
          onClick={p.onClose}
          disabled={p.busy}
          className="flex h-12 min-h-[48px] w-12 min-w-[48px] shrink-0 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground"
        >
          <X className="h-5 w-5" />
        </button>
      </div>

      <div className="flex-1 space-y-5 overflow-y-auto p-4 sm:p-5">
        {p.actionError && (
          <p role="alert" className="rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2.5 text-xs font-semibold text-destructive">
            {p.actionError}
          </p>
        )}

        <div className="space-y-2.5">
          <div className="flex items-center justify-between">
            <p className="text-xs font-bold text-foreground">Danh sách quầy đang hoạt động</p>
            <span className="font-mono text-2xs font-semibold text-muted-foreground">{p.stations.length} quầy</span>
          </div>

          {p.isPending ? (
            <div className="space-y-2">
              <div className="h-16 animate-pulse rounded-xl bg-muted" />
              <div className="h-16 animate-pulse rounded-xl bg-muted" />
            </div>
          ) : p.loadError ? (
            <div className="flex flex-col items-center gap-2.5 rounded-xl border border-destructive/30 bg-destructive-soft/50 p-4 text-center">
              <p role="alert" className="text-xs font-semibold text-destructive">
                {p.loadError}
              </p>
              <button
                type="button"
                onClick={p.onRetry}
                className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground hover:bg-muted"
              >
                Thử lại
              </button>
            </div>
          ) : p.stations.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border bg-muted/30 p-4 text-center text-xs text-muted-foreground">
              Chưa có quầy pha chế nào. Tạo quầy mới bên dưới để phân bổ danh mục món.
            </div>
          ) : (
            <div className="space-y-2">
              {p.stations.map((s) => {
                const count = p.assignedCounts.get(s.id) ?? 0;
                const isEditing = p.editingId === s.id;
                if (isEditing) {
                  return (
                    <form
                      key={s.id}
                      noValidate
                      onSubmit={(e) => {
                        e.preventDefault();
                        p.onEditSubmit();
                      }}
                      className="space-y-2.5 rounded-xl border border-primary/50 bg-primary-soft/20 p-3"
                    >
                      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-[1fr_110px]">
                        <Field label="Tên quầy" htmlFor={`station-edit-name-${s.id}`} required error={p.editErrors.name}>
                          <input
                            id={`station-edit-name-${s.id}`}
                            className={INPUT_CLASS}
                            value={p.editDraft.name}
                            maxLength={MAX_STATION_NAME}
                            disabled={p.busy}
                            onChange={(e) => p.onEditDraftChange({ ...p.editDraft, name: e.target.value })}
                          />
                        </Field>
                        <Field label="Thứ tự" htmlFor={`station-edit-order-${s.id}`} error={p.editErrors.displayOrder}>
                          <input
                            id={`station-edit-order-${s.id}`}
                            type="number"
                            min={0}
                            max={9999}
                            className={`${INPUT_CLASS} font-mono`}
                            value={p.editDraft.displayOrder}
                            disabled={p.busy}
                            onChange={(e) => p.onEditDraftChange({ ...p.editDraft, displayOrder: readNumber(e.target.value) })}
                          />
                        </Field>
                      </div>
                      <div className="flex justify-end gap-2">
                        <button
                          type="button"
                          onClick={p.onEditCancel}
                          disabled={p.busy}
                          className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground hover:bg-muted"
                        >
                          Hủy
                        </button>
                        <button
                          type="submit"
                          disabled={p.busy}
                          className="flex h-12 min-h-[48px] items-center gap-1.5 rounded-xl bg-primary px-4 text-xs font-bold text-primary-foreground hover:bg-primary-hover disabled:opacity-60"
                        >
                          <Check className="h-3.5 w-3.5" />
                          Lưu
                        </button>
                      </div>
                    </form>
                  );
                }

                return (
                  <div
                    key={s.id}
                    className="flex items-center justify-between gap-3 rounded-xl border border-border bg-card px-3.5 py-2.5"
                  >
                    <div className="min-w-0">
                      <p className="truncate text-sm font-bold text-foreground">{s.name}</p>
                      <p className="text-2xs text-muted-foreground">
                        Thứ tự <span className="font-mono font-semibold">{s.displayOrder}</span> ·{" "}
                        {count > 0 ? `${count} danh mục` : "Chưa gắn danh mục"}
                      </p>
                    </div>
                    <div className="flex shrink-0 gap-1.5">
                      <button
                        type="button"
                        aria-label={`Sửa ${s.name}`}
                        disabled={p.busy}
                        onClick={() => p.onStartEdit(s)}
                        className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-border text-muted-foreground transition hover:bg-muted hover:text-foreground disabled:opacity-50"
                      >
                        <Pencil className="h-4 w-4" />
                      </button>
                      <button
                        type="button"
                        aria-label={`Ngừng sử dụng ${s.name}`}
                        disabled={p.busy}
                        onClick={() => p.onStartRetire(s)}
                        className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft/60 text-destructive transition hover:border-destructive/60 hover:bg-destructive-soft disabled:opacity-50"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            p.onCreateSubmit();
          }}
          className="space-y-3 rounded-xl border border-border bg-muted/30 p-3.5"
        >
          <p className="text-xs font-bold text-foreground">Thêm quầy mới</p>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-[1fr_110px]">
            <Field label="Tên quầy" htmlFor="station-create-name" required error={p.createErrors.name}>
              <input
                id="station-create-name"
                className={INPUT_CLASS}
                value={p.createDraft.name}
                maxLength={MAX_STATION_NAME}
                placeholder="Ví dụ: Quầy Cà phê, Bếp nóng..."
                disabled={p.busy}
                onChange={(e) => p.onCreateDraftChange({ ...p.createDraft, name: e.target.value })}
              />
            </Field>
            <Field label="Thứ tự" htmlFor="station-create-order" error={p.createErrors.displayOrder}>
              <input
                id="station-create-order"
                type="number"
                min={0}
                max={9999}
                className={`${INPUT_CLASS} font-mono`}
                value={p.createDraft.displayOrder}
                disabled={p.busy}
                onChange={(e) => p.onCreateDraftChange({ ...p.createDraft, displayOrder: readNumber(e.target.value) })}
              />
            </Field>
          </div>
          <div className="flex justify-end">
            <button
              type="submit"
              disabled={p.busy}
              className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] disabled:opacity-60 sm:text-sm"
            >
              <Plus className="h-4 w-4" />
              Thêm quầy
            </button>
          </div>
        </form>
      </div>

      <div className="flex justify-end border-t border-border bg-muted/60 p-4">
        <button
          type="button"
          onClick={p.onClose}
          disabled={p.busy}
          className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-5 text-xs font-bold text-foreground transition hover:bg-muted active:scale-[0.98] sm:text-sm"
        >
          Đóng
        </button>
      </div>
    </Modal>
  );
}

export interface StationManagerModalProps {
  categories: readonly CatCategory[];
  onClose: () => void;
  onChanged?: (message: string) => void;
}

export function StationManagerModal({ categories, onClose, onChanged }: StationManagerModalProps): ReactElement {
  const { stations, isPending, error, refetch } = useActiveStations();
  const { createStation, isPending: creating } = useCreateStation();
  const { updateStation, isPending: updating } = useUpdateStation();
  const { retireStation, isPending: retiringBusy } = useRetireStation();

  const assignedCounts = useMemo(() => countAssignedCategories(categories), [categories]);

  const [createDraft, setCreateDraft] = useState<StationDraft>(() => ({ name: "", displayOrder: 1 }));
  const [orderTouched, setOrderTouched] = useState(false);
  const [createErrors, setCreateErrors] = useState<FieldErrors>({});

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState<StationDraft>({ name: "", displayOrder: 0 });
  const [editErrors, setEditErrors] = useState<FieldErrors>({});

  const [retiring, setRetiring] = useState<PreparationStation | null>(null);
  const [retireValue, setRetireValue] = useState<Retirement>(INITIAL_RETIREMENT);
  const [retireError, setRetireError] = useState<string | null>(null);

  const [actionError, setActionError] = useState<string | null>(null);

  const suggestedOrder = nextStationDisplayOrder(stations);
  const effectiveCreateDraft: StationDraft = orderTouched
    ? createDraft
    : { ...createDraft, displayOrder: suggestedOrder };

  const busy = creating || updating || retiringBusy;

  const handleCreate = async () => {
    if (busy) return;
    const found = validateStationDraft(effectiveCreateDraft);
    setCreateErrors(found);
    if (hasErrors(found)) {
      playErrorBuzz();
      return;
    }
    setActionError(null);
    const result = await createStation(effectiveCreateDraft);
    if (result.ok) {
      playSuccessChirp();
      setCreateDraft({ name: "", displayOrder: nextStationDisplayOrder([...stations, result.station]) });
      setOrderTouched(false);
      setCreateErrors({});
      onChanged?.(`Đã thêm quầy ${result.station.name}`);
      return;
    }
    playErrorBuzz();
    setActionError(result.message);
  };

  const handleEditSubmit = async () => {
    if (busy || !editingId) return;
    const found = validateStationDraft(editDraft);
    setEditErrors(found);
    if (hasErrors(found)) {
      playErrorBuzz();
      return;
    }
    setActionError(null);
    const result = await updateStation({ stationId: editingId, ...editDraft });
    if (result.ok) {
      playSuccessChirp();
      setEditingId(null);
      setEditErrors({});
      onChanged?.(`Đã cập nhật quầy ${result.station.name}`);
      return;
    }
    playErrorBuzz();
    setActionError(result.message);
  };

  const handleRetireConfirm = async () => {
    if (busy || !retiring) return;
    if (retireValue.reason === "OTHER" && !retireValue.note.trim()) {
      setRetireError(NOTE_REQUIRED);
      return;
    }
    setRetireError(null);
    const result = await retireStation({ stationId: retiring.id, retirement: retireValue });
    if (result.ok) {
      playSuccessChirp();
      const name = retiring.name;
      setRetiring(null);
      setRetireValue(INITIAL_RETIREMENT);
      if (editingId === retiring.id) setEditingId(null);
      onChanged?.(`Đã ngừng sử dụng quầy ${name}`);
      return;
    }
    playErrorBuzz();
    setRetireError(result.message);
  };

  return (
    <>
      <StationManagerPanel
        stations={stations}
        assignedCounts={assignedCounts}
        isPending={isPending}
        loadError={error ? messageForError(error) : null}
        busy={busy || retiring !== null}
        actionError={actionError}
        createDraft={effectiveCreateDraft}
        createErrors={createErrors}
        editingId={editingId}
        editDraft={editDraft}
        editErrors={editErrors}
        onCreateDraftChange={(next) => {
          if (next.displayOrder !== effectiveCreateDraft.displayOrder) setOrderTouched(true);
          setCreateDraft(next);
          setCreateErrors({});
          setActionError(null);
        }}
        onCreateSubmit={() => void handleCreate()}
        onStartEdit={(station) => {
          setEditingId(station.id);
          setEditDraft({ name: station.name, displayOrder: station.displayOrder });
          setEditErrors({});
          setActionError(null);
        }}
        onEditDraftChange={(next) => {
          setEditDraft(next);
          setEditErrors({});
          setActionError(null);
        }}
        onEditSubmit={() => void handleEditSubmit()}
        onEditCancel={() => {
          setEditingId(null);
          setEditErrors({});
        }}
        onStartRetire={(station) => {
          setRetiring(station);
          setRetireValue(INITIAL_RETIREMENT);
          setRetireError(null);
        }}
        onRetry={refetch}
        onClose={onClose}
      />
      {retiring && (
        <RetireStationPanel
          station={retiring}
          assignedCount={assignedCounts.get(retiring.id) ?? 0}
          value={retireValue}
          error={retireError}
          busy={retiringBusy}
          onChange={(v) => {
            setRetireValue(v);
            setRetireError(null);
          }}
          onConfirm={() => void handleRetireConfirm()}
          onClose={() => {
            setRetiring(null);
            setRetireValue(INITIAL_RETIREMENT);
            setRetireError(null);
          }}
        />
      )}
    </>
  );
}
