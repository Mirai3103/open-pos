import { createFileRoute } from "@tanstack/react-router";
import { SettingsView } from "@/features/settings/components/settings-view";
import { FEATURES_ADMIN_CAPABILITY } from "@/features/store-features/lib/store-features";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/settings")({
  beforeLoad: () => requireCapability(FEATURES_ADMIN_CAPABILITY),
  component: () => <SettingsView storeWide />,
});
