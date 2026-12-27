// apps/web/src/features/catalog/components/category-form-modal.tsx
import { useState, type ReactElement } from "react";
import { useStoreFeatures } from "@/features/store-features/api/use-store-features";
import {
  CUP_LABEL_PRINTING_FEATURE,
  isFeatureOn,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
} from "@/features/store-features/lib/store-features";
import { playErrorBuzz } from "@/lib/sound";
import { useCatalogSave, useRetireEntity } from "../api/use-catalog-admin";
import { useActiveStations } from "../api/use-stations";
import type { CatalogModel, CatCategory, CatRetiredGroup } from "../lib/catalog-model";
import { categoryFormFrom, forgetCategoryGroup } from "../lib/forms";
import { planCategorySave, planDetachRetiredGroupFromCategory } from "../lib/save-plan";
import { hasErrors, validateCategoryForm, type FieldErrors } from "../lib/validation";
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
  const [form, setForm] = useState(() => categoryFormFrom(snapshot, model.categories));
  const [errors, setErrors] = useState<FieldErrors>({});
  const [retiring, setRetiring] = useState(false);
  const { map: featureMap } = useStoreFeatures();
  const features = {
    preparationStations: isFeatureOn(featureMap, PREPARATION_STATIONS_FEATURE),
    kitchenTicketPrinting: isFeatureOn(featureMap, KITCHEN_TICKET_PRINTING_FEATURE),
    cupLabelPrinting: isFeatureOn(featureMap, CUP_LABEL_PRINTING_FEATURE),
  };
  const { stations } = useActiveStations({ enabled: features.preparationStations });
  const { save, isSaving, results } = useCatalogSave();
  const retireEntity = useRetireEntity();
  const retiredById = new Map(model.retiredGroups.map((g) => [g.id, g]));
  const retiredGroups = snapshot
    ? snapshot.retiredGroupIds
        .map((id) => retiredById.get(id))
        .filter((g): g is CatRetiredGroup => Boolean(g))
    : [];

  const handleDetachRetiredGroup = async (groupId: string, groupName: string) => {
    if (isSaving || !snapshot) return;
    const steps = planDetachRetiredGroupFromCategory(snapshot, groupId, groupName);
    if (steps.length === 0) return;
    setForm((f) => forgetCategoryGroup(f, groupId));
    const outcome = await save(steps);
    if (outcome.ok && !outcome.cancelled) {
      onSaved(`Đã gỡ nhóm “${groupName}” khỏi danh mục “${snapshot.name}”`);
    }
  };

  const handleSave = async () => {
    if (isSaving) return;
    const found = validateCategoryForm(form);
    setErrors(found);
    if (hasErrors(found)) {
      playErrorBuzz();
      return;
    }
    const outcome = await save(
      planCategorySave(snapshot, form, { preparationStationsEnabled: features.preparationStations }),
    );
    if (outcome.cancelled) return;
    if (outcome.ok) {
      onSaved(`Đã lưu danh mục ${form.name.trim()}`);
      onClose();
      return;
    }
    if (!snapshot && outcome.created.categoryId) onCreated(outcome.created.categoryId);
  };

  return (
    <>
      <CategoryFormPanel
        form={form}
        errors={errors}
        isEdit={snapshot !== null}
        busy={isSaving || retiring}
        results={results}
        groups={model.groups}
        retiredGroups={retiredGroups}
        onDetachRetiredGroup={(id, name) => void handleDetachRetiredGroup(id, name)}
        stations={stations}
        currentStationName={snapshot?.stationName ?? null}
        features={features}
        onChange={setForm}
        onSave={() => void handleSave()}
        onClose={onClose}
        onRetire={snapshot ? () => setRetiring(true) : undefined}
      />
      <RetireDialog
        open={retiring}
        name={snapshot?.name ?? ""}
        onClose={() => setRetiring(false)}
        onConfirm={async (retirement) => {
          if (!snapshot) return null;
          const failure = await retireEntity("category", snapshot.id, snapshot.name, retirement);
          if (failure) return failure;
          setRetiring(false);
          onSaved(`Đã ngừng bán ${snapshot.name}`);
          onClose();
          return null;
        }}
      />
    </>
  );
}
