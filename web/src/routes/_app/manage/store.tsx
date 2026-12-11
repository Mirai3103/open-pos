import { createFileRoute } from "@tanstack/react-router";
import { StoreProfileView } from "@/features/store/components/store-profile-view";
import { STORE_CAPABILITY } from "@/features/store/lib/store-form";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/store")({
  beforeLoad: () => requireCapability(STORE_CAPABILITY),
  component: StoreProfileView,
});
