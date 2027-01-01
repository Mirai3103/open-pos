import * as React from "react";
import { LogOut } from "lucide-react";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { PinPad } from "./pin-pad";
import { useSignOut, useUnlock } from "../api/use-auth";
import { useSessionStore } from "@/stores/use-session-store";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp, playTapChirp } from "@/lib/sound";
import { cn } from "@/lib/utils";
import { useKeypadHotkeys } from "@/hooks/use-keypad-hotkeys";

export function LockOverlay() {
  const [pin, setPin] = React.useState("");
  const [isShaking, setIsShaking] = React.useState(false);
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const unlock = useUnlock();
  const signOut = useSignOut();

  const submit = React.useCallback(() => {
    if (pin.length < 4 || unlock.isPending) return;
    unlock.mutate(pin, {
      onSuccess: () => {
        playSuccessChirp();
        setPin("");
      },
      onError: () => {
        playErrorBuzz();
        setIsShaking(true);
        setTimeout(() => {
          setIsShaking(false);
          setPin("");
        }, 700);
      },
    });
  }, [pin, unlock]);

  // Physical keyboard listener matching auth.html
  useKeypadHotkeys({
    onDigit: (digit) => {
      playTapChirp();
      setPin((prev) => (prev.length < 8 ? prev + digit : prev));
    },
    onBackspace: () => {
      playTapChirp();
      setPin((prev) => prev.slice(0, -1));
    },
    onClear: () => {
      playTapChirp();
      setPin("");
    },
    onSubmit: submit,
    enabled: !unlock.isPending,
  });


  const slotCount = Math.max(4, pin.length);

  return (
    <Modal
      labelledBy="lock-overlay-title"
      dismissible={false}
      overlayClassName="fixed inset-0 z-50 flex select-none items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs"
      panelClassName="relative flex max-h-[95vh] w-full max-w-md flex-col items-center overflow-y-auto rounded-3xl border border-border bg-card p-6 shadow-2xl transition-all duration-300 sm:max-w-lg sm:p-8"
    >
        {/* Top Accent Bar */}
        <div className="absolute inset-x-0 top-0 h-1.5 bg-primary" />

        {/* Header */}
        <div className="mb-4 flex flex-col items-center text-center">
          <BrandLogo variant="full" className="mb-3 size-24" />
          <h2 id="lock-overlay-title" className="font-display text-3xl font-semibold text-foreground">Khóa phiên trạm</h2>
          <p className="mt-1 text-xs font-normal text-muted-foreground sm:text-sm">
            {displayName ?? "Nhân viên"}
            {loginCode ? ` (${loginCode})` : ""}: Nhập mã PIN để tiếp tục ca làm việc
          </p>
        </div>

        {/* PIN Slots Display */}
        <div className="mb-4 flex w-full flex-col items-center">
          <div
            role="group"
            aria-label={`Đã nhập ${pin.length} trên 8 chữ số PIN`}
            className={cn(
              "flex items-center justify-center gap-2.5 p-2 transition-transform sm:gap-3.5",
              isShaking && "animate-pin-shake",
            )}
          >
            {Array.from({ length: slotCount }).map((_, i) => {
              const isFilled = i < pin.length;
              const isError = unlock.isError;
              return (
                <div
                  key={i}
                  className={cn(
                    "flex h-12 w-12 items-center justify-center rounded-2xl border-2 transition-all duration-200 shadow-xs sm:h-14 sm:w-14",
                    isError
                      ? "border-destructive bg-destructive-soft"
                      : isFilled
                        ? "border-primary bg-primary-soft"
                        : "border-border bg-muted/40",
                  )}
                >
                  <div
                    className={cn(
                      "rounded-full transition-all duration-200",
                      isError
                        ? "size-4 bg-destructive ring-4 ring-destructive/20"
                        : isFilled
                          ? "size-4 bg-primary ring-4 ring-primary/20 animate-pop-in"
                          : "size-3 bg-muted-foreground/40",
                    )}
                  />
                </div>
              );
            })}
          </div>

          {/* Feedback & Status Message */}
          <div role="status" aria-live="polite" className="mt-2 flex h-5 items-center justify-center text-center font-mono text-xs font-medium">
            {unlock.isPending ? (
              <span className="font-semibold text-primary">
                Đang xác thực mở khóa...
              </span>
            ) : unlock.isError ? (
              <span role="alert" className="font-bold text-destructive">
                {messageForError(unlock.error)}
              </span>
            ) : pin.length > 0 ? (
              <span className="text-muted-foreground">Đang nhập ({pin.length}/8)...</span>
            ) : (
              <span className="text-muted-foreground">Nhập mã PIN của bạn</span>
            )}
          </div>
        </div>

        {/* Large Tactile Numpad */}
        <PinPad value={pin} onChange={setPin} maxLength={8} disabled={unlock.isPending} />

        {/* Unlock Action Button */}
        <Button
          type="button"
          disabled={pin.length < 4 || unlock.isPending}
          onClick={submit}
          className="mt-4 h-12 w-full max-w-[340px] rounded-xl bg-primary font-sans text-base font-bold text-primary-foreground shadow-xs transition hover:bg-primary-hover active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-40 sm:max-w-[360px]"
        >
          {unlock.isPending ? "Đang mở khóa..." : "Mở khóa phiên trạm"}
        </Button>

        {/* Sign Out Option */}
        <div className="mt-4 w-full border-t border-border pt-3 text-center">
          <Button
            variant="ghost"
            className="h-12 min-h-[48px] text-xs font-semibold text-muted-foreground hover:text-foreground"
            disabled={signOut.isPending}
            onClick={() => {
              playTapChirp();
              signOut.mutate();
            }}
          >
            <LogOut className="mr-1.5 size-4" />
            Đăng xuất khỏi thiết bị này
          </Button>
        </div>
    </Modal>
  );
}
