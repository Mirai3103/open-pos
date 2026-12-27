// apps/web/src/features/catalog/components/categories-view.tsx
import { useRef, useState, type ReactElement } from "react";
import { Flame, Pencil, Plus, Trash2 } from "lucide-react";
import type { StockToastMessage } from "@/components/feedback/stock-toast";
import { useStoreFeatures } from "@/features/store-features/api/use-store-features";
import {
  CUP_LABEL_PRINTING_FEATURE,
  isFeatureOn,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
} from "@/features/store-features/lib/store-features";
import { useRetireEntity } from "../api/use-catalog-admin";
import type { CatalogModel, CatCategory } from "../lib/catalog-model";
import { categoryIcon } from "../lib/category-icons";
import { CategoryFormModal } from "./category-form-modal";
import { RetireDialog } from "./retire-dialog";

export interface CategoriesViewProps {
  model: CatalogModel;
  onToast: (toast: StockToastMessage) => void;
}

export function CategoriesView({ model, onToast }: CategoriesViewProps): ReactElement {
  const [editing, setEditing] = useState<{ id: string | null; session: number } | null>(null);
  const [retiring, setRetiring] = useState<CatCategory | null>(null);
  const sessions = useRef(0);
  const retireEntity = useRetireEntity();
  const { map: featureMap } = useStoreFeatures();
  const showStations = isFeatureOn(featureMap, PREPARATION_STATIONS_FEATURE);
  const showKitchenTicket = isFeatureOn(featureMap, KITCHEN_TICKET_PRINTING_FEATURE);
  const showCupLabel = isFeatureOn(featureMap, CUP_LABEL_PRINTING_FEATURE);
  const groupName = new Map(model.groups.map((g) => [g.id, g.name]));
  const retiredGroupName = new Map(model.retiredGroups.map((g) => [g.id, g.name]));
  const open = (id: string | null) => setEditing({ id, session: ++sessions.current });

  return (
    <div className="space-y-5">
      <div className="flex flex-col justify-between gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs @min-[40rem]/manage:flex-row @min-[40rem]/manage:items-center">
        <div>
          <h2 className="text-sm font-bold text-foreground sm:text-base">Danh mục Món ăn & Đồ uống</h2>
          <p className="text-xs text-muted-foreground">
            Quản lý nhóm phân loại thực đơn, thứ tự hiển thị trên quầy thu ngân và cấu hình nhóm tùy chọn kế thừa mặc định.
          </p>
        </div>
        <button
          type="button"
          onClick={() => open(null)}
          className="flex h-12 min-h-[48px] shrink-0 items-center justify-center gap-2 rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] sm:text-sm"
        >
          <Plus className="h-4 w-4" />+ THÊM DANH MỤC
        </button>
      </div>

      <p className="text-xs text-muted-foreground">
        Hiển thị: <span className="font-mono font-bold text-foreground">{model.categories.length} danh mục</span>
      </p>

      <div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2 @7xl/manage:grid-cols-3 @min-[108rem]/manage:grid-cols-4 @min-[136rem]/manage:grid-cols-5">
        {model.categories.map((c) => {
          const Icon = categoryIcon(c.icon);
          const count = model.items.filter((i) => i.categoryId === c.id).length;
          return (
            <div key={c.id} className="flex flex-col gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-center gap-3">
                  <div className="flex h-11 w-11 items-center justify-center rounded-xl border border-primary/30 bg-primary-soft text-primary">
                    <Icon className="h-5 w-5" />
                  </div>
                  <div>
                    <p className="text-sm font-bold text-foreground">{c.name}</p>
                    <p className="text-2xs text-muted-foreground">
                      Thứ tự {c.displayOrder} · {count} món
                    </p>
                  </div>
                </div>
                <div className="flex gap-1.5">
                  <button
                    type="button"
                    aria-label={`Sửa ${c.name}`}
                    onClick={() => open(c.id)}
                    className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-border text-muted-foreground hover:bg-muted"
                  >
                    <Pencil className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    aria-label={`Ngừng bán ${c.name}`}
                    onClick={() => setRetiring(c)}
                    className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft/60 text-destructive hover:border-destructive/60 hover:bg-destructive-soft"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {showStations && c.stationName && (
                  <span className="inline-flex items-center gap-1 rounded-lg border border-primary/30 bg-primary-soft px-2 py-1 text-2xs font-semibold text-primary">
                    <Flame className="h-3 w-3" />
                    {c.stationName}
                  </span>
                )}
                {showKitchenTicket && c.skipKitchenTicket && (
                  <span className="rounded-lg border border-border bg-muted/60 px-2 py-1 text-2xs font-semibold text-muted-foreground">
                    Bỏ qua phiếu bếp
                  </span>
                )}
                {showCupLabel && !c.printLabel && (
                  <span className="rounded-lg border border-border bg-muted/60 px-2 py-1 text-2xs font-semibold text-muted-foreground">
                    Không in tem ly
                  </span>
                )}
                {c.groupIds.length === 0 && c.retiredGroupIds.length === 0 ? (
                  <span className="text-2xs text-muted-foreground">Chưa có nhóm mặc định</span>
                ) : (
                  <>
                    {c.groupIds.map((id) => (
                      <span key={id} className="rounded-lg bg-muted px-2 py-1 text-2xs font-semibold text-muted-foreground">
                        {groupName.get(id)}
                      </span>
                    ))}
                    {c.retiredGroupIds.map((id) => (
                      <span
                        key={id}
                        className="rounded-lg border border-warning/30 bg-warning-soft px-2 py-1 text-2xs font-semibold text-warning"
                      >
                        {`${retiredGroupName.get(id) ?? "Nhóm"} (đã ngừng bán)`}
                      </span>
                    ))}
                  </>
                )}
              </div>
            </div>
          );
        })}
      </div>

      {editing && (
        <CategoryFormModal
          key={editing.session}
          snapshot={model.categories.find((c) => c.id === editing.id) ?? null}
          model={model}
          onClose={() => setEditing(null)}
          onCreated={(id) => setEditing((e) => (e ? { ...e, id } : e))}
          onSaved={(text) => onToast({ text, tone: "success" })}
        />
      )}
      <RetireDialog
        open={retiring !== null}
        name={retiring?.name ?? ""}
        onClose={() => setRetiring(null)}
        onConfirm={async (retirement) => {
          if (!retiring) return null;
          const failure = await retireEntity("category", retiring.id, retiring.name, retirement);
          if (failure) return failure;
          onToast({ text: `Đã ngừng bán ${retiring.name}`, tone: "success" });
          setRetiring(null);
          return null;
        }}
      />
    </div>
  );
}
