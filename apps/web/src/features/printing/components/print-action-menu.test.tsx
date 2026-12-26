import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { PrintActionMenu } from "./print-action-menu";

describe("PrintActionMenu", () => {
  it("renders a single button when splitByStation is OFF or order spans 1 station", () => {
    const offHtml = renderToString(
      <PrintActionMenu
        label="In phiếu bếp"
        splitByStation={false}
        stations={[
          { value: "Quầy Cà phê", label: "Quầy Cà phê", count: 2 },
          { value: "Bếp đồ ăn", label: "Bếp đồ ăn", count: 1 },
        ]}
        onPrint={() => {}}
      />,
    );
    expect(offHtml).toContain("In phiếu bếp");
    expect(offHtml).not.toContain("Chọn quầy");

    const singleHtml = renderToString(
      <PrintActionMenu
        label="In phiếu bếp"
        splitByStation
        stations={[{ value: "Quầy Cà phê", label: "Quầy Cà phê", count: 2 }]}
        onPrint={() => {}}
      />,
    );
    expect(singleHtml).toContain("In phiếu bếp");
    expect(singleHtml).not.toContain("Chọn quầy");
  });

  it("renders a split button with station picker when splitByStation is ON and order spans multiple stations", () => {
    const html = renderToString(
      <PrintActionMenu
        label="In lại phiếu bếp"
        splitByStation
        stations={[
          { value: "Quầy Cà phê", label: "Quầy Cà phê", count: 2 },
          { value: "Bếp đồ ăn", label: "Bếp đồ ăn", count: 1 },
        ]}
        onPrint={() => {}}
      />,
    );
    expect(html).toContain("In lại phiếu bếp");
    expect(html).toContain("Chọn quầy — In lại phiếu bếp");
  });
});
