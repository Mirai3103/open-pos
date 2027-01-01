import * as React from "react";
import { useNavigate } from "@tanstack/react-router";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { AuthHeader } from "./auth-header";
import { PinPad } from "./pin-pad";
import { useSignIn } from "../api/use-auth";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp, playTapChirp } from "@/lib/sound";
import { cn } from "@/lib/utils";
import { useKeypadHotkeys } from "@/hooks/use-keypad-hotkeys";

export function LoginView() {
  const storeName = useStoreName();
  const [loginCode, setLoginCode] = React.useState("");
  const [pin, setPin] = React.useState("");
  const [isShaking, setIsShaking] = React.useState(false);
  const navigate = useNavigate();
  const signIn = useSignIn();

  const canSubmit = loginCode.trim().length > 0 && pin.length >= 4 && !signIn.isPending;

  const submit = React.useCallback(() => {
    if (!canSubmit) return;
    signIn.mutate(
      { login_code: loginCode.trim(), pin },
      {
        onSuccess: () => {
          playSuccessChirp();
          setPin("");
          void navigate({ to: "/auth/workspace" });
        },
        onError: () => {
          playErrorBuzz();
          setIsShaking(true);
          setTimeout(() => {
            setIsShaking(false);
            setPin("");
          }, 700);
        },
      },
    );
  }, [canSubmit, loginCode, pin, signIn, navigate]);

  // Physical keyboard support matching docs/design-system/pos-cafe/pages/auth.html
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
    enabled: !signIn.isPending,
  });


  // Determine slot count (at least 4, up to pin length)
  const slotCount = Math.max(4, pin.length);

  return (
    <div className="flex min-h-full w-full flex-col bg-background font-sans select-none">
      {/* Top Bar matching auth.html */}
      <AuthHeader stationSubtitle="Đăng nhập PIN" />

      {/* Main Container */}
      <main className="flex flex-1 items-center justify-center px-3 py-2 sm:px-5 sm:py-3 md:px-8 [@media(max-height:660px)]:py-0">
        <div
          id="auth-card"
          className="relative flex w-full max-w-md flex-col items-center overflow-hidden rounded-3xl border border-border bg-card p-3 shadow-xl transition-all duration-300 sm:max-w-lg sm:p-4 [@media(max-height:660px)]:p-2"
        >
          {/* Top Accent Bar */}
          <div className="absolute inset-x-0 top-0 h-1.5 bg-primary" />

          {/* Standard Auth Header */}
          <div className="mb-2 flex flex-col items-center text-center [@media(max-height:660px)]:mb-0">
            <span aria-hidden="true" className="flex shrink-0 [@media(max-height:860px)]:hidden">
              <BrandLogo variant="full" className="mb-2 size-20" />
            </span>
            <h1 className="sr-only" id="auth-title">{storeName}</h1>
            <p className="mt-1 text-xs font-normal text-muted-foreground sm:text-sm [@media(max-height:660px)]:hidden" id="auth-subtitle">
              Đăng nhập ca làm việc hoặc mở khóa phiên trạm
            </p>
          </div>

          {/* Staff Login Code input */}
          <div className="mb-2 w-full max-w-[340px] sm:max-w-[360px] [@media(max-height:660px)]:mb-1">
            <div className="mb-1.5 flex items-center justify-between px-1">
              <label htmlFor="login-code" className="text-2xs font-bold uppercase tracking-wider text-muted-foreground">
                Mã nhân viên:
              </label>
              <span className="font-mono text-3xs text-muted-foreground">Ví dụ: QL01, TN01</span>
            </div>
            <Input
              id="login-code"
              value={loginCode}
              onChange={(e) => setLoginCode(e.target.value.toUpperCase())}
              maxLength={24}
              placeholder="Mã nhân viên (QL01)"
              className="h-12 rounded-xl border border-border bg-muted/40 text-center font-mono text-base font-bold tracking-widest uppercase text-foreground focus:border-primary focus:bg-card focus-visible:ring-2 focus-visible:ring-ring"
              aria-label="Mã nhân viên"
            />
          </div>

          {/* PIN Display: Masked Slots with pop-in & shake */}
          <div className="mb-2 flex w-full flex-col items-center [@media(max-height:660px)]:mb-0">
            <div
              role="group"
              aria-label={`Đã nhập ${pin.length} trên 8 chữ số PIN`}
              className={cn(
                "flex items-center justify-center gap-2.5 p-1.5 transition-transform sm:gap-3.5",
                isShaking && "animate-pin-shake",
              )}
            >
              {Array.from({ length: slotCount }).map((_, i) => {
                const isFilled = i < pin.length;
                const isError = signIn.isError;
                return (
                  <div
                    key={i}
                    className={cn(
                      "flex h-12 w-12 items-center justify-center rounded-2xl border-2 transition-all duration-200 shadow-xs",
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
            <div role="status" aria-live="polite" className="mt-1.5 flex h-5 items-center justify-center text-center font-mono text-xs font-medium [@media(max-height:660px)]:mt-0.5 [@media(max-height:660px)]:h-4">
              {signIn.isPending ? (
                <span className="font-semibold text-primary">
                  Đang xác thực thông tin...
                </span>
              ) : signIn.isError ? (
                <span role="alert" className="font-bold text-destructive">
                  {messageForError(signIn.error)}
                </span>
              ) : pin.length > 0 ? (
                <span className="text-muted-foreground">Đang nhập ({pin.length}/8)...</span>
              ) : (
                <span className="text-muted-foreground">Nhập mã PIN 4 chữ số của bạn</span>
              )}
            </div>
          </div>

          {/* Large Tactile Numpad */}
          <PinPad value={pin} onChange={setPin} maxLength={8} disabled={signIn.isPending} />

          {/* Submit Action Button */}
          <Button
            type="button"
            disabled={!canSubmit}
            onClick={submit}
            className="mt-2 h-12 w-full max-w-[340px] rounded-xl bg-primary font-sans text-base font-bold text-primary-foreground shadow-xs transition hover:bg-primary-hover active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-40 sm:max-w-[360px] [@media(max-height:660px)]:mt-1"
          >
            {signIn.isPending ? "Đang xác thực..." : "Vào ca làm việc"}
          </Button>
        </div>
      </main>
    </div>
  );
}
