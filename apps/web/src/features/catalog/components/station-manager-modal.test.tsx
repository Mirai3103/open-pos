// apps/web/src/features/catalog/components/station-manager-modal.test.tsx
import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { toActiveStations, type PreparationStation } from "../api/use-stations";
import type { CatCategory } from "../lib/catalog-model";
import {
  countAssignedCategories,
  nextStationDisplayOrder,
  retireStationWarning,
  validateStationDraft,
} from "../lib/stations";
import { RetireStationPanel, StationManagerPanel, type StationManagerPanelProps } from "./station-manager-modal";

const stations: PreparationStation[] = [
  { id: "st-bar", name: "Quầy Cà phê", displayOrder: 1 },
  { id: "st-kitchen", name: "Bếp nóng", displayOrder: 2 },
];

const categories: CatCategory[] = [
  {
    id: "c-coffee",
    name: "Cà phê",
    icon: null,
    displayOrder: 1,
    groupIds: [],
    retiredGroupIds: [],
    preparationStationId: "st-bar",
    stationName: "Quầy Cà phê",
    skipKitchenTicket: false,
    printLabel: true,
  },
  {
    id: "c-tea",
    name: "Trà",
    icon: null,
    displayOrder: 2,
    groupIds: [],
    retiredGroupIds: [],
    preparationStationId: "st-bar",
    stationName: "Quầy Cà phê",
    skipKitchenTicket: false,
    printLabel: true,
  },
  {
    id: "c-cake",
    name: "Bánh ngọt",
    icon: null,
    displayOrder: 3,
    groupIds: [],
    retiredGroupIds: [],
    preparationStationId: null,
    stationName: null,
    skipKitchenTicket: true,
    printLabel: false,
  },
];

function baseProps(patch: Partial<StationManagerPanelProps> = {}): StationManagerPanelProps {
  return {
    stations,
    assignedCounts: countAssignedCategories(categories),
    isPending: false,
    loadError: null,
    busy: false,
    actionError: null,
    createDraft: { name: "", displayOrder: 3 },
    createErrors: {},
    editingId: null,
    editDraft: { name: "", displayOrder: 0 },
    editErrors: {},
    onCreateDraftChange: () => {},
    onCreateSubmit: () => {},
    onStartEdit: () => {},
    onEditDraftChange: () => {},
    onEditSubmit: () => {},
    onEditCancel: () => {},
    onStartRetire: () => {},
    onRetry: () => {},
    onClose: () => {},
    ...patch,
  };
}

describe("StationManagerPanel", () => {
  it("lists active stations with display order and assigned category count", () => {
    const html = renderToString(<StationManagerPanel {...baseProps()} />);
    expect(html).toContain("Quản lý Quầy pha chế / Bếp");
    expect(html).toContain("Quầy Cà phê");
    expect(html).toContain("Bếp nóng");
    expect(html).toContain("2 danh mục");
    expect(html).toContain("Chưa gắn danh mục");
    expect(html).toContain("Thêm quầy mới");
  });

  it("renders the create form with next display order and validation errors", () => {
    const html = renderToString(
      <StationManagerPanel
        {...baseProps({
          createDraft: { name: "Quầy Trà", displayOrder: 3 },
          createErrors: { name: "Vui lòng nhập tên quầy" },
        })}
      />,
    );
    expect(html).toContain('value="Quầy Trà"');
    expect(html).toContain('value="3"');
    expect(html).toContain("Vui lòng nhập tên quầy");
    expect(html).toContain("Thêm quầy");
    expect(html).toMatch(/<form\b[^>]*\bnovalidate=""/i);
  });

  it("renders inline edit inputs for name and displayOrder when editing a station", () => {
    const html = renderToString(
      <StationManagerPanel
        {...baseProps({
          editingId: "st-bar",
          editDraft: { name: "Quầy Espresso", displayOrder: 5 },
        })}
      />,
    );
    expect(html).toContain('value="Quầy Espresso"');
    expect(html).toContain('value="5"');
    expect(html).toContain("Lưu");
    expect(html.match(/<form\b[^>]*\bnovalidate=""/gi)?.length).toBe(2);
  });

  it("renders empty state when there are no active stations", () => {
    const html = renderToString(<StationManagerPanel {...baseProps({ stations: [] })} />);
    expect(html).toContain("Chưa có quầy pha chế nào");
  });
});

describe("RetireStationPanel", () => {
  it("warns how many categories are currently assigned to that station", () => {
    const html = renderToString(
      <RetireStationPanel
        station={stations[0]}
        assignedCount={2}
        value={{ reason: "NO_LONGER_OFFERED", note: "" }}
        error={null}
        busy={false}
        onChange={() => {}}
        onConfirm={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain("Quầy Cà phê");
    expect(html).toContain("2 danh mục");
    expect(html).toContain("Quầy chung");
    expect(html).toContain("Ngừng sử dụng");
  });

  it("shows zero-category message when no categories are assigned", () => {
    const html = renderToString(
      <RetireStationPanel
        station={stations[1]}
        assignedCount={0}
        value={{ reason: "MENU_RESTRUCTURE", note: "" }}
        error={null}
        busy={false}
        onChange={() => {}}
        onConfirm={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain("Bếp nóng");
    expect(html).toContain("Chưa có danh mục nào");
  });
});

describe("station manager helpers", () => {
  it("counts assigned categories per station id", () => {
    const counts = countAssignedCategories(categories);
    expect(counts.get("st-bar")).toBe(2);
    expect(counts.get("st-kitchen")).toBeUndefined();
  });

  it("computes the next display order capped at 9999", () => {
    expect(nextStationDisplayOrder([])).toBe(1);
    expect(nextStationDisplayOrder(stations)).toBe(3);
    expect(nextStationDisplayOrder([{ id: "a", name: "A", displayOrder: 9999 }])).toBe(9999);
  });

  it("validates station name length and display order range", () => {
    expect(validateStationDraft({ name: "Quầy Bar", displayOrder: 1 })).toEqual({});
    expect(validateStationDraft({ name: "   ", displayOrder: 1 }).name).toBeDefined();
    expect(validateStationDraft({ name: "a".repeat(61), displayOrder: 1 }).name).toBeDefined();
    expect(validateStationDraft({ name: "Quầy chung", displayOrder: 1 }).name).toBeDefined();
    expect(validateStationDraft({ name: "QUẦY   CHUNG", displayOrder: 1 }).name).toBeDefined();
    expect(validateStationDraft({ name: "__unassigned__", displayOrder: 1 }).name).toBeDefined();
    expect(validateStationDraft({ name: "Bar", displayOrder: -1 }).displayOrder).toBeDefined();
    expect(validateStationDraft({ name: "Bar", displayOrder: 10000 }).displayOrder).toBeDefined();
  });

  it("formats retire warning for assigned and unassigned stations", () => {
    expect(retireStationWarning(3)).toContain("3 danh mục");
    expect(retireStationWarning(0)).toContain("Chưa có danh mục nào");
  });

  it("filters retired stations and sorts active stations by displayOrder then name", () => {
    const active = toActiveStations({
      stations: [
        { id: "st-3", name: "Quầy Trà", display_order: 2, retired: false },
        { id: "st-gone", name: "Quầy Cũ", display_order: 0, retired: true },
        { id: "st-1", name: "Bếp nóng", display_order: 2, retired: false },
        { id: "st-2", name: "Quầy Cà phê", display_order: 1, retired: false },
      ],
    });
    expect(active).toEqual([
      { id: "st-2", name: "Quầy Cà phê", displayOrder: 1 },
      { id: "st-1", name: "Bếp nóng", displayOrder: 2 },
      { id: "st-3", name: "Quầy Trà", displayOrder: 2 },
    ]);
  });
});
