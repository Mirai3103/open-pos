import type { ReactElement } from "react";
import { useRouter } from "@tanstack/react-router";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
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
    <Dialog open={changeDialogOpen} onOpenChange={(open) => (!open ? closeChangeDialog() : undefined)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Đổi địa chỉ máy chủ POS</DialogTitle>
          <DialogDescription>
            Sau khi đổi máy chủ, phiên đăng nhập hiện tại sẽ được đăng xuất để kết nối lại với máy chủ mới.
          </DialogDescription>
        </DialogHeader>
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
      </DialogContent>
    </Dialog>
  );
}
