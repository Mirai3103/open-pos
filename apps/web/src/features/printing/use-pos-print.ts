import { useMemo } from "react";
import { toast } from "sonner";
import { useActiveStations } from "@/features/catalog/api/use-stations";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { useFeatureEnabled } from "@/features/store-features/api/use-store-features";
import {
  CUP_LABEL_PRINTING_FEATURE,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
} from "@/features/store-features/lib/store-features";
import { printService } from "@/lib/printing/service";
import { usePreferencesStore } from "@/stores/use-preferences-store";
import { useSessionStore } from "@/stores/use-session-store";
import {
  createPosPrintController,
  type PosPrintController,
  type PrintNotice,
} from "./pos-print";

export interface UsePosPrintOptions {
  onNotify?: (notice: PrintNotice) => void;
}

/**
 * Single POS printing hook: reads Store Features, active stations, per-device print
 * preferences, store profile, and current actor once, and returns the unified
 * print controller backed by {@link printService}.
 */
export function usePosPrint(options?: UsePosPrintOptions): PosPrintController {
  const canPrintKitchen = useFeatureEnabled(KITCHEN_TICKET_PRINTING_FEATURE);
  const canPrintLabels = useFeatureEnabled(CUP_LABEL_PRINTING_FEATURE);
  const splitByStation = useFeatureEnabled(PREPARATION_STATIONS_FEATURE);
  const { stations } = useActiveStations({ enabled: splitByStation });
  const { profile: storeProfile } = useStoreProfile();
  const kitchenAutoPrint = usePreferencesStore((s) => s.kitchenAutoPrint);
  const kitchenPaper = usePreferencesStore((s) => s.kitchenPaper);
  const labelPaper = usePreferencesStore((s) => s.labelPaper);
  const labelShowPrice = usePreferencesStore((s) => s.labelShowPrice);
  const receiptAutoPrint = usePreferencesStore((s) => s.receiptAutoPrint);
  const receiptPaper = usePreferencesStore((s) => s.receiptPaper);
  const receiptShowQr = usePreferencesStore((s) => s.receiptShowQr);
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const defaultActorName = displayName || loginCode || "Nhân viên";
  const onNotify = options?.onNotify;

  const stationOrder = useMemo(
    () => stations.map((station) => station.name),
    [stations],
  );

  return useMemo(
    () =>
      createPosPrintController({
        storeProfile,
        canPrintKitchen,
        canPrintLabels,
        splitByStation,
        stationOrder,
        kitchenAutoPrint,
        kitchenPaper,
        labelPaper,
        labelShowPrice,
        receiptAutoPrint,
        receiptPaper,
        receiptShowQr,
        defaultActorName,
        printService,
        onNotify: (notice) => {
          if (onNotify) {
            onNotify(notice);
          } else if (notice.tone === "error") {
            toast.error(notice.message);
          } else {
            toast.info(notice.message);
          }
        },
      }),
    [
      storeProfile,
      canPrintKitchen,
      canPrintLabels,
      splitByStation,
      stationOrder,
      kitchenAutoPrint,
      kitchenPaper,
      labelPaper,
      labelShowPrice,
      receiptAutoPrint,
      receiptPaper,
      receiptShowQr,
      defaultActorName,
      onNotify,
    ],
  );
}
