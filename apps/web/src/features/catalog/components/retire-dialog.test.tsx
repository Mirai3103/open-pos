// apps/web/src/features/catalog/components/retire-dialog.test.tsx
import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { RETIRE_WARNING, RetirePanel } from "./retire-dialog";

const base = {
  name: "Trà đào",
  value: { reason: "NO_LONGER_OFFERED" as const, note: "" },
  error: null,
  busy: false,
  onChange: () => {},
  onConfirm: () => {},
  onClose: () => {},
};

describe("RetirePanel", () => {
  it("names the entity, warns, and offers the three reasons", () => {
    const html = renderToString(<RetirePanel {...base} />);
    expect(html).toContain("Trà đào");
    expect(html).toContain(RETIRE_WARNING);
    for (const label of ["Không bán nữa", "Sắp xếp lại thực đơn", "Khác"]) expect(html).toContain(label);
  });

  it("shows an inline error", () => {
    expect(renderToString(<RetirePanel {...base} error="Vui lòng ghi chú lý do" />)).toContain("Vui lòng ghi chú lý do");
  });

  it("renders an optional amber warning without disabling the confirm button", () => {
    const without = renderToString(<RetirePanel {...base} warning={null} />);
    expect(without).not.toContain("bg-warning-soft");

    const msg = "Ngừng bán nhóm bắt buộc này sẽ làm ẩn 2 món khỏi thực đơn bán hàng: Cà phê đen, Trà đào. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.";
    const html = renderToString(<RetirePanel {...base} warning={msg} />);
    expect(html).toContain(msg);
    expect(html).toContain("bg-warning-soft");
    expect(html).toMatch(/<button[^>]*>Ngừng bán<\/button>/);
    expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*>Ngừng bán<\/button>/);
  });
});
