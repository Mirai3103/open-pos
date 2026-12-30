import { fetchSessionState } from "@/features/auth/api/use-auth";
import { setTransportFailureHandler } from "./api-client";
import { createRecovery } from "./recovery";

export const appRecovery = createRecovery({
  probeSession: fetchSessionState,
  schedule: (fn, ms) => {
    setTimeout(fn, ms);
  },
});

setTransportFailureHandler(({ error, url }) => appRecovery.handleTransportError(error, { url }));
