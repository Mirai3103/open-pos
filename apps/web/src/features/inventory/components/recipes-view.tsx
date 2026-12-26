import type { ReactElement } from "react";
import { CostingView } from "./costing-view";

/** Công thức & Giá vốn: menu costing view. Gross profit reports live under /manage/reports/gross-profit. */
export function RecipesRouteView(): ReactElement {
  return <CostingView />;
}
