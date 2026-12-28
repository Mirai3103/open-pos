import { useState, type ReactElement, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTheme } from "next-themes";
import {
  AlertTriangle,
  ChevronDown,
  Info,
  Monitor,
  Moon,
  Palette,
  Printer,
  QrCode,
  Receipt,
  Store,
  Sun,
  Volume2,
} from "lucide-react";
import { toast } from "sonner";
import type { StoreProfileResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import { LocalAccessQrSection } from "./local-access-qr-section";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { useFeatureEnabled } from "@/features/store-features/api/use-store-features";
import { StoreFeaturesSection } from "@/features/store-features/components/store-features-section";
import {
  CUP_LABEL_PRINTING_FEATURE,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
  canAdministerFeatures,
} from "@/features/store-features/lib/store-features";
import { buildSampleCupLabelDocuments } from "@/lib/printing/builders/cup-label";
import {
  buildSamplePaymentReceiptDocument,
  buildSamplePreCheckDocument,
} from "@/lib/printing/builders/customer-bill";
import { buildSampleKitchenTicketDocuments } from "@/lib/printing/builders/kitchen-ticket";
import { printService } from "@/lib/printing/service";
import { playNewOrderChime, playTapChirp } from "@/lib/sound";
import { cn } from "@/lib/utils";
import { useConnectionStore } from "@/stores/use-connection-store";
import { useDesktopStore } from "@/stores/use-desktop-store";
import {
  RECEIPT_PAPER_SIZES,
  usePreferencesStore,
  ZOOM_LEVELS,
  type KitchenAutoPrintMode,
  type KitchenPaperSize,
  type LabelPaperSize,
  type ReceiptPaperSize,
} from "@/stores/use-preferences-store";
import { useSessionStore } from "@/stores/use-session-store";
import { resolveThemePreset, THEME_PRESETS } from "@/themes/presets";

const THEMES = [
  { value: "light", label: "Sáng", icon: Sun },
  { value: "dark", label: "Tối", icon: Moon },
  { value: "system", label: "Theo hệ thống", icon: Monitor },
] as const;

const KITCHEN_PAPER_OPTIONS: readonly { value: KitchenPaperSize; label: string }[] = [
  { value: "80mm", label: "80mm" },
  { value: "58mm", label: "58mm" },
];

const LABEL_PAPER_OPTIONS: readonly { value: LabelPaperSize; label: string }[] = [
  { value: "label_50x30", label: "50×30mm" },
  { value: "label_40x30", label: "40×30mm" },
];

const RECEIPT_PAPER_OPTIONS: readonly { value: ReceiptPaperSize; label: string }[] = RECEIPT_PAPER_SIZES.map(
  (value) => ({ value, label: value }),
);

function resolveDisplayedAutoPrintMode(
  saved: KitchenAutoPrintMode,
  kitchenTicketEnabled: boolean,
  cupLabelEnabled: boolean,
): KitchenAutoPrintMode {
  if (saved === "kitchen" && !kitchenTicketEnabled) return "off";
  if (saved === "label" && !cupLabelEnabled) return "off";
  return saved;
}

async function triggerSampleKitchenPrint(options: {
  stationsEnabled: boolean;
  kitchenPaper: KitchenPaperSize;
}): Promise<boolean> {
  try {
    const docs = buildSampleKitchenTicketDocuments(options.stationsEnabled, options.kitchenPaper);
    await printService.printBatch(docs, options.kitchenPaper);
    return true;
  } catch (error) {
    toast.error(
      error instanceof Error && error.message
        ? error.message
        : "Không thể in thử phiếu bếp. Vui lòng thử lại.",
    );
    return false;
  }
}

async function triggerSampleCupLabelPrint(options: {
  labelPaper: LabelPaperSize;
  labelShowPrice: boolean;
}): Promise<boolean> {
  try {
    const docs = buildSampleCupLabelDocuments(options.labelPaper, options.labelShowPrice);
    await printService.printBatch(docs, options.labelPaper);
    return true;
  } catch (error) {
    toast.error(
      error instanceof Error && error.message
        ? error.message
        : "Không thể in thử tem. Vui lòng thử lại.",
    );
    return false;
  }
}

async function triggerSamplePreCheckPrint(options: {
  profile: StoreProfileResponse | null;
  receiptPaper: ReceiptPaperSize;
  receiptShowQr: boolean;
}): Promise<boolean> {
  try {
    const doc = buildSamplePreCheckDocument(options.profile, options.receiptPaper, options.receiptShowQr);
    await printService.print(doc, options.receiptPaper);
    return true;
  } catch (error) {
    toast.error(
      error instanceof Error && error.message
        ? error.message
        : "Không thể in thử phiếu tạm tính. Vui lòng thử lại.",
    );
    return false;
  }
}

async function triggerSamplePaymentReceiptPrint(options: {
  profile: StoreProfileResponse | null;
  receiptPaper: ReceiptPaperSize;
}): Promise<boolean> {
  try {
    const doc = buildSamplePaymentReceiptDocument(options.profile, options.receiptPaper);
    await printService.print(doc, options.receiptPaper);
    return true;
  } catch (error) {
    toast.error(
      error instanceof Error && error.message
        ? error.message
        : "Không thể in thử phiếu thanh toán. Vui lòng thử lại.",
    );
    return false;
  }
}

export interface ReceiptPrintSettingsSectionProps {
  profile: StoreProfileResponse | null;
  kitchenTicketEnabled: boolean;
  cupLabelEnabled: boolean;
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenPaperSize;
  receiptAutoPrint: boolean;
  receiptPaper: ReceiptPaperSize;
  receiptShowQr: boolean;
  printingTest: "pre_check" | "payment_receipt" | null;
  onReceiptAutoPrintChange: (enabled: boolean) => void;
  onReceiptPaperChange: (paper: ReceiptPaperSize) => void;
  onReceiptShowQrChange: (show: boolean) => void;
  onTestPrintPreCheck?: () => Promise<void> | void;
  onTestPrintPaymentReceipt?: () => Promise<void> | void;
}

export function ReceiptPrintSettingsSection({
  profile,
  kitchenTicketEnabled,
  cupLabelEnabled,
  kitchenAutoPrint,
  kitchenPaper,
  receiptAutoPrint,
  receiptPaper,
  receiptShowQr,
  printingTest,
  onReceiptAutoPrintChange,
  onReceiptPaperChange,
  onReceiptShowQrChange,
  onTestPrintPreCheck,
  onTestPrintPaymentReceipt,
}: ReceiptPrintSettingsSectionProps): ReactElement {
  const activeKitchenAutoPrint = resolveDisplayedAutoPrintMode(
    kitchenAutoPrint,
    kitchenTicketEnabled,
    cupLabelEnabled,
  );
  let autoPrintNote: string | null = null;
  if (receiptAutoPrint && activeKitchenAutoPrint !== "off") {
    autoPrintNote =
      activeKitchenAutoPrint === "kitchen" && receiptPaper === kitchenPaper
        ? "Đơn Mang về sẽ tự động gộp Phiếu thanh toán và Phiếu bếp trong 1 lần in duy nhất (có vạch cắt)."
        : "Đơn Mang về sẽ ưu tiên tự động in Phiếu thanh toán; Phiếu bếp / Tem ly vẫn có nút in 1 chạm trên màn hình kết quả.";
  }

  const bankBin = profile?.vietqr?.bank_bin?.trim() ?? "";
  const accountNumber = profile?.vietqr?.account_number?.trim() ?? "";
  const bankShortName = profile?.vietqr?.bank_short_name?.trim() ?? "";
  const hasVietQr = Boolean(bankBin && accountNumber);
  const qrHint = hasVietQr
    ? `Đã cấu hình VietQR (${bankShortName ? `${bankShortName} · ` : ""}${accountNumber}). In mã QR thanh toán ở cuối phiếu tạm tính.`
    : "Cửa hàng chưa cấu hình VietQR. Vào Quản lý → Thông tin quán (/manage/store) để thiết lập tài khoản nhận chuyển khoản.";

  const handleTestPrintPreCheck =
    onTestPrintPreCheck ??
    (() => triggerSamplePreCheckPrint({ profile, receiptPaper, receiptShowQr }).then(() => undefined));
  const handleTestPrintPaymentReceipt =
    onTestPrintPaymentReceipt ??
    (() => triggerSamplePaymentReceiptPrint({ profile, receiptPaper }).then(() => undefined));

  return (
    <Section icon={<Receipt className="h-4 w-4" />} title="In hóa đơn khách hàng" scope="device">
      <Row
        label="Tự động in phiếu thanh toán"
        hint="Mặc định tắt để tránh bật hộp thoại in trên điện thoại nhân viên. Chỉ tự động in khi hoàn tất thanh toán."
      >
        <Switch
          checked={receiptAutoPrint}
          onCheckedChange={onReceiptAutoPrintChange}
          aria-label="Tự động in phiếu thanh toán"
        />
      </Row>

      {autoPrintNote && (
        <div className="py-3">
          <div
            role="note"
            className="flex items-start gap-2.5 rounded-xl border border-border bg-muted/50 px-3.5 py-2.5 text-xs text-muted-foreground"
          >
            <Info className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
            <span>{autoPrintNote}</span>
          </div>
        </div>
      )}

      <Row label="Khổ giấy hóa đơn" hint="Chọn khổ cuộn giấy nhiệt của máy in thu ngân.">
        <Segmented
          options={[...RECEIPT_PAPER_OPTIONS]}
          value={receiptPaper}
          onChange={(v) => onReceiptPaperChange(v as ReceiptPaperSize)}
        />
      </Row>

      <Row label="In mã VietQR trên phiếu tạm tính" hint={qrHint}>
        <Switch
          checked={receiptShowQr}
          onCheckedChange={onReceiptShowQrChange}
          aria-label="In mã VietQR trên phiếu tạm tính"
        />
      </Row>

      <Row label="In thử kiểm tra máy in" hint="In mẫu phiếu tạm tính hoặc phiếu thanh toán trên máy này.">
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={printingTest !== null}
            onClick={handleTestPrintPreCheck}
          >
            <Printer aria-hidden className="h-4 w-4" />
            {printingTest === "pre_check" ? "Đang in…" : "In thử tạm tính"}
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={printingTest !== null}
            onClick={handleTestPrintPaymentReceipt}
          >
            <Printer aria-hidden className="h-4 w-4" />
            {printingTest === "payment_receipt" ? "Đang in…" : "In thử thanh toán"}
          </Button>
        </div>
      </Row>
    </Section>
  );
}

export interface PrintSettingsSectionProps {
  stationsEnabled: boolean;
  kitchenTicketEnabled: boolean;
  cupLabelEnabled: boolean;
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenPaperSize;
  labelPaper: LabelPaperSize;
  labelShowPrice: boolean;
  printingTest: "kitchen" | "label" | null;
  onKitchenAutoPrintChange: (mode: KitchenAutoPrintMode) => void;
  onKitchenPaperChange: (paper: KitchenPaperSize) => void;
  onLabelPaperChange: (paper: LabelPaperSize) => void;
  onLabelShowPriceChange: (show: boolean) => void;
  onTestPrintKitchen?: () => Promise<void> | void;
  onTestPrintLabel?: () => Promise<void> | void;
}

export function PrintSettingsSection({
  stationsEnabled,
  kitchenTicketEnabled,
  cupLabelEnabled,
  kitchenAutoPrint,
  kitchenPaper,
  labelPaper,
  labelShowPrice,
  printingTest,
  onKitchenAutoPrintChange,
  onKitchenPaperChange,
  onLabelPaperChange,
  onLabelShowPriceChange,
  onTestPrintKitchen,
  onTestPrintLabel,
}: PrintSettingsSectionProps): ReactElement | null {
  if (!kitchenTicketEnabled && !cupLabelEnabled) {
    return null;
  }

  const autoPrintOptions: { value: KitchenAutoPrintMode; label: string }[] = [
    { value: "off", label: "Tắt" },
    ...(kitchenTicketEnabled ? [{ value: "kitchen" as const, label: "Phiếu bếp" }] : []),
    ...(cupLabelEnabled ? [{ value: "label" as const, label: "Tem ly" }] : []),
  ];
  const displayedAutoPrint = resolveDisplayedAutoPrintMode(
    kitchenAutoPrint,
    kitchenTicketEnabled,
    cupLabelEnabled,
  );

  const handleTestPrintKitchen =
    onTestPrintKitchen ?? (() => triggerSampleKitchenPrint({ stationsEnabled, kitchenPaper }).then(() => undefined));
  const handleTestPrintLabel =
    onTestPrintLabel ?? (() => triggerSampleCupLabelPrint({ labelPaper, labelShowPrice }).then(() => undefined));

  return (
    <Section icon={<Printer className="h-4 w-4" />} title="In phiếu bếp & Tem" scope="device">
      <Row
        label="Tự động in khi gửi món"
        hint="Mặc định tắt để tránh bật hộp thoại in trên điện thoại nhân viên. Chỉ nên bật trên máy có kết nối máy in."
      >
        <Segmented
          options={autoPrintOptions}
          value={displayedAutoPrint}
          onChange={(v) => {
            if (v !== displayedAutoPrint) {
              onKitchenAutoPrintChange(v as KitchenAutoPrintMode);
            }
          }}
        />
      </Row>

      {kitchenTicketEnabled && (
        <Row
          label="Khổ giấy phiếu bếp"
          hint={
            stationsEnabled
              ? "Phiếu bếp sẽ tự động tách riêng theo từng trạm pha chế."
              : "Chọn khổ cuộn giấy nhiệt của máy in bếp."
          }
        >
          <Segmented
            options={[...KITCHEN_PAPER_OPTIONS]}
            value={kitchenPaper}
            onChange={(v) => onKitchenPaperChange(v as KitchenPaperSize)}
          />
        </Row>
      )}

      {cupLabelEnabled && (
        <>
          <Row label="Khổ tem dán ly" hint="Kích thước tem nhiệt cuộn (ngang × cao).">
            <Segmented
              options={[...LABEL_PAPER_OPTIONS]}
              value={labelPaper}
              onChange={(v) => onLabelPaperChange(v as LabelPaperSize)}
            />
          </Row>
          <Row label="Hiển thị giá trên tem" hint="In thêm đơn giá món trên mỗi tem dán ly.">
            <Switch
              checked={labelShowPrice}
              onCheckedChange={onLabelShowPriceChange}
              aria-label="Hiển thị giá trên tem"
            />
          </Row>
        </>
      )}

      <Row label="In thử kiểm tra máy in" hint="In mẫu để kiểm tra khổ giấy, lề và độ nét trên máy này.">
        <div className="flex flex-wrap items-center gap-2">
          {kitchenTicketEnabled && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={printingTest !== null}
              onClick={handleTestPrintKitchen}
            >
              <Printer aria-hidden className="h-4 w-4" />
              {printingTest === "kitchen" ? "Đang in…" : "In thử phiếu bếp"}
            </Button>
          )}
          {cupLabelEnabled && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={printingTest !== null}
              onClick={handleTestPrintLabel}
            >
              <Printer aria-hidden className="h-4 w-4" />
              {printingTest === "label" ? "Đang in…" : "In thử tem"}
            </Button>
          )}
        </div>
      </Row>
    </Section>
  );
}

/**
 * Per-device preferences, which every signed-in staff member may open. With
 * `storeWide` it is the Quản lý page, which adds the store-wide sections
 * (spec §8.1). They check the session here too: the route guard lets a locked
 * session through and does not run again after unlock.
 */
export function SettingsView({ storeWide = false }: { storeWide?: boolean }): ReactElement {
  const { theme, setTheme } = useTheme();
  const {
    soundEnabled,
    newOrderChime,
    zoom,
    themePreset,
    kitchenAutoPrint,
    kitchenPaper,
    labelPaper,
    labelShowPrice,
    receiptAutoPrint,
    receiptPaper,
    receiptShowQr,
    setSoundEnabled,
    setNewOrderChime,
    setZoom,
    setThemePreset,
    setKitchenAutoPrint,
    setKitchenPaper,
    setLabelPaper,
    setLabelShowPrice,
    setReceiptAutoPrint,
    setReceiptPaper,
    setReceiptShowQr,
  } = usePreferencesStore();
  const { profile } = useStoreProfile();
  const stationsEnabled = useFeatureEnabled(PREPARATION_STATIONS_FEATURE);
  const kitchenTicketEnabled = useFeatureEnabled(KITCHEN_TICKET_PRINTING_FEATURE);
  const cupLabelEnabled = useFeatureEnabled(CUP_LABEL_PRINTING_FEATURE);
  const [printingTest, setPrintingTest] = useState<"kitchen" | "label" | "pre_check" | "payment_receipt" | null>(null);
  const canAdministerStore = useSessionStore((s) => s.state === "authenticated" && canAdministerFeatures(s.capabilities));
  const showStoreWide = storeWide && canAdministerStore;
  const serverVersion = useConnectionStore((s) => s.serverVersion);
  const { isDesktop, serverUrl, lockedByEnv, appVersion, openChangeDialog } = useDesktopStore();
  const webVersion = import.meta.env.VITE_APP_BUILD ?? "dev";
  const hasVersionMismatch =
    isDesktop &&
    Boolean(appVersion) &&
    appVersion !== "dev" &&
    Boolean(serverVersion) &&
    serverVersion !== "dev" &&
    appVersion !== serverVersion;

  const handleTestPrintKitchen = async () => {
    if (printingTest !== null) return;
    setPrintingTest("kitchen");
    try {
      await triggerSampleKitchenPrint({ stationsEnabled, kitchenPaper });
    } finally {
      setPrintingTest(null);
    }
  };

  const handleTestPrintLabel = async () => {
    if (printingTest !== null) return;
    setPrintingTest("label");
    try {
      await triggerSampleCupLabelPrint({ labelPaper, labelShowPrice });
    } finally {
      setPrintingTest(null);
    }
  };

  const handleTestPrintPreCheck = async () => {
    if (printingTest !== null) return;
    setPrintingTest("pre_check");
    try {
      await triggerSamplePreCheckPrint({ profile, receiptPaper, receiptShowQr });
    } finally {
      setPrintingTest(null);
    }
  };

  const handleTestPrintPaymentReceipt = async () => {
    if (printingTest !== null) return;
    setPrintingTest("payment_receipt");
    try {
      await triggerSamplePaymentReceiptPrint({ profile, receiptPaper });
    } finally {
      setPrintingTest(null);
    }
  };

  const presetSwatch = THEME_PRESETS.find((p) => p.id === themePreset)?.swatch;
  const sections = (
    <>
      <Section icon={<Palette className="h-4 w-4" />} title="Giao diện" scope="device">
        <Row label="Bộ giao diện">
          <div className="relative flex w-full items-center sm:w-auto">
            <span
              aria-hidden
              className="pointer-events-none absolute left-3 size-4 rounded-full border border-border"
              style={{ backgroundColor: presetSwatch }}
            />
            <select
              aria-label="Bộ giao diện"
              value={themePreset}
              onChange={(e) => setThemePreset(resolveThemePreset(e.target.value))}
              className="h-12 min-h-[48px] w-full min-w-56 cursor-pointer appearance-none rounded-xl border border-input bg-card pl-10 pr-9 text-sm font-semibold text-foreground outline-none transition hover:bg-muted focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring sm:w-auto"
            >
              {THEME_PRESETS.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
            </select>
            <ChevronDown aria-hidden className="pointer-events-none absolute right-3 size-4 text-muted-foreground" />
          </div>
        </Row>
        <Row label="Chế độ màu">
          <Segmented
            options={THEMES.map((t) => ({ value: t.value, label: t.label, icon: <t.icon className="h-4 w-4" /> }))}
            value={theme ?? "light"}
            onChange={setTheme}
          />
        </Row>
        <Row label="Cỡ chữ" hint="Phóng to toàn bộ màn hình">
          <Segmented
            options={ZOOM_LEVELS.map((z) => ({ value: String(z), label: `${z}%` }))}
            value={String(zoom)}
            onChange={(v) => setZoom(Number(v) as (typeof ZOOM_LEVELS)[number])}
          />
        </Row>
      </Section>

      <Section icon={<Volume2 className="h-4 w-4" />} title="Âm thanh" scope="device">
        <Row label="Âm phản hồi khi bấm" hint="Tiếng bấm phím, báo thành công và báo lỗi.">
          <Switch
            checked={soundEnabled}
            onCheckedChange={(on) => {
              setSoundEnabled(on);
              if (on) playTapChirp();
            }}
            aria-label="Âm phản hồi khi bấm"
          />
        </Row>
        <Row label="Chuông báo đơn mới (Bếp KDS)" hint="Kêu khi có món mới vào hàng chờ, kể cả khi đã tắt âm phản hồi.">
          <Switch
            checked={newOrderChime}
            onCheckedChange={(on) => {
              setNewOrderChime(on);
              if (on) playNewOrderChime();
            }}
            aria-label="Chuông báo đơn mới"
          />
        </Row>
      </Section>

      <ReceiptPrintSettingsSection
        profile={profile}
        kitchenTicketEnabled={kitchenTicketEnabled}
        cupLabelEnabled={cupLabelEnabled}
        kitchenAutoPrint={kitchenAutoPrint}
        kitchenPaper={kitchenPaper}
        receiptAutoPrint={receiptAutoPrint}
        receiptPaper={receiptPaper}
        receiptShowQr={receiptShowQr}
        printingTest={printingTest === "pre_check" || printingTest === "payment_receipt" ? printingTest : null}
        onReceiptAutoPrintChange={setReceiptAutoPrint}
        onReceiptPaperChange={setReceiptPaper}
        onReceiptShowQrChange={setReceiptShowQr}
        onTestPrintPreCheck={() => void handleTestPrintPreCheck()}
        onTestPrintPaymentReceipt={() => void handleTestPrintPaymentReceipt()}
      />

      <PrintSettingsSection
        stationsEnabled={stationsEnabled}
        kitchenTicketEnabled={kitchenTicketEnabled}
        cupLabelEnabled={cupLabelEnabled}
        kitchenAutoPrint={kitchenAutoPrint}
        kitchenPaper={kitchenPaper}
        labelPaper={labelPaper}
        labelShowPrice={labelShowPrice}
        printingTest={printingTest === "kitchen" || printingTest === "label" ? printingTest : null}
        onKitchenAutoPrintChange={setKitchenAutoPrint}
        onKitchenPaperChange={setKitchenPaper}
        onLabelPaperChange={setLabelPaper}
        onLabelShowPriceChange={setLabelShowPrice}
        onTestPrintKitchen={() => void handleTestPrintKitchen()}
        onTestPrintLabel={() => void handleTestPrintLabel()}
      />

      {showStoreWide && (
        <>
          <Section icon={<Store className="h-4 w-4" />} title="Tính năng cửa hàng" scope="store">
            <StoreFeaturesSection />
          </Section>
          <Section icon={<QrCode className="h-4 w-4" />} title="Truy cập qua mạng LAN" scope="store">
            <LocalAccessQrSection />
          </Section>
        </>
      )}

      <Section icon={<Info className="h-4 w-4" />} title="Thông tin" scope="device">
        <Row label="Phiên bản">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-sm text-foreground">
            <span>{isDesktop ? `Desktop: ${appVersion || "dev"}` : webVersion}</span>
            {serverVersion && (
              <span className="text-xs text-muted-foreground">{`Máy chủ: ${serverVersion}`}</span>
            )}
          </div>
        </Row>
        {hasVersionMismatch && (
          <div className="py-3">
            <div
              role="note"
              className="flex items-start gap-2.5 rounded-xl border border-warning/30 bg-warning-soft px-3.5 py-2.5 text-xs text-warning"
            >
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
              <span>
                Phiên bản app Desktop (<span className="font-mono font-semibold">{appVersion}</span>) khác phiên bản
                máy chủ (<span className="font-mono font-semibold">{serverVersion}</span>). Nên cài bản Desktop khớp
                phiên bản máy chủ để tránh lỗi tương thích.
              </span>
            </div>
          </div>
        )}
        <Row
          label="Máy chủ"
          hint={isDesktop && lockedByEnv ? "Đang khóa bởi biến môi trường OPENPOS_SERVER_URL" : undefined}
        >
          {isDesktop ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-sm text-foreground">{serverUrl ?? "Chưa cấu hình"}</span>
              <Button type="button" variant="outline" size="sm" disabled={lockedByEnv} onClick={openChangeDialog}>
                Đổi địa chỉ máy chủ
              </Button>
            </div>
          ) : (
            <span className="font-mono text-sm text-foreground">{window.location.host}</span>
          )}
        </Row>
        <Row label="Kết nối">
          <ServerStatus />
        </Row>
      </Section>
    </>
  );

  // Inside Quản lý the dashboard already provides the title and the scrolling.
  if (storeWide) {
    return (
      <div className="mx-auto w-full max-w-3xl space-y-6">
        <p className="text-sm text-muted-foreground">
          {showStoreWide
            ? "Mục “Máy này” chỉ áp dụng cho máy đang dùng. Mục “Toàn cửa hàng” áp dụng cho mọi máy trong quán."
            : "Các mục dưới đây chỉ áp dụng cho máy đang dùng."}
        </p>
        {sections}
      </div>
    );
  }

  return (
    <div className="h-full overflow-y-auto bg-background">
      <div className="mx-auto w-full max-w-3xl space-y-6 p-4 sm:p-6 lg:p-8">
        <div>
          <h1 className="font-display text-3xl font-semibold text-foreground">Cài đặt</h1>
          <p className="text-sm text-muted-foreground">Các mục dưới đây chỉ áp dụng cho máy đang dùng.</p>
        </div>
        {sections}
      </div>
    </div>
  );
}

function ServerStatus(): ReactElement {
  const { data, isPending } = useQuery({
    queryKey: ["health"],
    queryFn: async () => {
      const res = await fetch("/health");
      return (await res.json()) as { status?: string; database?: string };
    },
    refetchInterval: 10_000,
    retry: false,
  });

  if (isPending) return <span className="text-sm text-muted-foreground">Đang kiểm tra…</span>;
  const ok = data?.status === "healthy";
  return (
    <span className={`text-sm font-semibold ${ok ? "text-success" : "text-destructive"}`}>
      {ok ? "Đã kết nối" : data?.database === "down" ? "Mất kết nối cơ sở dữ liệu" : "Mất kết nối máy chủ"}
    </span>
  );
}

function Section({
  icon,
  title,
  scope,
  children,
}: {
  icon: ReactNode;
  title: string;
  scope: "device" | "store";
  children: ReactNode;
}): ReactElement {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          {icon}
          {title}
          <span
            className={cn(
              "ml-auto rounded-full border px-2 py-0.5 text-2xs font-bold",
              scope === "store"
                ? "border-warning/30 bg-warning-soft text-warning"
                : "border-border bg-muted text-muted-foreground",
            )}
          >
            {scope === "store" ? "Toàn cửa hàng" : "Máy này"}
          </span>
        </CardTitle>
      </CardHeader>
      <CardContent className="divide-y divide-border">{children}</CardContent>
    </Card>
  );
}

function Row({ label, hint, children }: { label: string; hint?: string; children: ReactNode }): ReactElement {
  return (
    <div className="flex flex-col gap-3 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <div className="text-sm font-semibold text-foreground">{label}</div>
        {hint && <div className="text-xs text-muted-foreground">{hint}</div>}
      </div>
      {children}
    </div>
  );
}

function Segmented({
  options,
  value,
  onChange,
}: {
  options: { value: string; label: string; icon?: ReactNode }[];
  value: string;
  onChange: (value: string) => void;
}): ReactElement {
  return (
    <div className="flex flex-wrap gap-1 rounded-xl bg-muted p-1">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={o.value === value}
          onClick={() => {
            if (o.value !== value) onChange(o.value);
          }}
          className={`flex h-12 min-h-[48px] items-center gap-2 rounded-lg px-3 text-sm font-semibold transition ${
            o.value === value
              ? "bg-selected text-selected-foreground shadow-xs"
              : "text-muted-foreground hover:text-foreground"
          }`}
        >
          {o.icon}
          {o.label}
        </button>
      ))}
    </div>
  );
}
