import { createFileRoute } from "@tanstack/react-router";
import { AvailabilityView } from "@/features/manage/components/availability-view";
import { ALL_SCOPE } from "@/features/manage/lib/availability";
import { requireCapability } from "@/lib/guards";

export interface AvailabilitySearch {
  q?: string;
  scope?: string;
  onlyUnavailable?: boolean;
}

export const Route = createFileRoute("/_app/manage/availability")({
  validateSearch: (search: Record<string, unknown>): AvailabilitySearch => ({
    q: typeof search.q === "string" ? search.q : undefined,
    scope: typeof search.scope === "string" ? search.scope : undefined,
    onlyUnavailable:
      search.onlyUnavailable === true || search.onlyUnavailable === "true" ? true : undefined,
  }),
  beforeLoad: () => requireCapability("catalog.manage_availability"),
  component: AvailabilityRoute,
});

function AvailabilityRoute() {
  const search = Route.useSearch();
  return (
    <AvailabilityView
      initialFilter={{
        query: search.q ?? "",
        scope: search.scope ?? ALL_SCOPE,
        onlyUnavailable: search.onlyUnavailable ?? false,
      }}
    />
  );
}
