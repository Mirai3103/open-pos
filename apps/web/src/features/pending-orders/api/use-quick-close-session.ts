import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  getGetSalesCompletedSalesQueryKey,
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
  usePostSalesServiceSessionsIdClose,
} from "@/api/generated/endpoints/sales/sales";
import type { SalesCompletedSaleResponse } from "@/api/generated/models";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import { isConflictError, unwrap } from "@/lib/unwrap";

export type QuickCloseResult =
  | { ok: true; sale: SalesCompletedSaleResponse }
  | { ok: false; message: string; error: unknown };

export function useQuickCloseSession(): {
  closeSession: (sessionId: string) => Promise<QuickCloseResult>;
  closingSessionId: string | null;
} {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsIdClose();
  const requestIdsRef = React.useRef<Map<string, string>>(new Map());
  const [closingSessionId, setClosingSessionId] = React.useState<string | null>(null);
  const closingRef = React.useRef<string | null>(null);

  const closeSession = React.useCallback(
    async (sessionId: string): Promise<QuickCloseResult> => {
      if (!sessionId || closingRef.current !== null) {
        return {
          ok: false,
          message: "Đang hoàn tất đơn khác, vui lòng chờ giây lát.",
          error: null,
        };
      }

      let requestId = requestIdsRef.current.get(sessionId);
      if (!requestId) {
        requestId = newRequestId();
        requestIdsRef.current.set(sessionId, requestId);
      }

      closingRef.current = sessionId;
      setClosingSessionId(sessionId);

      try {
        const res = await mutation.mutateAsync({
          id: sessionId,
          data: { request_id: requestId },
        });
        const sale = unwrap(res);
        requestIdsRef.current.delete(sessionId);
        void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
        void queryClient.invalidateQueries({
          queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
        });
        void queryClient.invalidateQueries({ queryKey: getGetSalesCompletedSalesQueryKey() });
        playSuccessChirp();
        return { ok: true, sale };
      } catch (err) {
        playErrorBuzz();
        if (isConflictError(err)) {
          void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
          void queryClient.invalidateQueries({
            queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
          });
        }
        return { ok: false, message: messageForError(err), error: err };
      } finally {
        closingRef.current = null;
        setClosingSessionId(null);
      }
    },
    [mutation, queryClient],
  );

  return { closeSession, closingSessionId };
}
