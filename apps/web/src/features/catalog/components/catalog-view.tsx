import { useCallback, useRef, useState, type ReactElement } from "react";
import { useHotkeys } from "react-hotkeys-hook";
import { Button } from "@/components/ui/button";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import { useFeatureEnabled } from "@/features/store-features/api/use-store-features";
import { PREPARATION_STATIONS_FEATURE } from "@/features/store-features/lib/store-features";
import { messageForError } from "@/lib/error-messages";
import { useCatalogModel } from "../api/use-catalog-admin";
import type { CatalogViewKey } from "../lib/views";
import { CategoriesView } from "./categories-view";
import { CatalogHeader, CatalogPills } from "./catalog-nav";
import { GroupsView } from "./groups-view";
import { ItemFormModal } from "./item-form-modal";
import { ItemsView } from "./items-view";
import { LinkerView } from "./linker-view";
import { StationManagerModal } from "./station-manager-modal";

export interface CatalogViewProps {
  view: CatalogViewKey;
  onViewChange: (view: CatalogViewKey) => void;
  initialItemId?: string;
  initialGroupId?: string;
  onClearItem?: () => void;
  onClearGroup?: () => void;
  onOpenGroup?: (groupId: string) => void;
}

/** The "Quản lý Thực đơn & Topping" tab. It hosts the item modal so the hero button and Ctrl+N reach it from any view. */
export function CatalogView({
  view,
  onViewChange,
  initialItemId,
  initialGroupId,
  onClearItem,
  onClearGroup,
  onOpenGroup,
}: CatalogViewProps): ReactElement {
  const { model, isPending, error, refetch } = useCatalogModel();
  const preparationStationsOn = useFeatureEnabled(PREPARATION_STATIONS_FEATURE);
  const [toast, setToast] = useState<StockToastMessage | null>(null);
  const [itemEditor, setItemEditor] = useState<{ id: string | null; session: number } | null>(null);
  const [stationManagerOpen, setStationManagerOpen] = useState(false);
  const sessions = useRef(0);
  const dismissToast = useCallback(() => setToast(null), []);
  const openItem = useCallback((id: string | null) => setItemEditor({ id, session: ++sessions.current }), []);
  const activeItemEditor =
    itemEditor ??
    (initialItemId && model.items.some((i) => i.id === initialItemId)
      ? { id: initialItemId, session: 0 }
      : null);
  const closeItemEditor = useCallback(() => {
    setItemEditor(null);
    onClearItem?.();
  }, [onClearItem]);
  const handleOpenGroup = useCallback(
    (groupId: string) => {
      setItemEditor(null);
      onClearItem?.();
      if (onOpenGroup) onOpenGroup(groupId);
      else onViewChange("groups");
    },
    [onClearItem, onOpenGroup, onViewChange],
  );
  const canAdd = model.categories.length > 0;
  const newItem = () => {
    onViewChange("items");
    openItem(null);
  };

  useHotkeys(
    "mod+n",
    (event) => {
      event.preventDefault();
      if (canAdd) newItem();
    },
    { enabled: activeItemEditor === null && !stationManagerOpen && !isPending },
  );

  if (isPending) {
    return (
      <div className="space-y-5">
        <div className="h-[92px] animate-pulse rounded-2xl bg-muted" />
        <div className="h-16 animate-pulse rounded-2xl bg-muted" />
        <div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2 @7xl/manage:grid-cols-3 @min-[108rem]/manage:grid-cols-4 @min-[136rem]/manage:grid-cols-5">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="h-[114px] animate-pulse rounded-2xl bg-muted" />
          ))}
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-2xl border border-border bg-card p-12 text-center">
        <p role="alert" className="text-sm font-semibold text-destructive">
          {messageForError(error)}
        </p>
        <Button onClick={refetch} className="h-12 min-h-[48px] rounded-xl px-6">
          Thử lại
        </Button>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <CatalogHeader
        canAdd={canAdd}
        onNewItem={newItem}
        onManageStations={preparationStationsOn ? () => setStationManagerOpen(true) : undefined}
      />
      <CatalogPills
        view={view}
        counts={{ items: model.items.length, categories: model.categories.length, groups: model.groups.length }}
        onChange={onViewChange}
      />
      {view === "items" && <ItemsView model={model} onOpenItem={openItem} />}
      {view === "categories" && <CategoriesView model={model} onToast={setToast} />}
      {view === "groups" && (
        <GroupsView
          model={model}
          onToast={setToast}
          initialGroupId={initialGroupId}
          onClearGroup={onClearGroup}
        />
      )}
      {view === "linker" && <LinkerView model={model} onToast={setToast} />}
      {activeItemEditor && (
        <ItemFormModal
          // Not keyed by id: after a partly failed create the same modal continues in edit mode.
          key={activeItemEditor.session}
          snapshot={model.items.find((i) => i.id === activeItemEditor.id) ?? null}
          model={model}
          defaultCategoryId={model.categories[0]?.id ?? ""}
          onClose={closeItemEditor}
          onCreated={(id) => setItemEditor((e) => (e ? { ...e, id } : e))}
          onSaved={(text) => setToast({ text, tone: "success" })}
          onOpenGroup={handleOpenGroup}
        />
      )}
      {stationManagerOpen && preparationStationsOn && (
        <StationManagerModal
          categories={model.categories}
          onClose={() => setStationManagerOpen(false)}
          onChanged={(text) => setToast({ text, tone: "success" })}
        />
      )}
      <StockToast toast={toast} onDismiss={dismissToast} />
    </div>
  );
}
