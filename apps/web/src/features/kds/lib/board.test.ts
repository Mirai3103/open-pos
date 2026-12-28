import { describe, expect, it } from "bun:test";
import {
  buildBoard,
  distinctCategories,
  distinctStations,
  resolveKdsStationFilter,
  UNASSIGNED_STATION_FILTER,
  minutesSince,
  formatElapsed,
  summarizeBulkOutcomes,
  NEXT_STATE,
  CORRECT_TARGET,
  hasNewUnits,
} from "./board";
import type { PreparationQueueUnitResponse, PreparationBulkAdvanceOutcome } from "@/api/generated/models";

function u(overrides: Partial<PreparationQueueUnitResponse>): PreparationQueueUnitResponse {
  return {
    id: "u1",
    item_name: "Cà phê sữa đá",
    state: "QUEUED",
    service_number: "001",
    table_names: [],
    category_name: "Đồ uống",
    queued_at: "2026-09-26T01:00:00Z",
    unit_number: 1,
    priority: "STANDARD",
    modifiers: [],
    ...overrides,
  };
}

describe("buildBoard", () => {
  it("groups units into their state column", () => {
    const board = buildBoard(
      [
        u({ id: "a", state: "QUEUED" }),
        u({ id: "b", state: "IN_PREPARATION" }),
        u({ id: "c", state: "READY" }),
      ],
      null,
    );
    expect(board.QUEUED).toHaveLength(1);
    expect(board.IN_PREPARATION).toHaveLength(1);
    expect(board.READY).toHaveLength(1);
  });

  it("groups units sharing a service_number into one ticket, within a column", () => {
    const board = buildBoard(
      [u({ id: "a", service_number: "010" }), u({ id: "b", service_number: "010" })],
      null,
    );
    expect(board.QUEUED).toHaveLength(1);
    expect(board.QUEUED[0].units.map((x) => x.id)).toEqual(["a", "b"]);
  });

  it("keeps the same service_number in separate tickets across columns", () => {
    const board = buildBoard(
      [
        u({ id: "a", service_number: "010", state: "QUEUED" }),
        u({ id: "b", service_number: "010", state: "IN_PREPARATION" }),
      ],
      null,
    );
    expect(board.QUEUED[0].units.map((x) => x.id)).toEqual(["a"]);
    expect(board.IN_PREPARATION[0].units.map((x) => x.id)).toEqual(["b"]);
  });

  it("ignores units in a terminal or exceptional state", () => {
    const board = buildBoard(
      [u({ id: "a", state: "FULFILLED" }), u({ id: "b", state: "WASTED" }), u({ id: "c", state: "CANCELLED" })],
      null,
    );
    expect(board.QUEUED).toHaveLength(0);
    expect(board.IN_PREPARATION).toHaveLength(0);
    expect(board.READY).toHaveLength(0);
  });

  it("filters by category when given one", () => {
    const board = buildBoard(
      [u({ id: "a", category_name: "Bar" }), u({ id: "b", category_name: "Bánh" })],
      "Bar",
    );
    expect(board.QUEUED.flatMap((t) => t.units.map((x) => x.id))).toEqual(["a"]);
  });

  it("flags a REMAKE-priority unit and ignores STANDARD", () => {
    const board = buildBoard(
      [u({ id: "a", priority: "REMAKE" }), u({ id: "b", priority: "STANDARD" })],
      null,
    );
    const byId = Object.fromEntries(board.QUEUED[0].units.map((x) => [x.id, x]));
    expect(byId.a.isRemake).toBe(true);
    expect(byId.b.isRemake).toBe(false);
  });

  it("joins modifier option names for display", () => {
    const board = buildBoard(
      [u({ id: "a", modifiers: [{ group_name: "Đá", option_name: "Ít đá" }, { group_name: "Đường", option_name: "50%" }] })],
      null,
    );
    expect(board.QUEUED[0].units[0].modifierSummary).toBe("Ít đá, 50%");
  });

  it("tolerates a missing list", () => {
    expect(buildBoard(undefined, null)).toEqual({ QUEUED: [], IN_PREPARATION: [], READY: [] });
  });

  it("filters by station, unassigned sentinel, and combined station + category", () => {
    const units = [
      u({ id: "a", category_name: "Cà phê", station_name: "Quầy Cà phê" }),
      u({ id: "b", category_name: "Trà", station_name: "Quầy Cà phê" }),
      u({ id: "c", category_name: "Đồ ăn", station_name: "Bếp nóng" }),
      u({ id: "d", category_name: "Khác", station_name: "" }),
      u({ id: "e", category_name: "Khác", station_name: undefined }),
    ];

    expect(
      buildBoard(units, null, "Quầy Cà phê").QUEUED.flatMap((t) => t.units.map((x) => x.id)),
    ).toEqual(["a", "b"]);

    expect(
      buildBoard(units, null, UNASSIGNED_STATION_FILTER).QUEUED.flatMap((t) =>
        t.units.map((x) => x.id),
      ),
    ).toEqual(["d", "e"]);

    expect(
      buildBoard(units, "Trà", "Quầy Cà phê").QUEUED.flatMap((t) => t.units.map((x) => x.id)),
    ).toEqual(["b"]);
  });

  it("carries stationName, skipKitchenTicket, and printLabel on BoardUnit", () => {
    const board = buildBoard(
      [
        u({
          id: "a",
          station_name: "Quầy Cà phê",
          skip_kitchen_ticket: true,
          print_label: true,
        }),
      ],
      null,
    );
    const unit = board.QUEUED[0]!.units[0]!;
    expect(unit.stationName).toBe("Quầy Cà phê");
    expect(unit.skipKitchenTicket).toBe(true);
    expect(unit.printLabel).toBe(true);
  });
});

describe("distinctStations", () => {
  it("returns sorted unique stations plus the unassigned sentinel when unassigned units exist", () => {
    expect(
      distinctStations([
        u({ id: "a", station_name: "Quầy Trà" }),
        u({ id: "b", station_name: "Bếp nóng" }),
        u({ id: "c", station_name: "Quầy Trà" }),
        u({ id: "d", station_name: "" }),
      ]),
    ).toEqual(["Bếp nóng", "Quầy Trà", UNASSIGNED_STATION_FILTER]);
  });

  it("omits the unassigned sentinel when every active unit has a station", () => {
    expect(
      distinctStations([
        u({ id: "a", station_name: "Quầy Cà phê" }),
        u({ id: "b", station_name: "", state: "WASTED" }),
      ]),
    ).toEqual(["Quầy Cà phê"]);
  });

  it("tolerates a missing list", () => {
    expect(distinctStations(undefined)).toEqual([]);
  });
});

describe("distinctCategories", () => {
  it("lists each category once, alphabetically", () => {
    expect(distinctCategories([u({ category_name: "Trà" }), u({ category_name: "Bar" }), u({ category_name: "Bar" })])).toEqual([
      "Bar",
      "Trà",
    ]);
  });

  it("excludes exceptional units that remain only for alerts", () => {
    expect(
      distinctCategories([
        u({ category_name: "Bar", state: "QUEUED" }),
        u({ category_name: "Bếp", state: "WASTED" }),
      ]),
    ).toEqual(["Bar"]);
  });

  it("tolerates a missing list", () => {
    expect(distinctCategories(undefined)).toEqual([]);
  });
});

describe("elapsed time", () => {
  it("counts whole minutes and never goes negative", () => {
    const now = Date.parse("2026-09-26T01:10:30Z");
    expect(minutesSince("2026-09-26T01:00:00Z", now)).toBe(10);
    expect(minutesSince("2026-09-26T02:00:00Z", now)).toBe(0);
    expect(minutesSince(null, now)).toBe(0);
    expect(minutesSince("garbage", now)).toBe(0);
  });

  it("words the elapsed time", () => {
    expect(formatElapsed(0)).toBe("Vừa xong");
    expect(formatElapsed(7)).toBe("7 phút");
  });
});

describe("state transition tables", () => {
  it("advances one step forward per column", () => {
    expect(NEXT_STATE.QUEUED).toBe("IN_PREPARATION");
    expect(NEXT_STATE.IN_PREPARATION).toBe("READY");
    expect(NEXT_STATE.READY).toBe("FULFILLED");
  });

  it("corrects one step backward, except from Queued", () => {
    expect(CORRECT_TARGET.QUEUED).toBeNull();
    expect(CORRECT_TARGET.IN_PREPARATION).toBe("QUEUED");
    expect(CORRECT_TARGET.READY).toBe("IN_PREPARATION");
  });
});

describe("summarizeBulkOutcomes", () => {
  it("counts advanced and failed outcomes", () => {
    const outcomes: PreparationBulkAdvanceOutcome[] = [
      { preparation_unit_id: "a", status: "ADVANCED" },
      { preparation_unit_id: "b", status: "FAILED", code: "INVALID_TRANSITION" },
      { preparation_unit_id: "c", status: "ADVANCED" },
    ];
    expect(summarizeBulkOutcomes(outcomes)).toEqual({ succeeded: 2, failed: 1 });
  });

  it("tolerates an empty list", () => {
    expect(summarizeBulkOutcomes([])).toEqual({ succeeded: 0, failed: 0 });
  });
});

describe("hasNewUnits", () => {
  it("stays quiet on the first load", () => {
    expect(hasNewUnits(null, [u({ id: "a" })])).toBe(false);
  });

  it("rings for a queued unit the last poll did not have", () => {
    expect(hasNewUnits(new Set(["a"]), [u({ id: "a" }), u({ id: "b" })])).toBe(true);
  });

  it("stays quiet when a known unit is corrected back to the queue", () => {
    expect(hasNewUnits(new Set(["a"]), [u({ id: "a", state: "QUEUED" })])).toBe(false);
  });

  it("ignores units that arrive outside the queued column", () => {
    expect(hasNewUnits(new Set(), [u({ id: "a", state: "READY" })])).toBe(false);
  });
});

describe("resolveKdsStationFilter", () => {
  it("follows a renamed active station by stationId so new orders stay visible", () => {
    expect(
      resolveKdsStationFilter(
        { key: "Quầy Cà phê", stationId: "st-1" },
        [{ id: "st-1", name: "Bar Espresso" }],
        ["Bar Espresso"],
        true,
      ),
    ).toBe("Bar Espresso");
  });

  it("keeps a retired station filter while historical units remain on the queue, then resets to all", () => {
    expect(
      resolveKdsStationFilter(
        { key: "Quầy cũ", stationId: "st-old" },
        [{ id: "st-1", name: "Quầy mới" }],
        ["Quầy cũ", "Quầy mới"],
        true,
      ),
    ).toBe("Quầy cũ");

    expect(
      resolveKdsStationFilter(
        { key: "Quầy cũ", stationId: "st-old" },
        [{ id: "st-1", name: "Quầy mới" }],
        ["Quầy mới"],
        true,
      ),
    ).toBeNull();
  });

  it("resets unassigned or queue-only selection once it disappears after stations load", () => {
    expect(
      resolveKdsStationFilter(
        { key: UNASSIGNED_STATION_FILTER, stationId: null },
        [{ id: "st-1", name: "Quầy Cà phê" }],
        [UNASSIGNED_STATION_FILTER],
        true,
      ),
    ).toBe(UNASSIGNED_STATION_FILTER);

    expect(
      resolveKdsStationFilter(
        { key: UNASSIGNED_STATION_FILTER, stationId: null },
        [{ id: "st-1", name: "Quầy Cà phê" }],
        ["Quầy Cà phê"],
        true,
      ),
    ).toBeNull();
  });

  it("carries serviceMode from queue units even when table_names is empty", () => {
    const board = buildBoard(
      [
        u({ id: "u-dine", service_number: "S00001", service_mode: "DINE_IN", table_names: [] }),
        u({ id: "u-take", service_number: "S00002", service_mode: "TAKEAWAY", table_names: [] }),
      ],
      null,
    );
    expect(board.QUEUED[0]?.serviceMode).toBe("DINE_IN");
    expect(board.QUEUED[1]?.serviceMode).toBe("TAKEAWAY");
  });

  it("carries trimmed order_note from queue units onto BoardTicket", () => {
    const board = buildBoard(
      [
        u({ id: "u-n1", service_number: "S100", order_note: "  Không dùng ống hút nhựa  " }),
        u({ id: "u-n2", service_number: "S100", order_note: "" }),
        u({ id: "u-n3", service_number: "S101", order_note: "   " }),
      ],
      null,
    );
    expect(board.QUEUED[0]?.orderNote).toBe("Không dùng ống hút nhựa");
    expect(board.QUEUED[1]?.orderNote).toBeNull();
  });
});
