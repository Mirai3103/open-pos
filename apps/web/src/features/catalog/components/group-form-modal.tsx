// apps/web/src/features/catalog/components/group-form-modal.tsx
import { useState, type ReactElement } from "react";
import { useGroupEditor } from "../api/use-catalog-editor";
import {
  formatGroupRetireWarning,
  requiredItemsAffectedByRetiringGroup,
  type CatalogModel,
  type CatGroup,
} from "../lib/catalog-model";
import { blankOptionRow } from "../lib/forms";
import { GroupFormPanel } from "./group-form-panel";
import { RetireDialog } from "./retire-dialog";

export interface GroupFormModalProps {
  snapshot: CatGroup | null;
  model: CatalogModel;
  onClose: () => void;
  onSaved: (message: string) => void;
}

export function GroupFormModal({ snapshot, model, onClose, onSaved }: GroupFormModalProps): ReactElement {
  const { editor, state } = useGroupEditor({ snapshot, onClose, onSaved });
  const [focusKey, setFocusKey] = useState<string | null>(null);
  // From the saved group, not the form: retiring does not save pending edits.
  const retireWarning =
    state.retiring?.kind === "group" && snapshot
      ? formatGroupRetireWarning(requiredItemsAffectedByRetiringGroup(model, snapshot))
      : null;

  const addRow = () => {
    const row = blankOptionRow();
    editor.setForm((f) => ({ ...f, rows: [...f.rows, row] }));
    setFocusKey(row.key);
  };

  return (
    <>
      <GroupFormPanel
        form={state.form}
        errors={state.errors}
        isEdit={snapshot !== null}
        busy={state.saving || state.retiring !== null}
        results={state.results}
        focusKey={focusKey}
        onChange={editor.setForm}
        onAddRow={addRow}
        onRemoveRow={(key) => editor.removeRow(key)}
        onSave={() => void editor.save()}
        onClose={onClose}
        onRetire={snapshot ? () => editor.setRetiring({ kind: "group" }) : undefined}
      />
      <RetireDialog
        open={state.retiring !== null}
        name={state.retiring?.kind === "option" ? state.retiring.name : state.form.name}
        warning={retireWarning}
        onClose={() => editor.setRetiring(null)}
        onConfirm={(retirement) => editor.confirmRetire(retirement)}
      />
    </>
  );
}
