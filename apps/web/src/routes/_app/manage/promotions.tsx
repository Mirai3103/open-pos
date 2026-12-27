import { createFileRoute } from "@tanstack/react-router";
import { PromotionsView } from "@/features/promotions/components/promotions-view";
import { PROMOTIONS_CAPABILITY } from "@/features/promotions/lib/promotion-form";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/promotions")({
  beforeLoad: () => requireCapability(PROMOTIONS_CAPABILITY),
  component: PromotionsView,
});
