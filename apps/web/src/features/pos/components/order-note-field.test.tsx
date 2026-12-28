import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import {
  MAX_ORDER_NOTE_LENGTH,
  OrderNoteField,
  validateOrderNote,
} from "./order-note-field";

const noop = () => {};

describe("validateOrderNote", () => {
  it("trims surrounding whitespace and returns blank string to clear", () => {
    expect(validateOrderNote("   Khách chờ lấy tại quầy   ")).toEqual({
      ok: true,
      note: "Khách chờ lấy tại quầy",
    });
    expect(validateOrderNote("   ")).toEqual({ ok: true, note: "" });
    expect(validateOrderNote("")).toEqual({ ok: true, note: "" });
  });

  it("enforces a 200 Unicode code point limit", () => {
    const exactEmoji = "☕".repeat(MAX_ORDER_NOTE_LENGTH);
    expect(validateOrderNote(exactEmoji)).toEqual({ ok: true, note: exactEmoji });

    // Surrogate-pair emoji count as 1 code point each, not 2 UTF-16 code units.
    const exactSurrogate = "🧋".repeat(MAX_ORDER_NOTE_LENGTH);
    expect(validateOrderNote(exactSurrogate)).toEqual({ ok: true, note: exactSurrogate });

    const tooLong = "a".repeat(MAX_ORDER_NOTE_LENGTH + 1);
    const result = validateOrderNote(tooLong);
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.error).toContain("200");
    }

    const tooLongSurrogate = "🧋".repeat(MAX_ORDER_NOTE_LENGTH + 1);
    expect(validateOrderNote(tooLongSurrogate).ok).toBe(false);
  });
});

describe("OrderNoteField", () => {
  it("renders Ghi chú đơn and [+ Thêm] when empty", () => {
    const html = renderToString(<OrderNoteField note="" onSave={noop} />);
    expect(html).toContain("Ghi chú đơn");
    expect(html).toContain("+ Thêm");
  });

  it("renders the current note and an edit control when present", () => {
    const html = renderToString(
      <OrderNoteField note="Ít ồn, ngồi gần cửa sổ" onSave={noop} />,
    );
    expect(html).toContain("Ghi chú đơn");
    expect(html).toContain("Ít ồn, ngồi gần cửa sổ");
    expect(html).toContain("Sửa");
    expect(html).not.toContain("+ Thêm");
  });

  it("renders error feedback when provided", () => {
    const html = renderToString(
      <OrderNoteField note="Khách VIP" error="Không thể lưu ghi chú" onSave={noop} />,
    );
    expect(html).toContain("Không thể lưu ghi chú");
    expect(html).toContain('role="alert"');
  });

  it("disables the action button when disabled or pending", () => {
    const disabledHtml = renderToString(<OrderNoteField note="" disabled onSave={noop} />);
    expect(disabledHtml).toMatch(/<button[^>]*disabled=""/);

    const pendingHtml = renderToString(
      <OrderNoteField note="Mang đi sớm" isPending onSave={noop} />,
    );
    expect(pendingHtml).toMatch(/<button[^>]*disabled=""/);
  });

  it("renders the input with maxLength 200 and save/cancel controls when initially editing", () => {
    const html = renderToString(
      <OrderNoteField note="  Ghi chú cũ  " defaultEditing onSave={noop} />,
    );
    expect(html).toContain(`maxLength="${MAX_ORDER_NOTE_LENGTH}"`);
    expect(html).toContain("Lưu");
    expect(html).toContain("Hủy");
    expect(html).toContain("Ghi chú cũ");
  });
});
