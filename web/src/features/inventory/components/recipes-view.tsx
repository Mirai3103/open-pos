import { getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { cn } from "@/lib/utils";
import { RECIPES_VIEWS, RECIPES_VIEW_LABEL, type RecipesViewKey } from "../lib/recipes-view";
import { CostingView } from "./costing-view";
import { GrossProfitReport } from "./gross-profit-report";

/** Công thức & Giá vốn: the menu costing, or the gross-profit report. */
export function RecipesView({ view, onViewChange }: { view: RecipesViewKey; onViewChange: (v: RecipesViewKey) => void }): ReactElement {
  return (
    <div className="space-y-4">
      <div role="group" aria-label="Chế độ xem" className="inline-flex rounded-xl border border-slate-200 bg-card p-1 dark:border-border">
        {RECIPES_VIEWS.map((v) => (
          <button
            key={v}
            type="button"
            aria-pressed={view === v}
            onClick={() => onViewChange(v)}
            className={cn(
              "min-h-[48px] rounded-lg px-4 text-sm font-bold",
              view === v ? "bg-emerald-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-muted-foreground dark:hover:bg-muted",
            )}
          >
            {RECIPES_VIEW_LABEL[v]}
          </button>
        ))}
      </div>
      {view === "report" ? <GrossProfitReport /> : <CostingView />}
    </div>
  );
}

const recipesRoute = getRouteApi("/_app/manage/recipes");

/** RecipesView bound to the `?view=` search param of the recipes route. */
export function RecipesRouteView(): ReactElement {
  const { view = "costing" } = recipesRoute.useSearch();
  const navigate = recipesRoute.useNavigate();
  return <RecipesView view={view} onViewChange={(next) => void navigate({ search: { view: next } })} />;
}
