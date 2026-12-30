import * as React from "react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { isDineIn } from "../lib/dine-in";
import { mergeCandidates, type MergeCandidate } from "../lib/session-actions";
import { useActiveSessions } from "./use-pos";
import { useSessionActions } from "./use-session-actions";
import {
  createSessionCorrections,
  type SessionCorrections,
  type SessionCorrectionsCommands,
  type SessionCorrectionsEffects,
  type SessionCorrectionsPrintPort,
  type SessionCorrectionsState,
} from "./session-corrections";

export interface UseSessionCorrectionsOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  sendError: string | null;
  clearSession: () => void;
  leaveToFloor: () => void;
  switchSession: (sessionId: string) => void;
  clearSendError: () => void;
  onError: (message: string) => void;
  print: SessionCorrectionsPrintPort;
}

export type SessionCorrectionsFlow = SessionCorrectionsState &
  Omit<SessionCorrections, "getState" | "subscribe" | "sync"> & {
    mergeCandidates: MergeCandidate[];
  };

/**
 * Thin React adapter over the framework-free Session Corrections workflow:
 * `useSessionActions` supplies the Sales command port (request ids + cache
 * reconciliation from #101), the caller supplies effects and the Print port,
 * and `useActiveSessions` polls fresh merge candidates while Gộp bàn is open.
 */
export function useSessionCorrections(
  options: UseSessionCorrectionsOptions,
): SessionCorrectionsFlow {
  const actions = useSessionActions(options.activeSessionId ?? "");

  const buildCommands = (): SessionCorrectionsCommands => ({
    abandon: (reason) => actions.abandon(reason),
    clearDraft: () => actions.clearDraft(),
    withdrawRound: (reason, note) => actions.withdrawRound(reason, note),
    cancelUnit: (unitId, reason, note) => actions.cancelUnit(unitId, reason, note),
    merge: (intoSessionId) => actions.merge(intoSessionId),
  });

  const buildEffects = (): SessionCorrectionsEffects => ({
    clearSession: () => options.clearSession(),
    leaveToFloor: () => options.leaveToFloor(),
    switchSession: (sessionId) => options.switchSession(sessionId),
    clearSendError: () => options.clearSendError(),
    onError: (message) => options.onError(message),
  });

  const [bridge] = React.useState(() => {
    const commands = buildCommands();
    const effects = buildEffects();
    const print: SessionCorrectionsPrintPort = { ...options.print };
    const corrections = createSessionCorrections({
      context: {
        activeSessionId: options.activeSessionId,
        session: options.session,
        sendError: options.sendError,
      },
      commands,
      effects,
      print,
    });
    return { corrections, commands, effects, print };
  });

  React.useEffect(() => {
    Object.assign(bridge.commands, buildCommands());
    Object.assign(bridge.effects, buildEffects());
    Object.assign(bridge.print, options.print);
  });

  React.useEffect(() => {
    bridge.corrections.sync({
      activeSessionId: options.activeSessionId,
      session: options.session,
      sendError: options.sendError,
    });
  }, [bridge.corrections, options.activeSessionId, options.session, options.sendError]);

  const state = React.useSyncExternalStore(
    bridge.corrections.subscribe,
    bridge.corrections.getState,
  );
  const activeSessions = useActiveSessions(state.mergeOpen);
  const candidates =
    options.session && isDineIn(options.session)
      ? mergeCandidates(options.session, activeSessions.data ?? [])
      : [];

  return {
    ...state,
    mergeCandidates: candidates,
    requestCancel: bridge.corrections.requestCancel,
    dismissCancel: bridge.corrections.dismissCancel,
    confirmCancel: bridge.corrections.confirmCancel,
    requestWithdraw: bridge.corrections.requestWithdraw,
    dismissWithdraw: bridge.corrections.dismissWithdraw,
    confirmWithdraw: bridge.corrections.confirmWithdraw,
    requestCancelUnit: bridge.corrections.requestCancelUnit,
    dismissCancelUnit: bridge.corrections.dismissCancelUnit,
    confirmCancelUnit: bridge.corrections.confirmCancelUnit,
    openMerge: bridge.corrections.openMerge,
    closeMerge: bridge.corrections.closeMerge,
    confirmMerge: bridge.corrections.confirmMerge,
    openChangeTables: bridge.corrections.openChangeTables,
    closeChangeTables: bridge.corrections.closeChangeTables,
    changeTablesOpened: bridge.corrections.changeTablesOpened,
  };
}
