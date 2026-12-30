import { afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToString } from "react-dom/server";
import { getGetCatalogStationsQueryKey } from "@/api/generated/endpoints/catalog/catalog";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import type { CatalogStationResponse, PreparationQueueResponse } from "@/api/generated/models";
import {
  CUP_LABEL_PRINTING_FEATURE,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
  type FeatureMap,
} from "@/features/store-features/lib/store-features";
import { printService } from "@/lib/printing/service";
import type { PrintDocument, PrintPaperSize } from "@/lib/printing/types";
import { useSessionStore, type SessionSnapshot } from "@/stores/use-session-store";

const queueResult: {
  data: PreparationQueueResponse | undefined;
  isError: boolean;
  isLoading: boolean;
  refetch: () => void;
} = {
  data: undefined,
  isError: false,
  isLoading: false,
  refetch: () => {},
};

mock.module("../api/use-preparation-queue", () => ({
  usePreparationQueue: () => queueResult,
}));

// KdsView only needs an idle action object for its static render. Mocking it
// here also stops this file from pre-loading the real hook's generated-API
// bindings, which would defeat use-preparation-actions.test.ts's module mocks.
mock.module("../api/use-preparation-actions", () => ({
  usePreparationActions: () => ({
    isPending: false,
    advanceUnit: async () => ({ ok: true, value: {} }),
    advanceMany: async () => ({ ok: true, value: [] }),
    wasteUnit: async () => ({ ok: true, value: {} }),
    remakeWaste: async () => ({ ok: true, value: {} }),
    correctState: async () => ({ ok: true, value: [] }),
    acknowledgeAlert: async () => ({ ok: true, value: {} }),
  }),
}));

import { KdsView, remakeRequestFor } from "./kds-view";
import { createPosPrintController } from "@/features/printing/pos-print";
import { buildBoard } from "../lib/board";

// renderToString reads a store's initial state, not its current one.
const initialSession = useSessionStore.getInitialState();
const originalSession = { ...initialSession };
const withSession = (session: Partial<SessionSnapshot>) => Object.assign(initialSession, session);

const defaultStations: CatalogStationResponse[] = [
  { id: "st-1", name: "Quầy Cà phê", display_order: 1, retired: false },
  { id: "st-2", name: "Bếp nóng", display_order: 2, retired: false },
];

function renderKdsView(options?: {
  features?: FeatureMap;
  stations?: CatalogStationResponse[];
  headerActions?: React.ReactNode;
}): string {
  const client = new QueryClient();
  if (options?.features !== undefined) {
    client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: options.features });
  }
  client.setQueryData(getGetCatalogStationsQueryKey(), {
    success: true,
    data: { stations: options?.stations ?? defaultStations },
  });
  return renderToString(
    <QueryClientProvider client={client}>
      <KdsView headerActions={options?.headerActions} />
    </QueryClientProvider>,
  );
}

const queueEnvelope: PreparationQueueResponse = {
  observed_at: "2026-09-26T01:03:00Z",
  alerts: [],
  corrections: [],
  units: [
    {
      id: "u1",
      item_name: "Bạc xỉu đá",
      state: "QUEUED",
      unit_number: 1,
      service_number: "014",
      queued_at: "2026-09-26T01:00:00Z",
      category_name: "Đồ uống",
      station_name: "Quầy Cà phê",
      skip_kitchen_ticket: false,
      print_label: true,
    },
    {
      id: "u2",
      item_name: "Bánh mì",
      state: "QUEUED",
      unit_number: 1,
      service_number: "014",
      queued_at: "2026-09-26T01:00:00Z",
      category_name: "Đồ ăn",
      station_name: "",
      skip_kitchen_ticket: false,
      print_label: false,
    },
  ],
};

describe("KdsView", () => {
  beforeEach(() => {
    withSession({ state: "authenticated", capabilities: ["preparation.operate"] });
  });

  afterEach(() => {
    Object.assign(initialSession, originalSession);
  });

  it("keeps rendering the board when a poll fails after data has loaded", () => {
    queueResult.data = queueEnvelope;
    queueResult.isError = true;
    queueResult.isLoading = false;

    const html = renderKdsView();

    expect(html).toContain("Chờ pha");
    expect(html).toContain("Đang pha");
    expect(html).toContain("Đã xong");
    expect(html).toContain("014");
    expect(html).toContain("Mất kết nối tới máy chủ");
    expect(html).not.toContain("Không tải được hàng chờ pha chế");
  });

  it("still shows the full-screen failure on a genuine first-load error", () => {
    queueResult.data = undefined;
    queueResult.isError = true;
    queueResult.isLoading = false;

    expect(renderKdsView()).toContain("Không tải được hàng chờ pha chế");
  });

  it("renders header actions it is given", () => {
    queueResult.data = queueEnvelope;
    queueResult.isError = false;
    queueResult.isLoading = false;

    const html = renderKdsView({ headerActions: <button type="button">Nấu mẻ</button> });
    expect(html).toContain("Nấu mẻ");
  });

  it("renders Station filter bar when preparation_stations is ON and hides it when OFF", () => {
    queueResult.data = queueEnvelope;
    queueResult.isError = false;
    queueResult.isLoading = false;

    const offHtml = renderKdsView({
      features: { [PREPARATION_STATIONS_FEATURE]: false },
    });
    expect(offHtml).not.toContain("Tất cả quầy");

    const onHtml = renderKdsView({
      features: { [PREPARATION_STATIONS_FEATURE]: true },
    });
    expect(onHtml).toContain("Tất cả quầy");
    expect(onHtml).toContain("Quầy Cà phê");
    expect(onHtml).toContain("Bếp nóng");
    expect(onHtml).toContain("Quầy chung");
  });

  it("renders print buttons only when kitchen_ticket_printing and cup_label_printing are ON", () => {
    queueResult.data = queueEnvelope;
    queueResult.isError = false;
    queueResult.isLoading = false;

    const bothOff = renderKdsView({
      features: {
        [KITCHEN_TICKET_PRINTING_FEATURE]: false,
        [CUP_LABEL_PRINTING_FEATURE]: false,
      },
    });
    expect(bothOff).not.toContain("In phiếu");
    expect(bothOff).not.toContain("In tem");
    expect(bothOff).not.toContain("In 1 tem");

    const kitchenOnly = renderKdsView({
      features: {
        [KITCHEN_TICKET_PRINTING_FEATURE]: true,
        [CUP_LABEL_PRINTING_FEATURE]: false,
      },
    });
    expect(kitchenOnly).toContain("In phiếu");
    expect(kitchenOnly).not.toContain("In tem");
    expect(kitchenOnly).not.toContain("In 1 tem");

    const labelsOnly = renderKdsView({
      features: {
        [KITCHEN_TICKET_PRINTING_FEATURE]: false,
        [CUP_LABEL_PRINTING_FEATURE]: true,
      },
    });
    expect(labelsOnly).not.toContain("In phiếu");
    expect(labelsOnly).toContain("In tem");
    expect(labelsOnly).toContain("In 1 tem Bạc xỉu đá #1");
    expect(labelsOnly).not.toContain("In 1 tem Bánh mì #1");
  });

  it("invokes printService.printBatch for KDS ticket, ticket labels, and single unit label", async () => {
    const calls: Array<{ docs: readonly PrintDocument[]; paper?: PrintPaperSize }> = [];
    const originalPrintBatch = printService.printBatch;
    printService.printBatch = async (docs, paper) => {
      calls.push({ docs, paper });
    };

    try {
      const board = buildBoard(queueEnvelope.units, null);
      const ticket = board.QUEUED[0]!;
      const ctrl = createPosPrintController({
        storeProfile: null,
        canPrintKitchen: true,
        canPrintLabels: true,
        splitByStation: true,
        stationOrder: ["Quầy Cà phê", "Bếp nóng"],
        kitchenAutoPrint: "off",
        kitchenPaper: "80mm",
        labelPaper: "label_50x30",
        labelShowPrice: true,
        receiptAutoPrint: false,
        receiptPaper: "80mm",
        receiptShowQr: false,
        defaultActorName: "Barista",
        printService,
      });

      await ctrl.printKdsTicket(ticket);
      await ctrl.printKdsLabels(ticket);
      await ctrl.printSingleKdsLabel(ticket, ticket.units[0]!);

      expect(calls).toHaveLength(3);
      expect(calls[0]?.docs[0]?.kind).toBe("kitchen_ticket");
      expect(calls[0]?.docs[0]?.title).toContain("[IN LẠI]");
      expect(calls[1]?.docs).toHaveLength(1);
      expect(calls[1]?.docs[0]?.kind).toBe("cup_label");
      expect(calls[2]?.docs).toHaveLength(1);
      expect(calls[2]?.docs[0]?.kind).toBe("cup_label");
    } finally {
      printService.printBatch = originalPrintBatch;
    }
  });
});

describe("remakeRequestFor", () => {
  it("maps a customer-request Waste to OTHER with a Vietnamese note", () => {
    expect(remakeRequestFor({ reason: "CUSTOMER_REQUEST" })).toEqual({
      reason: "OTHER",
      note: "Khách yêu cầu pha lại",
    });
  });

  it("preserves the original Waste note when mapping to OTHER", () => {
    expect(remakeRequestFor({ reason: "CUSTOMER_REQUEST", note: "Khách đổi ý" })).toEqual({
      reason: "OTHER",
      note: "Khách đổi ý",
    });
  });

  it("keeps a backend-supported Remake reason", () => {
    expect(remakeRequestFor({ reason: "QUALITY_FAILURE", note: "Ly bị nứt" })).toEqual({
      reason: "QUALITY_FAILURE",
      note: "Ly bị nứt",
    });
  });
});
