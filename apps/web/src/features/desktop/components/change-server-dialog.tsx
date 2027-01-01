import type { ReactElement } from "react";
import { useRouter } from "@tanstack/react-router";
import { Modal } from "@/components/ui/modal";
import { ServerUrlForm } from "./server-url-form";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { useSessionStore } from "@/stores/use-session-store";
import { queryClient } from "@/lib/query-client";
import { resetSessionHydration } from "@/lib/guards";

export function ChangeServerDialog(): ReactElement | null {
  const router = useRouter();
  const { isDesktop, serverUrl, changeDialogOpen, setConfig, closeChangeDialog } = useDesktopStore();

  if (!isDesktop) return null;

  return (
    <Modal
      open={changeDialogOpen}
      onClose={closeChangeDialog}
      labelledBy="change-server-title"
      describedBy="change-server-desc"
      panelClassName="flex max-h-[90vh] w-full max-w-lg flex-col gap-4 overflow-y-auto rounded-2xl border border-border bg-card p-5 shadow-modal"
    >
      <div className="flex flex-col gap-1.5">
        <h2 id="change-server-title" className="text-base font-bold text-foreground">
          Đổi địa chỉ máy chủ POS
        </h2>
        <p id="change-server-desc" className="text-xs text-muted-foreground">
          Sau khi đổi máy chủ, phiên đăng nhập hiện tại sẽ được đăng xuất để kết nối lại với máy chủ mới.
        </p>
      </div>
      <ServerUrlForm
        initialUrl={serverUrl}
        submitLabel="Lưu & Chuyển máy chủ"
        onCancel={closeChangeDialog}
        onSaved={(cfg) => {
          setConfig(cfg);
          closeChangeDialog();
          useSessionStore.getState().clear();
          resetSessionHydration();
          queryClient.clear();
          void router.navigate({ to: "/auth/login" });
        }}
      />
    </Modal>
  );
}
