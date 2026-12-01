import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { INVENTORY_FEATURE, STORE_FEATURES } from "../lib/store-features";
import { StoreFeaturesPanel, TurnOffPanel } from "./store-features-section";

const noop = () => {};
const inventory = STORE_FEATURES.find((f) => f.key === INVENTORY_FEATURE)!;

describe("StoreFeaturesPanel", () => {
  it("shows the inventory switch with its hint and its state", () => {
    const on = renderToString(<StoreFeaturesPanel features={{ inventory: true }} busyKey={null} error={null} onToggle={noop} />);
    expect(on).toContain("Quản lý kho &amp; giá vốn");
    expect(on).toContain("Khi tắt: ngừng ghi tiêu hao, ẩn các màn hình kho; dữ liệu vẫn được giữ.");
    expect(on).toContain('aria-checked="true"');
    const off = renderToString(<StoreFeaturesPanel features={{ inventory: false }} busyKey={null} error={null} onToggle={noop} />);
    expect(off).toContain('aria-checked="false"');
  });

  it("disables the switch until the map loads and while saving", () => {
    expect(renderToString(<StoreFeaturesPanel features={undefined} busyKey={null} error={null} onToggle={noop} />)).toContain(
      'aria-disabled="true"',
    );
    expect(
      renderToString(<StoreFeaturesPanel features={{ inventory: true }} busyKey="inventory" error={null} onToggle={noop} />),
    ).toContain('aria-disabled="true"');
    expect(
      renderToString(<StoreFeaturesPanel features={{ inventory: true }} busyKey={null} error={null} onToggle={noop} />),
    ).not.toContain('aria-disabled="true"');
  });

  it("offers a retry when the switches could not be loaded", () => {
    const html = renderToString(<StoreFeaturesPanel features={undefined} busyKey={null} error={null} onToggle={noop} loadFailed onRetry={noop} />);
    expect(html).toContain("Không tải được trạng thái tính năng cửa hàng.");
    expect(html).toContain("Thử lại");
    expect(html).not.toContain('role="switch"');
    // A failed background refetch keeps the cached switches.
    expect(renderToString(<StoreFeaturesPanel features={{ inventory: true }} busyKey={null} error={null} onToggle={noop} loadFailed />)).toContain(
      'aria-checked="true"',
    );
  });

  it("shows a save error", () => {
    const html = renderToString(
      <StoreFeaturesPanel features={{ inventory: true }} busyKey={null} error="Bạn không có quyền thực hiện thao tác này." onToggle={noop} />,
    );
    expect(html).toContain("Bạn không có quyền thực hiện thao tác này.");
  });
});

describe("TurnOffPanel", () => {
  it("asks before switching the feature off for the whole store", () => {
    const html = renderToString(<TurnOffPanel def={inventory} busy={false} onConfirm={noop} onClose={noop} />);
    expect(html).toContain("Tắt “Quản lý kho &amp; giá vốn”?");
    expect(html).toContain("Món bán ra trong lúc tắt sẽ không có giá vốn");
    expect(html).toContain("Tắt cho toàn cửa hàng");
    expect(html).toContain("Hủy bỏ");
  });
});
