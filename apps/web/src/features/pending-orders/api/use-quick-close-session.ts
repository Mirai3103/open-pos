import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import { usePostSalesServiceSessionsIdClose } from "@/api/generated/endpoints/sales/sales";
import type { SalesCompletedSaleResponse } from "@/api/generated/models";
import { createServiceSessionClosure } from "@/features/pos/api/sales-session-command";
import { useRetryableRequestId, type CommandResult } from "@/lib/command";

export function useQuickCloseSession(): {
  closeSession: (sessionId: string) => Promise<CommandResult<SalesCompletedSaleResponse>>;
  closingSessionId: string | null;
} {
  const queryClient = useQueryClient();
  const { mutateAsync } = usePostSalesServiceSessionsIdClose();
  const requestIds = useRetryableRequestId();
  const [closingSessionId, setClosingSessionId] = React.useState<string | null>(null);
  const closingRef = React.useRef<string | null>(null);

  const closeSession = React.useCallback(
    async (sessionId: string): Promise<CommandResult<SalesCompletedSaleResponse>> => {
      if (!sessionId || closingRef.current !== null) {
        return {
          ok: false,
          code: "CLOSE_IN_PROGRESS",
          message: "Đang hoàn tất đơn khác, vui lòng chờ giây lát.",
          error: null,
        };
      }

      closingRef.current = sessionId;
      setClosingSessionId(sessionId);
      try {
        const close = createServiceSessionClosure({
          client: queryClient,
          send: (id, command) => mutateAsync({ id, data: command }),
          requestIds,
        });
        return await close(sessionId);
      } finally {
        closingRef.current = null;
        setClosingSessionId(null);
      }
    },
    [mutateAsync, queryClient, requestIds],
  );

  return { closeSession, closingSessionId };
}
