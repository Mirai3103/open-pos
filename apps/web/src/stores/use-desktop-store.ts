import { create } from "zustand";
import { fetchDesktopConfig, type DesktopConfig } from "@/lib/desktop-config";

interface DesktopStoreState extends DesktopConfig {
  loaded: boolean;
  changeDialogOpen: boolean;
  setConfig: (cfg: DesktopConfig) => void;
  openChangeDialog: () => void;
  closeChangeDialog: () => void;
}

function toDesktopConfig(state: DesktopStoreState): DesktopConfig {
  return {
    isDesktop: state.isDesktop,
    serverUrl: state.serverUrl,
    lockedByEnv: state.lockedByEnv,
    appVersion: state.appVersion,
  };
}

let loadPromise: Promise<DesktopConfig> | null = null;

export const useDesktopStore = create<DesktopStoreState>((set) => ({
  loaded: false,
  isDesktop: false,
  serverUrl: null,
  lockedByEnv: false,
  appVersion: "",
  changeDialogOpen: false,
  setConfig: (cfg) => {
    loadPromise = Promise.resolve(cfg);
    set({ ...cfg, loaded: true });
  },
  openChangeDialog: () => set({ changeDialogOpen: true }),
  closeChangeDialog: () => set({ changeDialogOpen: false }),
}));

export function ensureDesktopConfigLoaded(): Promise<DesktopConfig> {
  const state = useDesktopStore.getState();
  if (state.loaded) {
    return Promise.resolve(toDesktopConfig(state));
  }
  if (!loadPromise) {
    loadPromise = fetchDesktopConfig().then((cfg) => {
      if (!useDesktopStore.getState().loaded) {
        useDesktopStore.getState().setConfig(cfg);
      }
      return toDesktopConfig(useDesktopStore.getState());
    });
  }
  return loadPromise;
}
