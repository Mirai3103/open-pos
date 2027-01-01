import * as React from "react";
import { ChefHat, LogOut, ShieldCheck, ShoppingCart } from "lucide-react";
import { useNavigate } from "@tanstack/react-router";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { AuthHeader } from "./auth-header";
import { useDeclareWorkspace, useSignOut } from "../api/use-auth";
import { useStoreFeatures } from "@/features/store-features/api/use-store-features";
import { isKdsEnabled } from "@/features/store-features/lib/store-features";
import { rememberedWorkspace, useSessionStore, type Workspace } from "@/stores/use-session-store";
import { messageForError } from "@/lib/error-messages";
import { playSuccessChirp, playTapChirp } from "@/lib/sound";
import { cn } from "@/lib/utils";

interface WorkspaceChoice {
  value: Workspace;
  label: string;
  subLabel: string;
  hint: string;
  icon: typeof ShoppingCart;
}

const CHOICES: WorkspaceChoice[] = [
  {
    value: "cashier",
    label: "Quầy thu ngân",
    subLabel: "Order & Thanh toán",
    hint: "Tự khóa sau 5 phút",
    icon: ShoppingCart,
  },
  {
    value: "preparation",
    label: "Pha chế KDS",
    subLabel: "Màn hình Barista",
    hint: "Tự khóa sau 15 phút",
    icon: ChefHat,
  },
  {
    value: "manager",
    label: "Quản lý Ca",
    subLabel: "Báo cáo & Tiền",
    hint: "Tự khóa sau 5 phút",
    icon: ShieldCheck,
  },
];

export function WorkspacePicker() {
  const navigate = useNavigate();
  const declare = useDeclareWorkspace();
  const signOut = useSignOut();
  const displayName = useSessionStore((s) => s.displayName);
  const capabilities = useSessionStore((s) => s.capabilities);
  const roles = useSessionStore((s) => s.roles);
  const { map: featureMap } = useStoreFeatures();
  const kdsEnabled = isKdsEnabled(featureMap);
  const canPrepare = capabilities.includes("preparation.operate");
  const visibleChoices = CHOICES.filter((choice) => {
    if (choice.value === "preparation") return kdsEnabled && canPrepare;
    if (choice.value === "cashier") return capabilities.includes("sales.operate");
    if (choice.value === "manager") return roles.includes("MANAGER");
    return false;
  });

  const remembered = rememberedWorkspace();
  const [selected, setSelected] = React.useState<Workspace>(remembered ?? "cashier");
  const effectiveSelected = visibleChoices.some((c) => c.value === selected)
    ? selected
    : (visibleChoices[0]?.value ?? null);

  const choose = (workspace: Workspace) => {
    playTapChirp();
    setSelected(workspace);
  };

  const confirm = () => {
    if (!effectiveSelected) return;
    declare.mutate(effectiveSelected, {
      onSuccess: () => {
        playSuccessChirp();
        void navigate({ to: "/" });
      },
    });
  };

  return (
    <div className="flex min-h-full w-full flex-col bg-background font-sans select-none">
      <AuthHeader stationSubtitle="Chọn trạm làm việc" />

      <main className="flex flex-1 items-center justify-center p-4 sm:p-6 md:p-8">
        <div
          id="auth-card"
          className="relative flex w-full max-w-md flex-col items-center overflow-hidden rounded-3xl border border-border bg-card p-6 shadow-xl transition-all duration-300 sm:max-w-lg sm:p-8"
        >
          {/* Top Accent Bar */}
          <div className="absolute inset-x-0 top-0 h-1.5 bg-primary" />

          {/* Header */}
          <div className="mb-6 flex flex-col items-center text-center">
            <BrandLogo variant="full" className="mb-3 size-24" />
            <h1 className="font-display text-3xl font-semibold text-foreground">
              Chào {displayName ?? "bạn"}!
            </h1>
            <p className="mt-1 text-xs font-normal text-muted-foreground sm:text-sm">
              Chọn trạm làm việc cho phiên này. Khu vực quyết định thời gian tự khóa màn hình.
            </p>
          </div>

          {/* Workspace Chips */}
          <div className="mb-6 flex w-full flex-col gap-3">
            {visibleChoices.length > 0 ? (
              <>
                <div className="flex items-center justify-between px-1">
                  <span className="text-2xs font-bold uppercase tracking-wider text-muted-foreground">
                    Khu vực phân bổ:
                  </span>
                  <span className="font-mono text-3xs text-muted-foreground">Chọn 1 trạm</span>
                </div>

                <div role="group" aria-label="Chọn trạm làm việc" className="grid w-full grid-cols-1 gap-2.5">
                  {visibleChoices.map(({ value, label, subLabel, hint, icon: Icon }) => {
                    const isSelected = value === effectiveSelected;
                    return (
                      <button
                        key={value}
                        type="button"
                        aria-pressed={isSelected}
                        onClick={() => choose(value)}
                        className={cn(
                          "flex min-h-[56px] cursor-pointer select-none items-center justify-between gap-3 rounded-2xl border p-3 text-left transition outline-none focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.99]",
                          isSelected
                            ? "border-primary bg-primary-soft text-foreground ring-2 ring-primary shadow-xs"
                            : "border-border bg-card text-foreground shadow-2xs hover:bg-muted/70",
                        )}
                      >
                        <div className="flex items-center gap-3">
                          <div
                            className={cn(
                              "flex h-9 w-9 shrink-0 items-center justify-center rounded-xl shadow-2xs transition",
                              isSelected
                                ? "bg-primary text-primary-foreground"
                                : "bg-muted text-muted-foreground",
                            )}
                          >
                            <Icon className="size-5" />
                          </div>
                          <div className="flex flex-col">
                            <span className="text-sm font-bold leading-tight">{label}</span>
                            <span className="text-xs text-muted-foreground">{subLabel}</span>
                          </div>
                        </div>
                        <span
                          className={cn(
                            "rounded-lg px-2 py-0.5 font-mono text-2xs font-medium",
                            isSelected
                              ? "bg-primary/15 text-primary"
                              : "bg-muted text-muted-foreground",
                          )}
                        >
                          {hint}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </>
            ) : !kdsEnabled && canPrepare ? (
              <div
                role="alert"
                className="rounded-2xl border border-warning/40 bg-warning/10 p-4 text-center text-sm text-foreground"
              >
                <p className="font-semibold">Bếp KDS hiện đang tắt cho toàn cửa hàng.</p>
                <p className="mt-1 text-xs text-muted-foreground">
                  Tài khoản của bạn hiện chỉ có quyền Pha chế nên chưa có trạm làm việc khả dụng. Vui lòng liên hệ Quản lý để bật lại Bếp KDS hoặc cấp thêm quyền.
                </p>
              </div>
            ) : (
              <div
                role="alert"
                className="rounded-2xl border border-warning/40 bg-warning/10 p-4 text-center text-sm text-foreground"
              >
                <p className="font-semibold">Chưa có trạm làm việc khả dụng.</p>
                <p className="mt-1 text-xs text-muted-foreground">
                  Tài khoản của bạn hiện chưa được cấp quyền vào trạm làm việc nào. Vui lòng liên hệ Quản lý để được hỗ trợ.
                </p>
              </div>
            )}
          </div>

          {/* Confirm Button */}
          <Button
            type="button"
            disabled={declare.isPending || effectiveSelected === null}
            onClick={confirm}
            className="h-12 w-full rounded-xl bg-primary font-sans text-base font-bold text-primary-foreground shadow-xs transition hover:bg-primary-hover active:scale-[0.98]"
          >
            {declare.isPending ? "Đang lưu cấu hình..." : "Xác nhận vào trạm làm việc"}
          </Button>

          <Button
            type="button"
            variant="ghost"
            disabled={signOut.isPending}
            onClick={() =>
              signOut.mutate(undefined, {
                onSettled: () => void navigate({ to: "/auth/login" }),
              })
            }
            className="mt-2 h-12 min-h-[48px] w-full rounded-xl font-sans text-sm font-semibold text-muted-foreground hover:text-foreground"
          >
            <LogOut aria-hidden className="mr-1.5 size-4" />
            <span>{signOut.isPending ? "Đang đăng xuất..." : "Đăng xuất"}</span>
          </Button>

          {declare.isError && (
            <p role="alert" className="mt-3 text-center text-sm font-semibold text-destructive">
              {messageForError(declare.error)}
            </p>
          )}
        </div>
      </main>
    </div>
  );
}
