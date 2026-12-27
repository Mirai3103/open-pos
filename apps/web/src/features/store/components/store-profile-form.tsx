import type { ReactElement, ReactNode } from "react";
import { QrCode, Receipt, Store } from "lucide-react";
import type { StoreBank } from "@/api/generated/models";
import { VietQrCode } from "@/components/vietqr/vietqr-code";
import { formatVND } from "@/lib/utils";
import { SAMPLE_AMOUNT_VND, foldAccountName, previewPayload, type StoreDraft, type StoreField } from "../lib/store-form";
import { BankPicker } from "./bank-picker";

export interface StoreProfileFormProps {
  draft: StoreDraft;
  banks: readonly StoreBank[];
  fieldErrors: Partial<Record<StoreField, string>>;
  isSaving: boolean;
  isDirty: boolean;
  onChange: (patch: Partial<StoreDraft>) => void;
  onSave: () => void;
}

const INPUT =
  "w-full min-h-[48px] rounded-xl border bg-card px-4 text-sm text-foreground outline-none focus:border-primary";

function Field({ id, label, hint, error, children }: { id: string; label: string; hint?: string; error?: string; children: ReactNode }) {
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-xs font-bold text-muted-foreground">
        {label}
      </label>
      {children}
      {hint && !error && <p className="text-2xs text-muted-foreground">{hint}</p>}
      {error && (
        <p role="alert" className="text-2xs font-semibold text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

export function StoreProfileForm({ draft, banks, fieldErrors, isSaving, isDirty, onChange, onSave }: StoreProfileFormProps): ReactElement {
  const payload = previewPayload(draft);
  const bank = banks.find((b) => b.bin === draft.bankBin);
  const border = (field: StoreField) => (fieldErrors[field] ? "border-destructive" : "border-border");

  return (
    <div className="grid gap-6 @5xl/manage:grid-cols-[minmax(0,1fr)_320px]">
      <div className="space-y-6">
        <section className="space-y-4 rounded-2xl border border-border bg-card p-5">
          <h2 className="flex items-center gap-2 text-sm font-bold text-foreground">
            <Store className="h-4 w-4 text-primary" /> Hồ sơ quán
          </h2>
          <Field id="store-name" label="Tên quán" error={fieldErrors.storeName}>
            <input id="store-name" value={draft.storeName} onChange={(e) => onChange({ storeName: e.target.value })} className={`${INPUT} ${border("storeName")}`} />
          </Field>
          <Field id="store-address" label="Địa chỉ" error={fieldErrors.address}>
            <input id="store-address" value={draft.address} onChange={(e) => onChange({ address: e.target.value })} className={`${INPUT} ${border("address")}`} />
          </Field>
          <div className="grid gap-4 @min-[40rem]/manage:grid-cols-2">
            <Field id="store-hotline" label="Hotline" error={fieldErrors.hotline}>
              <input id="store-hotline" inputMode="tel" value={draft.hotline} onChange={(e) => onChange({ hotline: e.target.value })} className={`${INPUT} ${border("hotline")}`} />
            </Field>
            <Field id="store-prefix" label="Tiền tố mã chuyển khoản" hint="Áp dụng cho đơn tạo sau khi lưu" error={fieldErrors.transferPrefix}>
              <input
                id="store-prefix"
                value={draft.transferPrefix}
                maxLength={5}
                onChange={(e) => onChange({ transferPrefix: e.target.value.toUpperCase() })}
                className={`${INPUT} ${border("transferPrefix")} font-mono uppercase`}
              />
            </Field>
          </div>
        </section>

        <section className="space-y-4 rounded-2xl border border-border bg-card p-5">
          <h2 className="flex items-center gap-2 text-sm font-bold text-foreground">
            <Receipt className="h-4 w-4 text-primary" /> Thông tin in trên hóa đơn
          </h2>
          <Field
            id="store-wifi"
            label="Thông tin Wi-Fi"
            hint={`${draft.wifiInfo.length}/120 ký tự · In ở cuối phiếu tạm tính và phiếu thanh toán`}
            error={fieldErrors.wifiInfo}
          >
            <input
              id="store-wifi"
              maxLength={120}
              placeholder="VD: The MAY Guest · MK: 12345678"
              value={draft.wifiInfo}
              onChange={(e) => onChange({ wifiInfo: e.target.value })}
              className={`${INPUT} ${border("wifiInfo")}`}
            />
          </Field>
          <Field
            id="store-receipt-footer"
            label="Lời chào cuối phiếu"
            hint={`${draft.receiptFooter.length}/200 ký tự · Tối đa 3 dòng. Để trống sẽ dùng lời chào mặc định.`}
            error={fieldErrors.receiptFooter}
          >
            <textarea
              id="store-receipt-footer"
              rows={3}
              maxLength={200}
              placeholder="Cảm ơn quý khách & hẹn gặp lại!"
              value={draft.receiptFooter}
              onChange={(e) => onChange({ receiptFooter: e.target.value })}
              className={`${INPUT} py-3 ${border("receiptFooter")}`}
            />
          </Field>
        </section>

        <section className="space-y-4 rounded-2xl border border-border bg-card p-5">
          <label className="flex min-h-[48px] items-center justify-between gap-3">
            <span className="flex items-center gap-2 text-sm font-bold text-foreground">
              <QrCode className="h-4 w-4 text-primary" /> Nhận chuyển khoản VietQR
            </span>
            <input
              type="checkbox"
              role="switch"
              checked={draft.vietqrEnabled}
              onChange={(e) => onChange({ vietqrEnabled: e.target.checked })}
              className="h-6 w-11 accent-primary"
            />
          </label>
          {draft.vietqrEnabled && (
            <>
              <Field id="store-bank" label="Ngân hàng thụ hưởng" error={fieldErrors.bankBin}>
                <BankPicker banks={banks} value={draft.bankBin} onChange={(bankBin) => onChange({ bankBin })} invalid={!!fieldErrors.bankBin} />
              </Field>
              <div className="grid gap-4 @min-[40rem]/manage:grid-cols-2">
                <Field id="store-account" label="Số tài khoản" error={fieldErrors.accountNumber}>
                  <input id="store-account" inputMode="numeric" value={draft.accountNumber} onChange={(e) => onChange({ accountNumber: e.target.value })} className={`${INPUT} ${border("accountNumber")} font-mono`} />
                </Field>
                <Field id="store-holder" label="Tên chủ tài khoản" hint={draft.accountName ? `Lưu thành: ${foldAccountName(draft.accountName)}` : undefined} error={fieldErrors.accountName}>
                  <input id="store-holder" value={draft.accountName} onChange={(e) => onChange({ accountName: e.target.value })} className={`${INPUT} ${border("accountName")}`} />
                </Field>
              </div>
            </>
          )}
        </section>

        <button
          type="button"
          onClick={onSave}
          disabled={!isDirty || isSaving}
          className="min-h-[48px] w-full rounded-xl bg-primary text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:opacity-50 @min-[40rem]/manage:w-auto @min-[40rem]/manage:px-8"
        >
          {isSaving ? "Đang lưu..." : "Lưu thay đổi"}
        </button>
      </div>

      <aside className="space-y-3 rounded-2xl border border-border bg-card p-5 text-center @5xl/manage:self-start">
        <h3 className="text-xs font-bold text-muted-foreground">Xem trước VietQR</h3>
        {payload ? (
          <>
            <VietQrCode payload={payload} size={200} />
            <p className="text-sm font-bold text-foreground">{bank?.short_name}</p>
            <p className="font-mono text-xs text-foreground">{draft.accountNumber.replace(/\s+/g, "")}</p>
            <p className="text-xs font-semibold text-foreground">{foldAccountName(draft.accountName)}</p>
            <p className="font-mono text-sm font-bold text-success">{formatVND(SAMPLE_AMOUNT_VND)}</p>
            <p className="text-2xs italic text-muted-foreground">Quét thử bằng ứng dụng ngân hàng để kiểm tra tên người nhận trước khi dùng.</p>
          </>
        ) : (
          <p className="py-10 text-xs text-muted-foreground">
            {draft.vietqrEnabled ? "Nhập đủ ngân hàng, số tài khoản và tên chủ tài khoản để xem mã." : "VietQR đang tắt."}
          </p>
        )}
      </aside>
    </div>
  );
}
