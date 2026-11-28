export const RECIPES_VIEWS = ["costing", "report"] as const;

export type RecipesViewKey = (typeof RECIPES_VIEWS)[number];

export const RECIPES_VIEW_LABEL: Record<RecipesViewKey, string> = {
  costing: "Giá vốn thực đơn",
  report: "Báo cáo lãi gộp",
};

export function parseRecipesView(value: unknown): RecipesViewKey {
  return RECIPES_VIEWS.includes(value as RecipesViewKey) ? (value as RecipesViewKey) : "costing";
}
