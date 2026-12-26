import { createPortal } from "react-dom";
import { AlertCircle } from "lucide-react";

export interface ErrorToastProps {
  message: string | null;
  onDismiss: () => void;
  /** "info" is for a neutral notice, such as following a merged table; the default is a failure. */
  tone?: "error" | "info";
}

export function ErrorToast({ message, onDismiss, tone = "error" }: ErrorToastProps) {
  if (!message) return null;
  const isInfo = tone === "info";
  const toast = (
    <div
      role={isInfo ? "status" : "alert"}
      className={`pointer-events-auto fixed bottom-4 left-1/2 -translate-x-1/2 z-[60] flex items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-bold shadow-lg animate-in fade-in slide-in-from-bottom-2 ${
        isInfo ? "bg-foreground text-background" : "bg-destructive text-destructive-foreground"
      }`}
    >
      <AlertCircle className="h-4 w-4 shrink-0" />
      <span>{message}</span>
      <button
        type="button"
        onClick={onDismiss}
        className="ml-2 opacity-80 hover:opacity-100 underline min-h-[48px] px-2 flex items-center"
      >
        Đóng
      </button>
    </div>
  );

  // Portal above modal/sheet overlays (which portal to document.body at z-50).
  if (typeof document !== "undefined" && document.body) {
    return createPortal(toast, document.body);
  }
  return toast;
}
