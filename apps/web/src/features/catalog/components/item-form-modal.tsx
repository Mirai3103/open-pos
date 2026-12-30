// apps/web/src/features/catalog/components/item-form-modal.tsx
import type { ReactElement } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useItemEditor } from "../api/use-catalog-editor";
import type { CatalogModel, CatItem } from "../lib/catalog-model";
import { deriveItemRetiredGroups } from "../lib/item-editor-model";
import { ItemFormPanel, type AvailabilityDeepLinkTarget } from "./item-form-panel";
import { RetireDialog } from "./retire-dialog";

export interface ItemFormModalProps {
  /** Null while creating; the parent keeps it current from the refetched model. */
  snapshot: CatItem | null;
  model: CatalogModel;
  defaultCategoryId: string;
  onClose: () => void;
  /** A create step succeeded but a later step failed: continue in edit mode. */
  onCreated: (itemId: string) => void;
  onSaved: (message: string) => void;
  onOpenGroup?: (groupId: string) => void;
}

export function ItemFormModal({
  snapshot,
  model,
  defaultCategoryId,
  onClose,
  onCreated,
  onSaved,
  onOpenGroup,
}: ItemFormModalProps): ReactElement {
  const navigate = useNavigate();
  const { editor, state } = useItemEditor({ snapshot, model, defaultCategoryId, onClose, onCreated, onSaved });
  const savedCategory = snapshot ? (model.categories.find((c) => c.id === snapshot.categoryId) ?? null) : null;
  const retired = deriveItemRetiredGroups({
    snapshot,
    model,
    selectedCategoryId: state.form.categoryId,
    onDetach: (groupId, groupName, scope) => void editor.detachRetiredGroup(groupId, groupName, scope),
  });

  const handleOpenAvailability = (target: AvailabilityDeepLinkTarget) => {
    // Without a scope the panel searches by item name: use the saved one, not the unsaved form value.
    const search = target.scope ? target : { q: snapshot?.name };
    void navigate({ to: "/manage/availability", search });
  };

  const handleOpenGroup = (groupId: string) => {
    if (!onOpenGroup) return;
    onClose();
    onOpenGroup(groupId);
  };

  return (
    <>
      <ItemFormPanel
        form={state.form}
        errors={state.errors}
        isEdit={snapshot !== null}
        busy={state.saving || state.retiring !== null}
        results={state.results}
        categories={model.categories}
        groups={model.groups}
        storedImageUrl={snapshot?.imageUrl ?? null}
        unorderable={snapshot?.unorderable ?? null}
        categoryName={savedCategory?.name ?? null}
        retired={retired}
        onOpenAvailability={handleOpenAvailability}
        onOpenGroup={onOpenGroup ? handleOpenGroup : undefined}
        onChange={editor.setForm}
        onPickImage={(file) => void editor.pickImage(file)}
        onRemoveSize={(key) => editor.removeSize(key)}
        onSave={() => void editor.save()}
        onClose={onClose}
        onRetire={snapshot ? () => editor.setRetiring({ kind: "item" }) : undefined}
      />
      <RetireDialog
        open={state.retiring !== null}
        name={state.retiring?.kind === "size" ? state.retiring.name : state.form.name}
        onClose={() => editor.setRetiring(null)}
        onConfirm={(retirement) => editor.confirmRetire(retirement)}
      />
    </>
  );
}
