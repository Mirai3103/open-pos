import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { isTopmostOverlay, Modal, TOP_OVERLAY_SELECTOR } from "./modal";

function fakeRoot(overlays: Element[]): ParentNode {
  return {
    querySelectorAll: (selector: string) => {
      expect(selector).toBe(TOP_OVERLAY_SELECTOR);
      return overlays as unknown as NodeListOf<Element>;
    },
  } as ParentNode;
}

describe("Modal overlay stacking", () => {
  it("renders data-slot='modal-overlay' matched by TOP_OVERLAY_SELECTOR", () => {
    const html = renderToString(
      <Modal open onClose={() => {}}>
        <button type="button">OK</button>
      </Modal>,
    );

    expect(html).toContain('data-slot="modal-overlay"');
    expect(TOP_OVERLAY_SELECTOR).toContain('[data-slot="modal-overlay"]');
    expect(TOP_OVERLAY_SELECTOR).toContain('[data-slot="sheet-overlay"]');
  });

  it("treats the modal as topmost only when no modal or sheet overlay follows it", () => {
    const modalOverlay = { slot: "modal-overlay" } as unknown as Element;
    const secondModalOverlay = { slot: "modal-overlay" } as unknown as Element;
    const sheetOverlay = { slot: "sheet-overlay" } as unknown as Element;

    expect(isTopmostOverlay(modalOverlay, fakeRoot([modalOverlay]))).toBe(true);
    expect(isTopmostOverlay(modalOverlay, fakeRoot([modalOverlay, secondModalOverlay]))).toBe(false);
    expect(isTopmostOverlay(modalOverlay, fakeRoot([modalOverlay, sheetOverlay]))).toBe(false);
    expect(isTopmostOverlay(secondModalOverlay, fakeRoot([modalOverlay, secondModalOverlay]))).toBe(true);
    expect(isTopmostOverlay(modalOverlay, fakeRoot([sheetOverlay, modalOverlay]))).toBe(true);
    expect(isTopmostOverlay(modalOverlay, fakeRoot([]))).toBe(false);
  });
});
