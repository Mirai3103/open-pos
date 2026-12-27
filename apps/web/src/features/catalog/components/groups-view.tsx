// apps/web/src/features/catalog/components/groups-view.tsx
import { useRef, useState, type ReactElement } from "react";
import { Pencil, Plus, Trash2 } from "lucide-react";
import type { StockToastMessage } from "@/components/feedback/stock-toast";
import { formatVND } from "@/lib/utils";
import { useRetireEntity } from "../api/use-catalog-admin";
import {
  currentAssignment,
  formatGroupRetireWarning,
  requiredItemsAffectedByRetiringGroup,
  ruleLabel,
  type CatalogModel,
  type CatGroup,
} from "../lib/catalog-model";
import { GroupFormModal } from "./group-form-modal";
import { RetireDialog } from "./retire-dialog";

export interface GroupsViewProps {
  model: CatalogModel;
  onToast: (toast: StockToastMessage) => void;
  initialGroupId?: string;
  onClearGroup?: () => void;
}

export function GroupsView({ model, onToast, initialGroupId, onClearGroup }: GroupsViewProps): ReactElement {
  const [editing, setEditing] = useState<{ id: string | null; session: number } | null>(null);
  const [retiring, setRetiring] = useState<CatGroup | null>(null);
  const sessions = useRef(0);
  const retireEntity = useRetireEntity();
  const open = (id: string | null) => setEditing({ id, session: ++sessions.current });
  const activeEditing =
    editing ??
    (initialGroupId && model.groups.some((g) => g.id === initialGroupId)
      ? { id: initialGroupId, session: 0 }
      : null);
  const closeEditor = () => {
    setEditing(null);
    onClearGroup?.();
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-col justify-between gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs @min-[40rem]/manage:flex-row @min-[40rem]/manage:items-center">
        <div>
          <h2 className="text-sm font-bold text-foreground sm:text-base">Nhóm Topping & Tùy chọn Món</h2>
          <p className="text-xs text-muted-foreground">
            Thiết lập các nhóm tùy chọn (Đường, Đá, Topping, Kem Phô Mai), số lượng chọn tối thiểu/tối đa và đơn giá từng loại.
          </p>
        </div>
        <button
          type="button"
          onClick={() => open(null)}
          className="flex h-12 min-h-[48px] shrink-0 items-center justify-center gap-2 rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] sm:text-sm"
        >
          <Plus className="h-4 w-4" />+ TẠO NHÓM TOPPING
        </button>
      </div>

      <p className="text-xs text-muted-foreground">
        Hiển thị: <span className="font-mono font-bold text-foreground">{model.groups.length} nhóm</span>
      </p>

      <div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2 @7xl/manage:grid-cols-3 @min-[108rem]/manage:grid-cols-4 @min-[136rem]/manage:grid-cols-5">
        {model.groups.map((g) => {
          const usage = currentAssignment(model, g.id);
          return (
            <div key={g.id} className="flex flex-col gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="text-sm font-bold text-foreground">{g.name}</p>
                  <p className="text-2xs text-muted-foreground">
                    {ruleLabel(g)} · Dùng cho {usage.itemIds.length} món · {usage.categoryIds.length} danh mục
                  </p>
                </div>
                <div className="flex gap-1.5">
                  <button
                    type="button"
                    aria-label={`Sửa ${g.name}`}
                    onClick={() => open(g.id)}
                    className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-border text-muted-foreground hover:bg-muted"
                  >
                    <Pencil className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    aria-label={`Ngừng bán ${g.name}`}
                    onClick={() => setRetiring(g)}
                    className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft/60 text-destructive hover:border-destructive/60 hover:bg-destructive-soft"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
              <ul className="space-y-1">
                {g.options.map((o) => (
                  <li key={o.id} className="flex items-center justify-between text-xs">
                    <span className="text-foreground">
                      {o.name}
                      {g.defaultOptionIds.includes(o.id) && <span className="ml-1.5 text-3xs font-bold text-success">Mặc định</span>}
                    </span>
                    <span className="font-mono text-muted-foreground">{o.surchargeVnd > 0 ? `+${formatVND(o.surchargeVnd)}` : "0"}</span>
                  </li>
                ))}
              </ul>
            </div>
          );
        })}
      </div>

      {activeEditing && (
        <GroupFormModal
          key={`${activeEditing.session}:${activeEditing.id ?? "new"}`}
          snapshot={model.groups.find((g) => g.id === activeEditing.id) ?? null}
          model={model}
          onClose={closeEditor}
          onSaved={(text) => onToast({ text, tone: "success" })}
        />
      )}
      <RetireDialog
        open={retiring !== null}
        name={retiring?.name ?? ""}
        warning={retiring ? formatGroupRetireWarning(requiredItemsAffectedByRetiringGroup(model, retiring)) : null}
        onClose={() => setRetiring(null)}
        onConfirm={async (retirement) => {
          if (!retiring) return null;
          const failure = await retireEntity("group", retiring.id, retiring.name, retirement);
          if (failure) return failure;
          onToast({ text: `Đã ngừng bán ${retiring.name}`, tone: "success" });
          setRetiring(null);
          return null;
        }}
      />
    </div>
  );
}
