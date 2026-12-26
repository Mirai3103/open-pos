import { createFileRoute } from "@tanstack/react-router";
import { ProductsView } from "@/features/reports/components/products-view";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports/products")({
  beforeLoad: () => requireCapability("reports.view"),
  component: ProductsView,
});
