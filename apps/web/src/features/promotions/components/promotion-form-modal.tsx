import { useState, type ReactElement } from "react";
import { Percent } from "lucide-react";
import type { PromotionsCampaignResponse, PromotionsPromotionResponse } from "@/api/generated/models";
import { Switch } from "@/components/ui/switch";
import {
  Chip,
  Field,
  FormFooter,
  INPUT_CLASS,
  MONEY_INPUT_CLASS,
  ModalFrame,
} from "@/features/catalog/components/form-bits";
import type { CatalogModel } from "@/features/catalog/lib/catalog-model";
import { useRetryableRequestId } from "@/lib/command";
import { usePromotionCommands } from "../api/use-promotions";
import {
  createEmptyPromotionForm,
  fromPromotion,
  switchPromotionKind,
  switchPromotionScope,
  toPromotionInput,
  type PromotionFormErrors,
  type PromotionFormState,
} from "../lib/promotion-form";
import { ArchiveDialog } from "./archive-dialog";
import { TargetPicker } from "./target-picker";
import { WindowEditor } from "./window-editor";

export interface PromotionFormPanelProps {
  form: PromotionFormState;
  errors: PromotionFormErrors;
  serverError: string | null;
  catalog: CatalogModel;
  isEdit: boolean;
  busy: boolean;
  campaignName?: string;
  onChange: (next: PromotionFormState) => void;
  onSave: () => void;
  onClose: () => void;
  onArchive?: () => void;
}

export function PromotionFormPanel({
  form,
  errors,
  serverError,
  catalog,
  isEdit,
  busy,
  campaignName,
  onChange,
  onSave,
  onClose,
  onArchive,
}: PromotionFormPanelProps): ReactElement {
  const isItem = form.scope === "ITEM";
  const isPercent = form.kind === "PERCENT";
  const showMaxDiscount = !isItem && isPercent;

  return (
    <ModalFrame
      titleId="promotion-form-title"
      icon={Percent}
      title={isEdit ? "Chỉnh sửa khuyến mãi" : "Thêm khuyến mãi"}
      subtitle={
        campaignName
          ? `Thuộc chương trình “${campaignName}”. Thay đổi áp dụng ở lần tính lại tiếp theo.`
          : "Thay đổi áp dụng ở lần tính lại tiếp theo."
      }
      wide
      busy={busy}
      onClose={onClose}
      onSave={onSave}
      footer={
        <FormFooter
          retireLabel="Lưu trữ"
          onRetire={onArchive}
          onClose={onClose}
          onSave={onSave}
          saveLabel={isEdit ? "Lưu khuyến mãi" : "Thêm khuyến mãi"}
          busy={busy}
        />
      }
    >
      <div className="space-y-4">
        {serverError && (
          <p
            role="alert"
            className="rounded-xl border border-destructive/30 bg-destructive-soft px-3.5 py-2.5 text-xs font-semibold text-destructive"
          >
            {serverError}
          </p>
        )}

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-[1fr_auto] sm:items-end">
          <Field label="Tên khuyến mãi" htmlFor="promo-name" required error={errors.name}>
            <input
              id="promo-name"
              type="text"
              maxLength={80}
              value={form.name}
              disabled={busy}
              placeholder="Ví dụ: Cà phê -20%"
              onChange={(e) => onChange({ ...form, name: e.target.value })}
              className={INPUT_CLASS}
            />
          </Field>
          <label className="flex h-12 min-h-[48px] cursor-pointer items-center gap-2 rounded-xl border border-border bg-muted/30 px-4 text-xs font-bold text-foreground">
            <Switch
              checked={form.enabled}
              disabled={busy}
              aria-label="Bật khuyến mãi"
              onCheckedChange={(checked) => onChange({ ...form, enabled: checked })}
            />
            <span>Bật</span>
          </label>
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="space-y-1.5">
            <div className="text-xs font-bold text-foreground">Phạm vi áp dụng</div>
            <div className="flex flex-wrap gap-2">
              <Chip
                inverse
                active={isItem}
                disabled={busy}
                onClick={() => onChange(switchPromotionScope(form, "ITEM"))}
              >
                Giảm trên giá món
              </Chip>
              <Chip
                inverse
                active={!isItem}
                disabled={busy}
                onClick={() => onChange(switchPromotionScope(form, "BILL"))}
              >
                Giảm trên toàn bill
              </Chip>
            </div>
          </div>

          <div className="space-y-1.5">
            <div className="text-xs font-bold text-foreground">Loại giảm</div>
            <div className="flex flex-wrap gap-2">
              <Chip
                inverse
                active={isPercent}
                disabled={busy}
                onClick={() => onChange(switchPromotionKind(form, "PERCENT"))}
              >
                Phần trăm
              </Chip>
              <Chip
                inverse
                active={!isPercent}
                disabled={busy}
                onClick={() => onChange(switchPromotionKind(form, "FIXED"))}
              >
                Số tiền cố định
              </Chip>
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label={isPercent ? "Mức giảm (%)" : "Mức giảm (đ)"}
            htmlFor="promo-value"
            required
            error={errors.value}
            hint={isPercent ? "Từ 1 đến 100%, làm tròn lên bội 1.000đ." : "Số tiền nguyên VND giảm trực tiếp."}
          >
            <input
              id="promo-value"
              type="text"
              inputMode="numeric"
              value={form.value}
              disabled={busy}
              placeholder={isPercent ? "20" : "15000"}
              onChange={(e) => onChange({ ...form, value: e.target.value })}
              className={MONEY_INPUT_CLASS}
            />
          </Field>

          {showMaxDiscount && (
            <Field
              label="Giảm tối đa"
              htmlFor="promo-max-discount"
              error={errors.maxDiscount}
              hint="Để trống nếu không giới hạn mức giảm tối đa (đ)."
            >
              <input
                id="promo-max-discount"
                type="text"
                inputMode="numeric"
                value={form.maxDiscount}
                disabled={busy}
                placeholder="50000"
                onChange={(e) => onChange({ ...form, maxDiscount: e.target.value })}
                className={MONEY_INPUT_CLASS}
              />
            </Field>
          )}
        </div>

        {isItem && (
          <TargetPicker
            wholeMenu={form.wholeMenu}
            categoryIds={form.categoryIds}
            menuItemIds={form.menuItemIds}
            catalog={catalog}
            error={errors.categoryIds}
            disabled={busy}
            onChange={(patch) => onChange({ ...form, ...patch })}
          />
        )}

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label="Tổng bill từ" htmlFor="promo-min-bill" error={errors.minBill}>
            <input
              id="promo-min-bill"
              type="text"
              inputMode="numeric"
              value={form.minBill}
              disabled={busy}
              placeholder="150000"
              onChange={(e) => onChange({ ...form, minBill: e.target.value })}
              className={INPUT_CLASS}
            />
          </Field>
          <Field label="đến" htmlFor="promo-max-bill" error={errors.maxBill}>
            <input
              id="promo-max-bill"
              type="text"
              inputMode="numeric"
              value={form.maxBill}
              disabled={busy}
              placeholder="500000"
              onChange={(e) => onChange({ ...form, maxBill: e.target.value })}
              className={INPUT_CLASS}
            />
          </Field>
        </div>

        <div className="space-y-2">
          <div className="text-xs font-bold text-foreground">Ngày áp dụng</div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label="Từ ngày" htmlFor="promo-starts-on" error={errors.startsOn} hint="Để trống theo chương trình.">
              <input
                id="promo-starts-on"
                type="date"
                value={form.startsOn}
                disabled={busy}
                onChange={(e) => onChange({ ...form, startsOn: e.target.value })}
                className={INPUT_CLASS}
              />
            </Field>
            <Field label="đến" htmlFor="promo-ends-on" error={errors.endsOn} hint="Để trống theo chương trình.">
              <input
                id="promo-ends-on"
                type="date"
                value={form.endsOn}
                disabled={busy}
                onChange={(e) => onChange({ ...form, endsOn: e.target.value })}
                className={INPUT_CLASS}
              />
            </Field>
          </div>
        </div>

        <WindowEditor
          windows={form.windows}
          error={errors.windows}
          disabled={busy}
          onChange={(windows) => onChange({ ...form, windows })}
        />
      </div>
    </ModalFrame>
  );
}

export interface PromotionFormModalProps {
  campaign: PromotionsCampaignResponse;
  promotion: PromotionsPromotionResponse | null;
  catalog: CatalogModel;
  onClose: () => void;
  onSaved: (message: string) => void;
}

export function PromotionFormModal({
  campaign,
  promotion,
  catalog,
  onClose,
  onSaved,
}: PromotionFormModalProps): ReactElement {
  const [form, setForm] = useState<PromotionFormState>(() =>
    promotion ? fromPromotion(promotion) : createEmptyPromotionForm(),
  );
  const [errors, setErrors] = useState<PromotionFormErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [archiving, setArchiving] = useState(false);
  const commands = usePromotionCommands();
  const requestIds = useRetryableRequestId();
  const archiveIds = useRetryableRequestId();

  const handleSave = async () => {
    if (saving || !campaign.id) return;
    const parsed = toPromotionInput(form);
    if (!parsed.ok) {
      setErrors(parsed.errors);
      setServerError(null);
      return;
    }
    setErrors({});
    setServerError(null);
    setSaving(true);
    const id = requestIds.idFor({ campaignId: campaign.id, promotionId: promotion?.id ?? null, body: parsed.input });
    const result = promotion?.id
      ? await commands.updatePromotion(promotion.id, parsed.input, id)
      : await commands.createPromotion(campaign.id, parsed.input, id);
    setSaving(false);
    if (!result.ok) {
      setServerError(result.message);
      return;
    }
    requestIds.reset();
    onSaved(promotion ? `Đã lưu khuyến mãi ${parsed.input.name}` : `Đã thêm khuyến mãi ${parsed.input.name}`);
    onClose();
  };

  return (
    <>
      <PromotionFormPanel
        form={form}
        errors={errors}
        serverError={serverError}
        catalog={catalog}
        isEdit={promotion !== null}
        busy={saving || archiving}
        campaignName={campaign.name}
        onChange={(next) => {
          setForm(next);
          setServerError(null);
        }}
        onSave={() => void handleSave()}
        onClose={onClose}
        onArchive={promotion?.id ? () => setArchiving(true) : undefined}
      />
      <ArchiveDialog
        open={archiving}
        title="Lưu trữ khuyến mãi"
        name={promotion?.name ?? ""}
        description="Khuyến mãi sẽ ngừng áp dụng và ẩn khỏi danh sách mặc định. Lịch sử hóa đơn vẫn được giữ."
        onClose={() => setArchiving(false)}
        onConfirm={async () => {
          if (!promotion?.id) return null;
          const result = await commands.archivePromotion(promotion.id, archiveIds.idFor(promotion.id));
          if (!result.ok) return result.message;
          archiveIds.reset();
          setArchiving(false);
          onSaved(`Đã lưu trữ khuyến mãi ${promotion.name ?? ""}`);
          onClose();
          return null;
        }}
      />
    </>
  );
}
