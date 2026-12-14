import type { ReactElement } from "react";
import { useRouter } from "@tanstack/react-router";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ServerUrlForm } from "./server-url-form";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { useSessionStore } from "@/stores/use-session-store";
import { queryClient } from "@/lib/query-client";
import { resetSessionHydration } from "@/lib/guards";

export function DesktopServerSetup(): ReactElement {
  const router = useRouter();
  const setConfig = useDesktopStore((s) => s.setConfig);

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <Card className="w-full max-w-lg">
        <CardHeader>
          <CardTitle className="font-display text-2xl">Kết nối máy chủ Open POS</CardTitle>
          <CardDescription>
            Nhập địa chỉ mạng LAN của máy chủ POS trong quán (ví dụ <span className="font-mono">http://192.168.1.50:8080</span>).
            Bạn có thể thay đổi lại bất cứ lúc nào trong mục Cài đặt.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ServerUrlForm
            submitLabel="Lưu & Kết nối"
            onSaved={(cfg) => {
              setConfig(cfg);
              useSessionStore.getState().clear();
              resetSessionHydration();
              queryClient.clear();
              void router.navigate({ to: "/auth/login" });
            }}
          />
        </CardContent>
      </Card>
    </div>
  );
}
