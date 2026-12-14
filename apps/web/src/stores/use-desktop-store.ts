import { create } from "zustand";
import { fetchDesktopConfig, type DesktopConfig } from "@/lib/desktop-config";

interface DesktopStoreState extends DesktopConfig {
  loaded: boolean;
  changeDialogOpen: boolean;
  setConfig: (cfg: DesktopConfig) => void;
  openChangeDialog: () => void;
  closeChangeDialog: () => void;
}

export const useDesktopStore = create<DesktopStoreState>((set) => ({
  loaded: false,
  isDesktop: false,
  serverUrl: null,
  lockedByEnv: false,
  appVersion: "",
  changeDialogOpen: false,
  setConfig: (cfg) => set({ ...cfg, loaded: true }),
  openChangeDialog: () => set({ changeDialogOpen: true }),
  closeChangeDialog: () => set({ changeDialogOpen: false }),
}));

let loadPromise: Promise<DesktopConfig> | null = null;

export function ensureDesktopConfigLoaded(): Promise<DesktopConfig> {
  if (!loadPromise) {
    loadPromise = fetchDesktopConfig().then((cfg) => {
      useDesktopStore.getState().setConfig(cfg);
      return cfg;
    });
  }
  return loadPromise;
}
