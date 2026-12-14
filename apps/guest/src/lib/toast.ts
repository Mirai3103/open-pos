import { Toast } from "@base-ui/react/toast";

export const GUEST_TOAST_TIMEOUT_MS = 3200;

export const guestToastManager = Toast.createToastManager();

/** Enqueues a brief single-line status toast in the guest app viewport. */
export function showGuestToast(title: string) {
  guestToastManager.add({
    title,
    timeout: GUEST_TOAST_TIMEOUT_MS,
  });
}
