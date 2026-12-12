import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { WithdrawRoundDialog } from "./withdraw-round-dialog";

const noop = () => {};

function render(props: Partial<Parameters<typeof WithdrawRoundDialog>[0]> = {}) {
  return renderToString(
    <WithdrawRoundDialog open isPaid={false} isPending={false} onConfirm={noop} onClose={noop} {...props} />,
  );
}

describe("WithdrawRoundDialog", () => {
  it("renders nothing while closed", () => {
    expect(render({ open: false })).toBe("");
  });

  it("lists the four reasons with Lỗi gửi bếp preselected", () => {
    const html = render();
    for (const label of ["Lỗi gửi bếp", "Khách yêu cầu", "Khách đã rời đi", "Khác"]) {
      expect(html).toContain(label);
    }
    expect(html).toMatch(/checked=""[^>]*value="SYSTEM_FAILURE"/);
    expect(html).not.toMatch(/checked=""[^>]*value="OTHER"/);
  });

  it("shows the paid warning only when the round was paid", () => {
    const warning = "Đợt này đã thu tiền. Sau khi bỏ, cần hoàn tiền cho khách.";
    expect(render({ isPaid: true })).toContain(warning);
    expect(render({ isPaid: false })).not.toContain(warning);
  });

  it("confirms with an enabled button for the preselected reason", () => {
    expect(render()).not.toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Bỏ đợt/s);
  });

  it("disables both buttons while pending", () => {
    const html = render({ isPending: true });
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Đang xử lý/s);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Giữ lại/s);
  });
});
