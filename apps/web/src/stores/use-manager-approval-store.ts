import { create } from "zustand";

export interface ManagerApprovalRequest {
  title: string;
  description: string;
  confirmLabel?: string;
}

export interface ManagerApprovalCredentials {
  approverLoginCode: string;
  managerPin: string;
}

export type ManagerApprovalOutcome =
  | { status: "approved"; credentials: ManagerApprovalCredentials }
  | { status: "cancelled" }
  | { status: "superseded" };

export interface ManagerApprovalState {
  isOpen: boolean;
  request: ManagerApprovalRequest | null;
  resolve: ((outcome: ManagerApprovalOutcome) => void) | null;
  promptApproval: (request: ManagerApprovalRequest) => Promise<ManagerApprovalOutcome>;
  confirm: (creds: ManagerApprovalCredentials) => void;
  cancel: () => void;
}

export const useManagerApprovalStore = create<ManagerApprovalState>((set, get) => ({
  isOpen: false,
  request: null,
  resolve: null,

  promptApproval: (request) => {
    const { resolve: existingResolve } = get();
    existingResolve?.({ status: "superseded" });
    return new Promise<ManagerApprovalOutcome>((resolve) => {
      set({
        isOpen: true,
        request,
        resolve,
      });
    });
  },

  confirm: (creds) => {
    const { resolve } = get();
    resolve?.({ status: "approved", credentials: creds });
    set({ isOpen: false, request: null, resolve: null });
  },

  cancel: () => {
    const { resolve } = get();
    resolve?.({ status: "cancelled" });
    set({ isOpen: false, request: null, resolve: null });
  },
}));
