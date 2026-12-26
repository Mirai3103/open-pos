import type { ReactElement, ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTheme } from "next-themes";
import { AlertTriangle, Info, Monitor, Moon, Palette, QrCode, Store, Sun, Volume2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import { LocalAccessQrSection } from "./local-access-qr-section";
import { StoreFeaturesSection } from "@/features/store-features/components/store-features-section";
import { canAdministerFeatures } from "@/features/store-features/lib/store-features";
import { playNewOrderChime, playTapChirp } from "@/lib/sound";
import { cn } from "@/lib/utils";
import { useConnectionStore } from "@/stores/use-connection-store";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { usePreferencesStore, ZOOM_LEVELS } from "@/stores/use-preferences-store";
import { useSessionStore } from "@/stores/use-session-store";
import { resolveThemePreset, THEME_PRESETS } from "@/themes/presets";

const THEMES = [
  { value: "light", label: "Sáng", icon: Sun },
  { value: "dark", label: "Tối", icon: Moon },
  { value: "system", label: "Theo hệ thống", icon: Monitor },
] as const;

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
    setSoundEnabled,
    setNewOrderChime,
    setZoom,
    setThemePreset,
  } = usePreferencesStore();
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

  const sections = (
    <>
      <Section icon={<Palette className="h-4 w-4" />} title="Giao diện" scope="device">
        <Row label="Bộ giao diện">
          <Segmented
            options={THEME_PRESETS.map((p) => ({
              value: p.id,
              label: p.label,
              icon: (
                <span
                  aria-hidden
                  className="h-4 w-4 rounded-full border border-border"
                  style={{ backgroundColor: p.swatch }}
                />
              ),
            }))}
            value={themePreset}
            onChange={(id) => setThemePreset(resolveThemePreset(id))}
          />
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
          onClick={() => onChange(o.value)}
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
