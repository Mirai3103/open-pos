import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { CatalogView } from "@/features/catalog/components/catalog-view";
import { parseCatalogView, type CatalogViewKey } from "@/features/catalog/components/catalog-nav";
import { requireCapability } from "@/lib/guards";

export interface CatalogSearch {
  view?: CatalogViewKey;
  item?: string;
  group?: string;
}

export const Route = createFileRoute("/_app/manage/catalog")({
  validateSearch: (search: Record<string, unknown>): CatalogSearch => ({
    view: parseCatalogView(search.view),
    item: typeof search.item === "string" ? search.item : undefined,
    group: typeof search.group === "string" ? search.group : undefined,
  }),
  beforeLoad: () => requireCapability("catalog.administer_structure"),
  component: CatalogRoute,
});

function CatalogRoute() {
  const { view = "items", item, group } = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  return (
    <CatalogView
      view={view}
      initialItemId={item}
      initialGroupId={group}
      onViewChange={(next) => void navigate({ search: { view: next } })}
      onClearItem={() => void navigate({ search: { view }, replace: true })}
      onClearGroup={() => void navigate({ search: { view }, replace: true })}
      onOpenGroup={(groupId) => void navigate({ search: { view: "groups", group: groupId } })}
    />
  );
}
