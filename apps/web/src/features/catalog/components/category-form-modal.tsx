// apps/web/src/features/catalog/components/category-form-modal.tsx
import type { ReactElement } from "react";
import { useStoreFeatures } from "@/features/store-features/api/use-store-features";
import {
  CUP_LABEL_PRINTING_FEATURE,
  isFeatureOn,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
} from "@/features/store-features/lib/store-features";
import { useCategoryEditor } from "../api/use-catalog-editor";
import { useActiveStations } from "../api/use-stations";
import type { CatalogModel, CatCategory, CatRetiredGroup } from "../lib/catalog-model";
import { CategoryFormPanel } from "./category-form-panel";
import { RetireDialog } from "./retire-dialog";

export interface CategoryFormModalProps {
  snapshot: CatCategory | null;
  model: CatalogModel;
  onClose: () => void;
  onCreated: (categoryId: string) => void;
  onSaved: (message: string) => void;
}

export function CategoryFormModal({ snapshot, model, onClose, onCreated, onSaved }: CategoryFormModalProps): ReactElement {
  const { map: featureMap } = useStoreFeatures();
  const features = {
    preparationStations: isFeatureOn(featureMap, PREPARATION_STATIONS_FEATURE),
    kitchenTicketPrinting: isFeatureOn(featureMap, KITCHEN_TICKET_PRINTING_FEATURE),
    cupLabelPrinting: isFeatureOn(featureMap, CUP_LABEL_PRINTING_FEATURE),
  };
  const { stations } = useActiveStations({ enabled: features.preparationStations });
  const { editor, state } = useCategoryEditor({
    snapshot,
    model,
    preparationStationsEnabled: features.preparationStations,
    onClose,
    onCreated,
    onSaved,
  });
  const retiredById = new Map(model.retiredGroups.map((g) => [g.id, g]));
  const retiredGroups = snapshot
    ? snapshot.retiredGroupIds
        .map((id) => retiredById.get(id))
        .filter((g): g is CatRetiredGroup => Boolean(g))
    : [];

  return (
    <>
      <CategoryFormPanel
        form={state.form}
        errors={state.errors}
        isEdit={snapshot !== null}
        busy={state.saving || state.retiring !== null}
        results={state.results}
        groups={model.groups}
        retiredGroups={retiredGroups}
        onDetachRetiredGroup={(id, name) => void editor.detachRetiredGroup(id, name)}
        stations={stations}
        currentStationName={snapshot?.stationName ?? null}
        features={features}
        onChange={editor.setForm}
        onSave={() => void editor.save()}
        onClose={onClose}
        onRetire={snapshot ? () => editor.setRetiring({ kind: "category" }) : undefined}
      />
      <RetireDialog
        open={state.retiring !== null}
        name={snapshot?.name ?? ""}
        onClose={() => editor.setRetiring(null)}
        onConfirm={(retirement) => editor.confirmRetire(retirement)}
      />
    </>
  );
}
