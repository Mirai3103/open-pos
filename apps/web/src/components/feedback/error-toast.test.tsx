import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { ErrorToast } from "./error-toast";

describe("ErrorToast", () => {
  it("renders nothing when message is null", () => {
    expect(renderToString(<ErrorToast message={null} onDismiss={() => {}} />)).toBe("");
  });

  it("renders above z-50 modals/sheets with pointer-events-auto and appropriate ARIA role", () => {
    const errorHtml = renderToString(
      <ErrorToast message="Không thể in." onDismiss={() => {}} />,
    );
    expect(errorHtml).toContain('role="alert"');
    expect(errorHtml).toContain("z-[60]");
    expect(errorHtml).toContain("pointer-events-auto");
    expect(errorHtml).toContain("Không thể in.");

    const infoHtml = renderToString(
      <ErrorToast tone="info" message="Đơn này không có món cần in tem" onDismiss={() => {}} />,
    );
    expect(infoHtml).toContain('role="status"');
    expect(infoHtml).toContain("z-[60]");
    expect(infoHtml).toContain("Đơn này không có món cần in tem");
  });
});
