import { appRecovery } from "./app-recovery";
import { createAppQueryClient } from "./recovery";

export const queryClient = createAppQueryClient(appRecovery);
