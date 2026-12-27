import { useState, type ReactElement } from "react";
import { CalendarRange } from "lucide-react";
import type { PromotionsCampaignResponse } from "@/api/generated/models";
import { Switch } from "@/components/ui/switch";
import { Field, FormFooter, INPUT_CLASS, ModalFrame } from "@/features/catalog/components/form-bits";
import { useRetryableRequestId } from "@/lib/command";
import { usePromotionCommands } from "../api/use-promotions";
import {
  createEmptyCampaignForm,
  fromCampaign,
  toCampaignInput,
  type CampaignFormErrors,
  type CampaignFormState,
} from "../lib/promotion-form";
import { ArchiveDialog } from "./archive-dialog";

export interface CampaignFormPanelProps {
  form: CampaignFormState;
  errors: CampaignFormErrors;
  serverError: string | null;
  isEdit: boolean;
  busy: boolean;
  onChange: (next: CampaignFormState) => void;
  onSave: () => void;
  onClose: () => void;
  onArchive?: () => void;
}

export function CampaignFormPanel({
  form,
  errors,
  serverError,
  isEdit,
  busy,
  onChange,
  onSave,
  onClose,
  onArchive,
}: CampaignFormPanelProps): ReactElement {
  return (
    <ModalFrame
      titleId="campaign-form-title"
      icon={CalendarRange}
      title={isEdit ? "Chỉnh sửa chương trình" : "Tạo chương trình khuyến mãi"}
      subtitle="Ngày áp dụng theo múi giờ quán (UTC+7)."
      busy={busy}
      onClose={onClose}
      onSave={onSave}
      footer={
        <FormFooter
          retireLabel="Lưu trữ"
          onRetire={onArchive}
          onClose={onClose}
          onSave={onSave}
          saveLabel={isEdit ? "Lưu chương trình" : "Tạo chương trình"}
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

        <Field label="Tên chương trình" htmlFor="campaign-name" required error={errors.name}>
          <input
            id="campaign-name"
            type="text"
            maxLength={80}
            value={form.name}
            disabled={busy}
            placeholder="Ví dụ: Mừng khai trương"
            onChange={(e) => onChange({ ...form, name: e.target.value })}
            className={INPUT_CLASS}
          />
        </Field>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label="Ngày bắt đầu" htmlFor="campaign-starts-on" required error={errors.startsOn}>
            <input
              id="campaign-starts-on"
              type="date"
              value={form.startsOn}
              disabled={busy}
              onChange={(e) => onChange({ ...form, startsOn: e.target.value })}
              className={INPUT_CLASS}
            />
          </Field>
          <Field
            label="Ngày kết thúc"
            htmlFor="campaign-ends-on"
            error={errors.endsOn}
            hint="Để trống nếu chạy không thời hạn."
          >
            <input
              id="campaign-ends-on"
              type="date"
              value={form.endsOn}
              disabled={busy}
              onChange={(e) => onChange({ ...form, endsOn: e.target.value })}
              className={INPUT_CLASS}
            />
          </Field>
        </div>

        <div className="flex min-h-[48px] items-center justify-between rounded-xl border border-border bg-muted/30 px-3.5">
          <div>
            <div className="text-xs font-bold text-foreground">Bật chương trình</div>
            <p className="text-2xs text-muted-foreground">Khuyến mãi con chỉ áp dụng khi chương trình đang bật.</p>
          </div>
          <Switch
            checked={form.enabled}
            disabled={busy}
            aria-label="Bật chương trình"
            onCheckedChange={(checked) => onChange({ ...form, enabled: checked })}
          />
        </div>
      </div>
    </ModalFrame>
  );
}

export interface CampaignFormModalProps {
  campaign: PromotionsCampaignResponse | null;
  onClose: () => void;
  onSaved: (message: string) => void;
}

export function CampaignFormModal({ campaign, onClose, onSaved }: CampaignFormModalProps): ReactElement {
  const [form, setForm] = useState<CampaignFormState>(() =>
    campaign ? fromCampaign(campaign) : createEmptyCampaignForm(),
  );
  const [errors, setErrors] = useState<CampaignFormErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [archiving, setArchiving] = useState(false);
  const commands = usePromotionCommands();
  const requestIds = useRetryableRequestId();
  const archiveIds = useRetryableRequestId();

  const handleSave = async () => {
    if (saving) return;
    const parsed = toCampaignInput(form);
    if (!parsed.ok) {
      setErrors(parsed.errors);
      setServerError(null);
      return;
    }
    setErrors({});
    setServerError(null);
    setSaving(true);
    const id = requestIds.idFor({ campaignId: campaign?.id ?? null, body: parsed.input });
    const result = campaign?.id
      ? await commands.updateCampaign(campaign.id, parsed.input, id)
      : await commands.createCampaign(parsed.input, id);
    setSaving(false);
    if (!result.ok) {
      setServerError(result.message);
      return;
    }
    requestIds.reset();
    onSaved(campaign ? `Đã lưu chương trình ${parsed.input.name}` : `Đã tạo chương trình ${parsed.input.name}`);
    onClose();
  };

  return (
    <>
      <CampaignFormPanel
        form={form}
        errors={errors}
        serverError={serverError}
        isEdit={campaign !== null}
        busy={saving || archiving}
        onChange={(next) => {
          setForm(next);
          setServerError(null);
        }}
        onSave={() => void handleSave()}
        onClose={onClose}
        onArchive={campaign?.id ? () => setArchiving(true) : undefined}
      />
      <ArchiveDialog
        open={archiving}
        title="Lưu trữ chương trình"
        name={campaign?.name ?? ""}
        description="Chương trình và toàn bộ khuyến mãi bên trong sẽ ngừng áp dụng và ẩn khỏi danh sách mặc định."
        onClose={() => setArchiving(false)}
        onConfirm={async () => {
          if (!campaign?.id) return null;
          const result = await commands.archiveCampaign(campaign.id, archiveIds.idFor(campaign.id));
          if (!result.ok) return result.message;
          archiveIds.reset();
          setArchiving(false);
          onSaved(`Đã lưu trữ chương trình ${campaign.name ?? ""}`);
          onClose();
          return null;
        }}
      />
    </>
  );
}
