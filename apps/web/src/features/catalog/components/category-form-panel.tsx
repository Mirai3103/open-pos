// apps/web/src/features/catalog/components/category-form-panel.tsx
import type { ReactElement } from "react";
import { AlertTriangle, LayoutGrid } from "lucide-react";
import { Switch } from "@/components/ui/switch";
import type { PreparationStation } from "../api/use-stations";
import type { CatGroup, CatRetiredGroup } from "../lib/catalog-model";
import { CATEGORY_ICON_NAMES, CATEGORY_ICONS } from "../lib/category-icons";
import type { CategoryForm } from "../lib/forms";
import type { StepResult } from "../lib/run-plan";
import type { FieldErrors } from "../lib/validation";
import { Chip, Field, FormFooter, INPUT_CLASS, ModalFrame, readNumber } from "./form-bits";
import { SaveProgress } from "./save-progress";

export interface CategoryRoutingFeatures {
  preparationStations: boolean;
  kitchenTicketPrinting: boolean;
  cupLabelPrinting: boolean;
}

const DEFAULT_FEATURES: CategoryRoutingFeatures = {
  preparationStations: false,
  kitchenTicketPrinting: false,
  cupLabelPrinting: false,
};

export interface CategoryFormPanelProps {
  form: CategoryForm;
  errors: FieldErrors;
  isEdit: boolean;
  busy: boolean;
  results: StepResult[] | null;
  groups: CatGroup[];
  retiredGroups?: readonly CatRetiredGroup[];
  onDetachRetiredGroup?: (groupId: string, groupName: string) => void;
  stations?: readonly PreparationStation[];
  currentStationName?: string | null;
  features?: CategoryRoutingFeatures;
  onChange: (next: CategoryForm) => void;
  onSave: () => void;
  onClose: () => void;
  onRetire?: () => void;
}

export function CategoryFormPanel(p: CategoryFormPanelProps): ReactElement {
  const { form, errors, onChange } = p;
  const stations = p.stations ?? [];
  const retiredGroups = p.retiredGroups ?? [];
  const features = p.features ?? DEFAULT_FEATURES;
  const showRoutingSection =
    features.preparationStations || features.kitchenTicketPrinting || features.cupLabelPrinting;
  const toggleGroup = (id: string) =>
    onChange({
      ...form,
      groupIds: form.groupIds.includes(id) ? form.groupIds.filter((g) => g !== id) : [...form.groupIds, id],
    });
  return (
    <ModalFrame
      titleId="category-form-title"
      icon={LayoutGrid}
      title={p.isEdit ? "Chỉnh sửa danh mục" : "Thêm danh mục mới"}
      subtitle="Thiết lập phân loại món, thứ tự hiển thị và nhóm tùy chọn mặc định."
      busy={p.busy}
      onClose={p.onClose}
      onSave={p.onSave}
      footer={
        <FormFooter
          retireLabel="Xóa danh mục"
          onRetire={p.onRetire}
          onClose={p.onClose}
          onSave={p.onSave}
          saveLabel="LƯU DANH MỤC"
          busy={p.busy}
        />
      }
    >
      <div className="space-y-4">
        <div className="grid grid-cols-1 gap-3 @min-[40rem]/manage:grid-cols-[1fr_140px]">
          <Field label="Tên danh mục" htmlFor="category-name" required error={errors.name}>
            <input
              id="category-name"
              className={INPUT_CLASS}
              value={form.name}
              placeholder="Ví dụ: Cà phê Việt, Trà & Macchiato..."
              onChange={(e) => onChange({ ...form, name: e.target.value })}
            />
          </Field>
          <Field label="Thứ tự hiển thị" htmlFor="category-order" error={errors.displayOrder}>
            <input
              id="category-order"
              type="number"
              min={0}
              max={9999}
              className={`${INPUT_CLASS} font-mono`}
              value={form.displayOrder}
              onChange={(e) => onChange({ ...form, displayOrder: readNumber(e.target.value) })}
            />
          </Field>
        </div>
        <div className="space-y-1.5">
          <p className="text-xs font-bold text-foreground">Biểu tượng danh mục</p>
          <p className="text-2xs text-muted-foreground">Chọn một biểu tượng phù hợp với nhóm đồ uống hoặc món ăn.</p>
          <div className="flex flex-wrap gap-2">
            <Chip active={form.icon === null} onClick={() => onChange({ ...form, icon: null })}>
              Không có
            </Chip>
            {CATEGORY_ICON_NAMES.map((name) => {
              const Icon = CATEGORY_ICONS[name];
              return (
                <Chip key={name} active={form.icon === name} title={name} onClick={() => onChange({ ...form, icon: name })}>
                  <Icon className="h-4 w-4" aria-label={name} />
                </Chip>
              );
            })}
          </div>
        </div>
        <div className="space-y-1.5">
          <p className="text-xs font-bold text-foreground">Nhóm tùy chọn mặc định (kế thừa tự động cho món mới)</p>
          <p className="text-2xs text-muted-foreground">Các món ăn thuộc danh mục này sẽ tự động kế thừa các nhóm tùy chọn được tích chọn.</p>
          <div className="flex flex-wrap gap-2">
            {p.groups.map((g) => (
              <Chip key={g.id} active={form.groupIds.includes(g.id)} onClick={() => toggleGroup(g.id)}>
                {g.name}
              </Chip>
            ))}
          </div>
        </div>
        {p.isEdit && retiredGroups.length > 0 && (
          <div className="space-y-2.5 rounded-xl border border-warning/30 bg-warning-soft p-3.5">
            <p className="flex items-center gap-1.5 text-xs font-bold text-warning">
              <AlertTriangle className="h-4 w-4 shrink-0" />
              <span>Nhóm đã ngừng bán vẫn đang gắn với danh mục</span>
            </p>
            <div className="space-y-2">
              {retiredGroups.map((g) => (
                <div
                  key={g.id}
                  className="flex items-center justify-between gap-3 rounded-lg border border-warning/25 bg-card px-3 py-2"
                >
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-xs font-bold text-foreground">{g.name}</span>
                    {g.min > 0 && (
                      <span className="rounded-md bg-warning-soft px-1.5 py-0.5 text-3xs font-bold text-warning">
                        bắt buộc
                      </span>
                    )}
                  </div>
                  {p.onDetachRetiredGroup && (
                    <button
                      type="button"
                      disabled={p.busy}
                      onClick={() => p.onDetachRetiredGroup?.(g.id, g.name)}
                      className="inline-flex cursor-pointer items-center rounded-lg border border-warning/40 bg-card px-2.5 py-1 text-2xs font-bold text-warning transition hover:bg-warning/10 disabled:opacity-50"
                    >
                      Gỡ khỏi danh mục
                    </button>
                  )}
                </div>
              ))}
            </div>
          </div>
        )}
        {showRoutingSection && (
          <div className="space-y-3.5 rounded-xl border border-border bg-muted/25 p-3.5">
            <div>
              <p className="text-xs font-bold text-foreground">Chế biến & In ấn</p>
              <p className="text-2xs text-muted-foreground">
                Cấu hình điều phối quầy pha chế và quy tắc in phiếu bếp, tem dán ly cho danh mục này.
              </p>
            </div>
            {features.preparationStations && (
              <Field
                label="Quầy pha chế / bếp"
                htmlFor="category-station"
                hint="Món thuộc danh mục này sẽ gửi về quầy được chọn trên Bếp KDS và phiếu bếp."
              >
                <select
                  id="category-station"
                  className={INPUT_CLASS}
                  value={form.preparationStationId ?? ""}
                  disabled={p.busy}
                  onChange={(e) =>
                    onChange({
                      ...form,
                      preparationStationId: e.target.value ? e.target.value : null,
                    })
                  }
                >
                  <option value="">Quầy chung (mặc định)</option>
                  {form.preparationStationId && !stations.some((s) => s.id === form.preparationStationId) && (
                    <option value={form.preparationStationId}>{p.currentStationName ?? "Đang tải quầy…"}</option>
                  )}
                  {stations.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </Field>
            )}
            {features.kitchenTicketPrinting && (
              <div className="flex items-center justify-between gap-3 rounded-xl border border-border bg-card px-3.5 py-2.5">
                <div>
                  <p className="text-xs font-bold text-foreground">Bỏ qua in phiếu bếp</p>
                  <p className="text-2xs text-muted-foreground">
                    Không in phiếu bếp cho món thuộc danh mục này (ví dụ: bánh đóng gói sẵn, nước đóng chai).
                  </p>
                </div>
                <Switch
                  checked={form.skipKitchenTicket}
                  disabled={p.busy}
                  aria-label="Bỏ qua in phiếu bếp"
                  onCheckedChange={(checked) => onChange({ ...form, skipKitchenTicket: checked })}
                />
              </div>
            )}
            {features.cupLabelPrinting && (
              <div className="flex items-center justify-between gap-3 rounded-xl border border-border bg-card px-3.5 py-2.5">
                <div>
                  <p className="text-xs font-bold text-foreground">In tem dán ly</p>
                  <p className="text-2xs text-muted-foreground">
                    Tự động in tem dán từng ly khi xác nhận đơn cho món thuộc danh mục này.
                  </p>
                </div>
                <Switch
                  checked={form.printLabel}
                  disabled={p.busy}
                  aria-label="In tem dán ly"
                  onCheckedChange={(checked) => onChange({ ...form, printLabel: checked })}
                />
              </div>
            )}
          </div>
        )}
        <SaveProgress results={p.results} />
      </div>
    </ModalFrame>
  );
}
