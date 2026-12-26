import { afterAll, afterEach, beforeAll, describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { FEATURES_ADMIN_CAPABILITY } from "@/features/store-features/lib/store-features";
import { useSessionStore, type SessionSnapshot } from "@/stores/use-session-store";
import { THEME_PRESETS } from "@/themes/presets";
import { SettingsView } from "./settings-view";

const hadWindow = "window" in globalThis;
beforeAll(() => {
  if (!hadWindow) Object.assign(globalThis, { window: { location: { host: "pos.local" } } });
});
afterAll(() => {
  if (!hadWindow) Reflect.deleteProperty(globalThis, "window");
});

// renderToString reads a store's initial state, not its current one.
const initial = useSessionStore.getInitialState();
const original = { ...initial };
const withSession = (session: Partial<SessionSnapshot>) => Object.assign(initial, session);
afterEach(() => {
  Object.assign(initial, original);
});

const render = (storeWide: boolean) =>
  renderToString(
    <QueryClientProvider client={new QueryClient()}>
      <SettingsView storeWide={storeWide} />
    </QueryClientProvider>,
  );

describe("settings", () => {
  it("offers every theme preset, above the colour mode, to all staff", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    for (const html of [render(false), render(true)]) {
      for (const p of THEME_PRESETS) expect(html).toContain(p.label);
      expect(html.indexOf("Bộ giao diện")).toBeGreaterThan(-1);
      expect(html.indexOf("Bộ giao diện")).toBeLessThan(html.indexOf("Chế độ màu"));
    }
  });

  it("keeps everything store-wide out of the counter's Settings", () => {
    withSession({ state: "authenticated", capabilities: [FEATURES_ADMIN_CAPABILITY] });
    const html = render(false);
    for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN"]) {
      expect(html).not.toContain(label);
    }
    for (const label of ["Giao diện", "Âm thanh", "Thông tin"]) expect(html).toContain(label);
  });

  it("has the store-wide sections and the device ones inside Quản lý", () => {
    withSession({ state: "authenticated", capabilities: [FEATURES_ADMIN_CAPABILITY] });
    const html = render(true);
    for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN", "Giao diện", "Âm thanh", "Thông tin"]) {
      expect(html).toContain(label);
    }
  });

  it("hides the store-wide sections unless an unlocked session may administer them", () => {
    const sessions: Partial<SessionSnapshot>[] = [
      { state: "authenticated", capabilities: ["sales.operate"] },
      { state: "locked", capabilities: [FEATURES_ADMIN_CAPABILITY] },
    ];
    for (const session of sessions) {
      withSession(session);
      const html = render(true);
      for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN"]) {
        expect(html).not.toContain(label);
      }
      expect(html).toContain("Giao diện");
    }
  });
});
