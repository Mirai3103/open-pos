import { afterAll, beforeAll, describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { SettingsView } from "./settings-view";

const hadWindow = "window" in globalThis;
beforeAll(() => {
  if (!hadWindow) Object.assign(globalThis, { window: { location: { host: "pos.local" } } });
});
afterAll(() => {
  if (!hadWindow) Reflect.deleteProperty(globalThis, "window");
});

const render = (storeWide: boolean) =>
  renderToString(
    <QueryClientProvider client={new QueryClient()}>
      <SettingsView storeWide={storeWide} />
    </QueryClientProvider>,
  );

describe("settings", () => {
  it("keeps everything store-wide out of the counter's Settings", () => {
    const html = render(false);
    for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN"]) {
      expect(html).not.toContain(label);
    }
    for (const label of ["Giao diện", "Âm thanh", "Thông tin"]) expect(html).toContain(label);
  });

  it("has the store-wide sections and the device ones inside Quản lý", () => {
    const html = render(true);
    for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN", "Giao diện", "Âm thanh", "Thông tin"]) {
      expect(html).toContain(label);
    }
  });
});
