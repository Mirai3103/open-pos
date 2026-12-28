import { afterAll, afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { renderToString } from "react-dom/server";
import { useSessionStore, type SessionSnapshot } from "@/stores/use-session-store";

const realStoreFeatures = { ...(await import("@/features/store-features/api/use-store-features")) };
const realUseInventory = { ...(await import("@/features/inventory/api/use-inventory")) };

let isolated = true;
let mockFeatureMap: Record<string, boolean> = { inventory: true, kds: false };

const initialSession = useSessionStore.getInitialState();
const originalSession = { ...initialSession };
const withSession = (session: Partial<SessionSnapshot>) => Object.assign(initialSession, session);

afterEach(() => {
  Object.assign(initialSession, originalSession);
  mockFeatureMap = { inventory: true, kds: false };
});

afterAll(() => {
  isolated = false;
  Object.assign(initialSession, originalSession);
  mockFeatureMap = { inventory: true, kds: false };
});

mock.module("@/features/store-features/api/use-store-features", () => ({
  ...realStoreFeatures,
  useFeatureEnabled: (key: string) => {
    if (!isolated) return realStoreFeatures.useFeatureEnabled(key);
    return mockFeatureMap[key] === true;
  },
  useKdsEnabled: () => {
    if (!isolated) return realStoreFeatures.useKdsEnabled();
    return mockFeatureMap.kds !== false;
  },
}));

mock.module("@/features/inventory/api/use-inventory", () => ({
  ...realUseInventory,
  useStock: () => {
    if (!isolated) return realUseInventory.useStock();
    return {
      snapshot: { items: [], totalValueVnd: null },
      isPending: false,
      error: null,
      refetch: () => {},
    };
  },
}));

const { StockToolbar, StockView } = await import("./stock-view");

const noop = () => {};

describe("StockToolbar", () => {
  it("offers search, the kind filter and the retired toggle", () => {
    const html = renderToString(
      <StockToolbar query="" kind="all" showRetired={false} onQuery={noop} onKind={noop} onShowRetired={noop} />,
    );
    for (const text of ["Tìm nguyên liệu…", "Loại:", "Tất cả", "Thô", "Bán thành phẩm", "Hiện NL đã ngưng"]) expect(html).toContain(text);
  });
});

describe("StockView", () => {
  beforeEach(() => {
    mockFeatureMap = { inventory: true, kds: false };
    withSession({
      state: "authenticated",
      capabilities: ["inventory.view", "inventory.record_batches"],
    });
  });

  it("renders BatchProductionButton ('Nấu mẻ') when inventory is ON and session has inventory.record_batches even when kds is OFF", () => {
    const html = renderToString(<StockView view="stock" onViewChange={noop} />);
    expect(html).toContain("Nấu mẻ");
    expect(html).toContain("Nhập hàng");
    expect(html).toContain("Điều chỉnh");
  });

  it("hides 'Nấu mẻ' when session lacks inventory.record_batches", () => {
    withSession({
      state: "authenticated",
      capabilities: ["inventory.view"],
    });
    const html = renderToString(<StockView view="stock" onViewChange={noop} />);
    expect(html).not.toContain("Nấu mẻ");
  });

  it("hides 'Nấu mẻ' when inventory feature is OFF", () => {
    mockFeatureMap = { inventory: false, kds: false };
    const html = renderToString(<StockView view="stock" onViewChange={noop} />);
    expect(html).not.toContain("Nấu mẻ");
  });
});
