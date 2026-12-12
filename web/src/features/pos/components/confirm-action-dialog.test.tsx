import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { ConfirmActionDialog } from "./confirm-action-dialog";

const noop = () => {};

describe("ConfirmActionDialog", () => {
  it("renders its title and both buttons when open", () => {
    const html = renderToString(
      <ConfirmActionDialog open title="Hủy đơn #007?" confirmLabel="Hủy đơn" isPending={false} onConfirm={noop} onClose={noop} />,
    );
    expect(html).toContain("Hủy đơn #007?");
    expect(html).toContain('role="dialog"');
    expect(html).toContain("Giữ lại");
  });

  it("renders nothing when closed", () => {
    const html = renderToString(
      <ConfirmActionDialog open={false} title="Hủy đơn #007?" confirmLabel="Hủy đơn" isPending={false} onConfirm={noop} onClose={noop} />,
    );
    expect(html).toBe("");
  });

  it("disables both buttons while the command runs", () => {
    const html = renderToString(
      <ConfirmActionDialog open title="t" confirmLabel="Hủy đơn" isPending onConfirm={noop} onClose={noop} />,
    );
    expect(html.match(/disabled=""/g)?.length).toBe(2);
  });
});
