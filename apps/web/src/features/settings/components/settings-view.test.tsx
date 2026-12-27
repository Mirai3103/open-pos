import { afterAll, afterEach, beforeAll, describe, expect, it, spyOn } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { toast } from "sonner";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { getGetStoreProfileQueryKey } from "@/api/generated/endpoints/store/store";
import type { StoreProfileResponse } from "@/api/generated/models";
import {
  CUP_LABEL_PRINTING_FEATURE,
  FEATURES_ADMIN_CAPABILITY,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
  type FeatureMap,
} from "@/features/store-features/lib/store-features";
import { printService } from "@/lib/printing/service";
import { usePreferencesStore, type PreferencesState } from "@/stores/use-preferences-store";
import { useSessionStore, type SessionSnapshot } from "@/stores/use-session-store";
import { THEME_PRESETS } from "@/themes/presets";
import { PrintSettingsSection, ReceiptPrintSettingsSection, SettingsView } from "./settings-view";

const hadWindow = "window" in globalThis;
beforeAll(() => {
  if (!hadWindow) Object.assign(globalThis, { window: { location: { host: "pos.local" } } });
});
afterAll(() => {
  if (!hadWindow) Reflect.deleteProperty(globalThis, "window");
});

// renderToString reads a store's initial state, not its current one.
const initial = useSessionStore.getInitialState();
const original = { ...initial };
const withSession = (session: Partial<SessionSnapshot>) => Object.assign(initial, session);

const initialPrefs = usePreferencesStore.getInitialState();
const originalPrefs = { ...initialPrefs };
const withPreferences = (prefs: Partial<PreferencesState>) => Object.assign(initialPrefs, prefs);

afterEach(() => {
  Object.assign(initial, original);
  Object.assign(initialPrefs, originalPrefs);
});

const render = (storeWide: boolean, features?: FeatureMap, profile?: StoreProfileResponse) => {
  const client = new QueryClient();
  if (features !== undefined) {
    client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: features });
  }
  if (profile !== undefined) {
    client.setQueryData(getGetStoreProfileQueryKey(), { success: true, data: profile });
  }
  return renderToString(
    <QueryClientProvider client={client}>
      <SettingsView storeWide={storeWide} />
    </QueryClientProvider>,
  );
};

function collectText(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(collectText).join("");
  if (isValidElement(node)) {
    const props = node.props as { children?: ReactNode };
    return collectText(props.children);
  }
  return "";
}

function findElement(
  node: ReactNode,
  predicate: (el: ReactElement<Record<string, unknown>>) => boolean,
): ReactElement<Record<string, unknown>> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findElement(child, predicate);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement(node)) return null;
  const el = node as ReactElement<Record<string, unknown>>;
  if (predicate(el)) return el;
  return findElement(el.props.children as ReactNode, predicate);
}

describe("settings", () => {
  it("offers every theme preset, above the colour mode, to all staff", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    for (const html of [render(false), render(true)]) {
      for (const p of THEME_PRESETS) expect(html).toContain(p.label);
      expect(html.indexOf("Bộ giao diện")).toBeGreaterThan(-1);
      expect(html.indexOf("Bộ giao diện")).toBeLessThan(html.indexOf("Chế độ màu"));
    }
  });

  it("keeps everything store-wide out of the counter's Settings", () => {
    withSession({ state: "authenticated", capabilities: [FEATURES_ADMIN_CAPABILITY] });
    const html = render(false);
    for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN"]) {
      expect(html).not.toContain(label);
    }
    for (const label of ["Giao diện", "Âm thanh", "Thông tin"]) expect(html).toContain(label);
  });

  it("has the store-wide sections and the device ones inside Quản lý", () => {
    withSession({ state: "authenticated", capabilities: [FEATURES_ADMIN_CAPABILITY] });
    const html = render(true);
    for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN", "Giao diện", "Âm thanh", "Thông tin"]) {
      expect(html).toContain(label);
    }
  });

  it("hides the store-wide sections unless an unlocked session may administer them", () => {
    const sessions: Partial<SessionSnapshot>[] = [
      { state: "authenticated", capabilities: ["sales.operate"] },
      { state: "locked", capabilities: [FEATURES_ADMIN_CAPABILITY] },
    ];
    for (const session of sessions) {
      withSession(session);
      const html = render(true);
      for (const label of ["Toàn cửa hàng", "Tính năng cửa hàng", "Truy cập qua mạng LAN"]) {
        expect(html).not.toContain(label);
      }
      expect(html).toContain("Giao diện");
    }
  });

  it("hides the print section when both kitchen_ticket_printing and cup_label_printing are off", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    const bothOff = render(false, {
      [PREPARATION_STATIONS_FEATURE]: true,
      [KITCHEN_TICKET_PRINTING_FEATURE]: false,
      [CUP_LABEL_PRINTING_FEATURE]: false,
    });
    expect(bothOff).not.toContain("In phiếu bếp &amp; Tem");
    expect(bothOff).not.toContain("In thử phiếu bếp");
    expect(bothOff).not.toContain("In thử tem");
  });

  it("renders only kitchen ticket options when only kitchen_ticket_printing is enabled", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    const html = render(false, {
      [PREPARATION_STATIONS_FEATURE]: true,
      [KITCHEN_TICKET_PRINTING_FEATURE]: true,
      [CUP_LABEL_PRINTING_FEATURE]: false,
    });
    expect(html).toContain("In phiếu bếp &amp; Tem");
    expect(html).toContain("Tắt");
    expect(html).toContain("Phiếu bếp");
    expect(html).toContain("80mm");
    expect(html).toContain("58mm");
    expect(html).toContain("In thử phiếu bếp");
    expect(html).not.toContain("Tem ly");
    expect(html).not.toContain("50×30mm");
    expect(html).not.toContain("40×30mm");
    expect(html).not.toContain("Hiển thị giá trên tem");
    expect(html).not.toContain("In thử tem");
  });

  it("renders only cup label options when only cup_label_printing is enabled", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    const html = render(false, {
      [PREPARATION_STATIONS_FEATURE]: false,
      [KITCHEN_TICKET_PRINTING_FEATURE]: false,
      [CUP_LABEL_PRINTING_FEATURE]: true,
    });
    expect(html).toContain("In phiếu bếp &amp; Tem");
    expect(html).toContain("Tắt");
    expect(html).toContain("Tem ly");
    expect(html).toContain("50×30mm");
    expect(html).toContain("40×30mm");
    expect(html).toContain("Hiển thị giá trên tem");
    expect(html).toContain("In thử tem");
    expect(html).not.toContain("Khổ giấy phiếu bếp");
    expect(html).not.toContain("In thử phiếu bếp");
  });

  it("renders all printing controls when both printing features are enabled", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    const html = render(false, {
      [PREPARATION_STATIONS_FEATURE]: true,
      [KITCHEN_TICKET_PRINTING_FEATURE]: true,
      [CUP_LABEL_PRINTING_FEATURE]: true,
    });
    for (const text of [
      "In phiếu bếp &amp; Tem",
      "Phiếu bếp",
      "Tem ly",
      "80mm",
      "58mm",
      "50×30mm",
      "40×30mm",
      "Hiển thị giá trên tem",
      "In thử phiếu bếp",
      "In thử tem",
    ]) {
      expect(html).toContain(text);
    }
  });

  it("silently displays 'Tắt' when saved auto-print mode is disabled store-wide without clearing localStorage", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    usePreferencesStore.getState().setKitchenAutoPrint("kitchen");
    withPreferences({ kitchenAutoPrint: "kitchen" });

    try {
      const html = render(false, {
        [KITCHEN_TICKET_PRINTING_FEATURE]: false,
        [CUP_LABEL_PRINTING_FEATURE]: true,
      });
      expect(html).toContain('aria-pressed="true"');
      expect(html).toMatch(/aria-pressed="true"[^>]*>Tắt</);
      expect(html).not.toContain("Phiếu bếp");
      // Saved preference remains intact in store
      expect(usePreferencesStore.getState().kitchenAutoPrint).toBe("kitchen");
    } finally {
      usePreferencesStore.getState().setKitchenAutoPrint("off");
    }
  });

  it("does not invoke onKitchenAutoPrintChange when clicking already-active 'Tắt' while preserving saved preference", () => {
    const calls: string[] = [];
    const tree = PrintSettingsSection({
      stationsEnabled: true,
      kitchenTicketEnabled: false,
      cupLabelEnabled: true,
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
      printingTest: null,
      onKitchenAutoPrintChange: (mode) => calls.push(mode),
      onKitchenPaperChange: () => {},
      onLabelPaperChange: () => {},
      onLabelShowPriceChange: () => {},
    });

    const autoPrintSegmented = findElement(
      tree,
      (el) =>
        typeof el.type === "function" &&
        Array.isArray(el.props.options) &&
        el.props.value === "off",
    );
    expect(autoPrintSegmented).not.toBeNull();

    // Render Segmented to get its actual <button> elements and invoke their onClick handlers.
    const segmentedTree = (autoPrintSegmented!.type as (props: Record<string, unknown>) => ReactNode)(
      autoPrintSegmented!.props,
    );
    const offButton = findElement(
      segmentedTree,
      (el) => el.type === "button" && collectText(el.props.children as ReactNode) === "Tắt",
    );
    const labelButton = findElement(
      segmentedTree,
      (el) => el.type === "button" && collectText(el.props.children as ReactNode) === "Tem ly",
    );
    expect(offButton).not.toBeNull();
    expect(offButton!.props["aria-pressed"]).toBe(true);
    expect(labelButton).not.toBeNull();

    (offButton!.props.onClick as () => void)();
    expect(calls).toEqual([]);

    (labelButton!.props.onClick as () => void)();
    expect(calls).toEqual(["label"]);
  });

  it("invokes printService.printBatch when clicking 'In thử phiếu bếp' and 'In thử tem'", async () => {
    const printBatchSpy = spyOn(printService, "printBatch").mockResolvedValue(undefined);
    try {
      const tree = PrintSettingsSection({
        stationsEnabled: true,
        kitchenTicketEnabled: true,
        cupLabelEnabled: true,
        kitchenAutoPrint: "off",
        kitchenPaper: "58mm",
        labelPaper: "label_40x30",
        labelShowPrice: true,
        printingTest: null,
        onKitchenAutoPrintChange: () => {},
        onKitchenPaperChange: () => {},
        onLabelPaperChange: () => {},
        onLabelShowPriceChange: () => {},
      });

      const kitchenButton = findElement(
        tree,
        (el) => typeof el.props.onClick === "function" && collectText(el.props.children as ReactNode).includes("In thử phiếu bếp"),
      );
      expect(kitchenButton).not.toBeNull();
      await (kitchenButton!.props.onClick as () => Promise<void> | void)();

      expect(printBatchSpy).toHaveBeenCalledTimes(1);
      const [kitchenDocs, kitchenPaper] = printBatchSpy.mock.calls[0]!;
      expect(kitchenPaper).toBe("58mm");
      expect(kitchenDocs.length).toBe(2);
      expect(kitchenDocs[0]!.kind).toBe("kitchen_ticket");

      const labelButton = findElement(
        tree,
        (el) => typeof el.props.onClick === "function" && collectText(el.props.children as ReactNode).includes("In thử tem"),
      );
      expect(labelButton).not.toBeNull();
      await (labelButton!.props.onClick as () => Promise<void> | void)();

      expect(printBatchSpy).toHaveBeenCalledTimes(2);
      const [labelDocs, labelPaper] = printBatchSpy.mock.calls[1]!;
      expect(labelPaper).toBe("label_40x30");
      expect(labelDocs.length).toBe(2);
      expect(labelDocs[0]!.kind).toBe("cup_label");
      expect(labelDocs[0]!.blocks[0]?.type).toBe("cup-label");
      if (labelDocs[0]!.blocks[0]?.type === "cup-label") {
        expect(labelDocs[0]!.blocks[0].priceText).not.toBeNull();
      }

      const combinedTree = PrintSettingsSection({
        stationsEnabled: false,
        kitchenTicketEnabled: true,
        cupLabelEnabled: false,
        kitchenAutoPrint: "off",
        kitchenPaper: "80mm",
        labelPaper: "label_50x30",
        labelShowPrice: false,
        printingTest: null,
        onKitchenAutoPrintChange: () => {},
        onKitchenPaperChange: () => {},
        onLabelPaperChange: () => {},
        onLabelShowPriceChange: () => {},
      });
      const combinedKitchenButton = findElement(
        combinedTree,
        (el) => typeof el.props.onClick === "function" && collectText(el.props.children as ReactNode).includes("In thử phiếu bếp"),
      );
      await (combinedKitchenButton!.props.onClick as () => Promise<void> | void)();

      expect(printBatchSpy).toHaveBeenCalledTimes(3);
      const [combinedDocs, combinedPaper] = printBatchSpy.mock.calls[2]!;
      expect(combinedPaper).toBe("80mm");
      expect(combinedDocs.length).toBe(1);
    } finally {
      printBatchSpy.mockRestore();
    }
  });

  it("catches printService.printBatch rejections cleanly and surfaces a toast error", async () => {
    const printBatchSpy = spyOn(printService, "printBatch").mockRejectedValue(new Error("Máy in chưa sẵn sàng"));
    const toastErrorSpy = spyOn(toast, "error").mockReturnValue("toast-1");
    try {
      const tree = PrintSettingsSection({
        stationsEnabled: false,
        kitchenTicketEnabled: true,
        cupLabelEnabled: false,
        kitchenAutoPrint: "off",
        kitchenPaper: "80mm",
        labelPaper: "label_50x30",
        labelShowPrice: false,
        printingTest: null,
        onKitchenAutoPrintChange: () => {},
        onKitchenPaperChange: () => {},
        onLabelPaperChange: () => {},
        onLabelShowPriceChange: () => {},
      });

      const kitchenButton = findElement(
        tree,
        (el) => typeof el.props.onClick === "function" && collectText(el.props.children as ReactNode).includes("In thử phiếu bếp"),
      );
      expect(kitchenButton).not.toBeNull();
      await (kitchenButton!.props.onClick as () => Promise<void> | void)();

      expect(toastErrorSpy).toHaveBeenCalledWith("Máy in chưa sẵn sàng");
    } finally {
      printBatchSpy.mockRestore();
      toastErrorSpy.mockRestore();
    }
  });

  it("always renders ReceiptPrintSettingsSection unconditionally even when all Store Features are OFF", () => {
    withSession({ state: "authenticated", capabilities: ["sales.operate"] });
    const html = render(false, {
      [PREPARATION_STATIONS_FEATURE]: false,
      [KITCHEN_TICKET_PRINTING_FEATURE]: false,
      [CUP_LABEL_PRINTING_FEATURE]: false,
    });
    expect(html).toContain("In hóa đơn khách hàng");
    expect(html).toContain("Tự động in phiếu thanh toán");
    expect(html).toContain("Khổ giấy hóa đơn");
    expect(html).toContain("In mã VietQR trên phiếu tạm tính");
    expect(html).toContain("In thử tạm tính");
    expect(html).toContain("In thử thanh toán");
  });

  it("shows contextual auto-print notes only when receiptAutoPrint is ON and Spec 1 kitchenAutoPrint is active", () => {
    const mergeNote = "Đơn Mang về sẽ tự động gộp Phiếu thanh toán và Phiếu bếp trong 1 lần in duy nhất (có vạch cắt).";
    const priorityNote =
      "Đơn Mang về sẽ ưu tiên tự động in Phiếu thanh toán; Phiếu bếp / Tem ly vẫn có nút in 1 chạm trên màn hình kết quả.";

    const mergedTree = ReceiptPrintSettingsSection({
      profile: null,
      kitchenTicketEnabled: true,
      cupLabelEnabled: false,
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      receiptShowQr: true,
      printingTest: null,
      onReceiptAutoPrintChange: () => {},
      onReceiptPaperChange: () => {},
      onReceiptShowQrChange: () => {},
    });
    expect(renderToString(mergedTree)).toContain(mergeNote);

    const mismatchPaperTree = ReceiptPrintSettingsSection({
      profile: null,
      kitchenTicketEnabled: true,
      cupLabelEnabled: false,
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "58mm",
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      receiptShowQr: true,
      printingTest: null,
      onReceiptAutoPrintChange: () => {},
      onReceiptPaperChange: () => {},
      onReceiptShowQrChange: () => {},
    });
    expect(renderToString(mismatchPaperTree)).toContain(priorityNote);

    const labelTree = ReceiptPrintSettingsSection({
      profile: null,
      kitchenTicketEnabled: false,
      cupLabelEnabled: true,
      kitchenAutoPrint: "label",
      kitchenPaper: "80mm",
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      receiptShowQr: true,
      printingTest: null,
      onReceiptAutoPrintChange: () => {},
      onReceiptPaperChange: () => {},
      onReceiptShowQrChange: () => {},
    });
    expect(renderToString(labelTree)).toContain(priorityNote);

    // When Spec 1 feature is disabled store-wide, kitchenAutoPrint is inactive so no note appears.
    const disabledSpec1Tree = ReceiptPrintSettingsSection({
      profile: null,
      kitchenTicketEnabled: false,
      cupLabelEnabled: false,
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      receiptShowQr: true,
      printingTest: null,
      onReceiptAutoPrintChange: () => {},
      onReceiptPaperChange: () => {},
      onReceiptShowQrChange: () => {},
    });
    const disabledHtml = renderToString(disabledSpec1Tree);
    expect(disabledHtml).not.toContain(mergeNote);
    expect(disabledHtml).not.toContain(priorityNote);
  });

  it("shows VietQR configuration status in the QR hint", () => {
    const unconfiguredHtml = render(false, undefined, {
      store_name: "The MAY",
      vietqr: null,
    });
    expect(unconfiguredHtml).toContain("/manage/store");

    const configuredHtml = render(false, undefined, {
      store_name: "The MAY",
      vietqr: {
        bank_bin: "970422",
        bank_short_name: "MBBank",
        account_number: "0987654321",
        account_name: "NGUYEN THU NGAN",
      },
    });
    expect(configuredHtml).toContain("MBBank");
    expect(configuredHtml).toContain("0987654321");
  });

  it("invokes printService.print for sample pre-check and payment receipt, and shows toast.error on failure", async () => {
    const printSpy = spyOn(printService, "print").mockResolvedValue(undefined);
    const toastErrorSpy = spyOn(toast, "error").mockReturnValue("toast-receipt");
    const profile: StoreProfileResponse = {
      store_name: "The MAY Coffee",
      wifi_info: "MAY Guest",
      receipt_footer: "Hẹn gặp lại!",
      vietqr: {
        bank_bin: "970422",
        bank_short_name: "MBBank",
        account_number: "0987654321",
        account_name: "NGUYEN THU NGAN",
      },
    };
    try {
      const tree = ReceiptPrintSettingsSection({
        profile,
        kitchenTicketEnabled: false,
        cupLabelEnabled: false,
        kitchenAutoPrint: "off",
        kitchenPaper: "80mm",
        receiptAutoPrint: false,
        receiptPaper: "58mm",
        receiptShowQr: true,
        printingTest: null,
        onReceiptAutoPrintChange: () => {},
        onReceiptPaperChange: () => {},
        onReceiptShowQrChange: () => {},
      });

      const preCheckBtn = findElement(
        tree,
        (el) => typeof el.props.onClick === "function" && collectText(el.props.children as ReactNode).includes("In thử tạm tính"),
      );
      expect(preCheckBtn).not.toBeNull();
      await (preCheckBtn!.props.onClick as () => Promise<void> | void)();

      expect(printSpy).toHaveBeenCalledTimes(1);
      const [preDoc, prePaper] = printSpy.mock.calls[0]!;
      expect(preDoc.kind).toBe("pre_check");
      expect(prePaper).toBe("58mm");

      const paymentBtn = findElement(
        tree,
        (el) => typeof el.props.onClick === "function" && collectText(el.props.children as ReactNode).includes("In thử thanh toán"),
      );
      expect(paymentBtn).not.toBeNull();
      await (paymentBtn!.props.onClick as () => Promise<void> | void)();

      expect(printSpy).toHaveBeenCalledTimes(2);
      const [payDoc, payPaper] = printSpy.mock.calls[1]!;
      expect(payDoc.kind).toBe("payment_receipt");
      expect(payPaper).toBe("58mm");

      printSpy.mockRejectedValueOnce(new Error("Lỗi máy in hóa đơn"));
      await (preCheckBtn!.props.onClick as () => Promise<void> | void)();
      expect(toastErrorSpy).toHaveBeenCalledWith("Lỗi máy in hóa đơn");
    } finally {
      printSpy.mockRestore();
      toastErrorSpy.mockRestore();
    }
  });
});
