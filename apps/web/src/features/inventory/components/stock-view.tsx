import { useCallback, useState, type ReactElement } from "react";
import { getRouteApi } from "@tanstack/react-router";
import { Plus, Search, SlidersHorizontal } from "lucide-react";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { cn } from "@/lib/utils";
import { useStock } from "../api/use-inventory";
import { inventoryErrorMessage } from "../lib/errors";
import { KIND_FILTERS, filterStock, hasFeatureGap, indexStock, type KindFilter, type StockItem } from "../lib/stock";
import { STOCK_VIEWS, STOCK_VIEW_LABEL, type StockViewKey } from "../lib/stock-view";
import { AdjustmentDialog, type AdjustmentTarget } from "./adjustment-dialog";
import { BatchProductionButton } from "./batch-production-dialog";
import { ProductionsSegment, ReceiptsSegment } from "./ledger-lists";
import { ReceiptDialog } from "./receipt-dialog";
import { StockCardSheet } from "./stock-card-sheet";
import { FeatureGapBanner, StockSummary, StockTable } from "./stock-table";

export interface StockToolbarProps {
  query: string;
  kind: KindFilter;
  showRetired: boolean;
  onQuery: (q: string) => void;
  onKind: (k: KindFilter) => void;
  onShowRetired: (v: boolean) => void;
}

export function StockToolbar({ query, kind, showRetired, onQuery, onKind, onShowRetired }: StockToolbarProps): ReactElement {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <label className="flex h-12 min-h-[48px] flex-1 items-center gap-2 rounded-xl border border-input bg-card px-3 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
        <Search className="h-4 w-4 text-muted-foreground" />
        <input
          aria-label="Tìm nguyên liệu"
          placeholder="Tìm nguyên liệu…"
          value={query}
          onChange={(e) => onQuery(e.target.value)}
          className="w-full bg-transparent text-sm outline-none"
        />
      </label>
      <label className="flex items-center gap-2 text-sm font-semibold text-foreground">
        <span>Loại:</span>
        <select value={kind} onChange={(e) => onKind(e.target.value as KindFilter)} className={cn(INPUT_CLASS, "w-auto")}>
          {KIND_FILTERS.map((k) => (
            <option key={k.key} value={k.key}>
              {k.label}
            </option>
          ))}
        </select>
      </label>
      <label className="flex min-h-[48px] items-center gap-2 text-sm font-semibold text-foreground">
        <input type="checkbox" checked={showRetired} onChange={(e) => onShowRetired(e.target.checked)} className="h-5 w-5 accent-primary" />
        Hiện NL đã ngưng
      </label>
    </div>
  );
}

function StockSegment({ onOpen, onOpening }: { onOpen: (item: StockItem) => void; onOpening: (item: StockItem) => void }): ReactElement {
  const { snapshot, isPending, error, refetch } = useStock();
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState<KindFilter>("all");
  const [showRetired, setShowRetired] = useState(false);
  const items = snapshot?.items ?? [];
  return (
    <div className="flex flex-col gap-4">
      <StockToolbar query={query} kind={kind} showRetired={showRetired} onQuery={setQuery} onKind={setKind} onShowRetired={setShowRetired} />
      {error ? (
        <div role="alert" className="flex items-center justify-between rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive">
          {inventoryErrorMessage(error)}
          <button type="button" onClick={refetch} className="min-h-[48px] font-bold underline">
            Thử lại
          </button>
        </div>
      ) : isPending || !snapshot ? (
        <p className="p-8 text-center text-sm text-muted-foreground">Đang tải…</p>
      ) : (
        <>
          {hasFeatureGap(items) && <FeatureGapBanner />}
          <StockTable
            items={filterStock(items, { query, kind, showRetired })}
            now={new Date()}
            showValue={snapshot.totalValueVnd !== null}
            onOpen={onOpen}
            onOpening={onOpening}
          />
          <StockSummary totalValueVnd={snapshot.totalValueVnd} />
        </>
      )}
    </div>
  );
}

/** Quản lý → Kho (spec §7.1). */
export function StockView({ view, onViewChange }: { view: StockViewKey; onViewChange: (v: StockViewKey) => void }): ReactElement {
  const { snapshot } = useStock();
  const items = snapshot?.items ?? [];
  const stockById = indexStock(items);
  const [receiptKey, setReceiptKey] = useState<number | null>(null);
  const [adjust, setAdjust] = useState<AdjustmentTarget | null>(null);
  const [cardItem, setCardItem] = useState<StockItem | null>(null);
  const [toast, setToast] = useState<StockToastMessage | null>(null);
  const dismissToast = useCallback(() => setToast(null), []);
  const notify = (text: string) => setToast({ text, tone: "success" });
  const openAdjust = (item: StockItem | null, opening = false) => setAdjust({ item, opening, key: Date.now() });

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div role="group" aria-label="Chế độ xem" className="inline-flex rounded-xl border border-border bg-card p-1">
          {STOCK_VIEWS.map((v) => (
            <button
              key={v}
              type="button"
              aria-pressed={view === v}
              onClick={() => onViewChange(v)}
              className={cn("min-h-[48px] rounded-lg px-4 text-sm font-bold", view === v ? "bg-selected text-selected-foreground" : "text-muted-foreground hover:bg-muted")}
            >
              {STOCK_VIEW_LABEL[v]}
            </button>
          ))}
        </div>
        <div className="flex flex-wrap gap-2">
          <BatchProductionButton />
          <button
            type="button"
            onClick={() => setReceiptKey(Date.now())}
            className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl bg-primary px-5 text-sm font-bold text-primary-foreground hover:bg-primary-hover"
          >
            <Plus className="h-4 w-4" />
            Nhập hàng
          </button>
          <button
            type="button"
            onClick={() => openAdjust(null)}
            className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-border bg-card px-5 text-sm font-bold text-foreground hover:bg-muted"
          >
            <SlidersHorizontal className="h-4 w-4" />
            Điều chỉnh
          </button>
        </div>
      </div>

      {view === "stock" && <StockSegment onOpen={setCardItem} onOpening={(item) => openAdjust(item, true)} />}
      {view === "receipts" && <ReceiptsSegment stockById={stockById} onDone={notify} />}
      {view === "productions" && <ProductionsSegment stockById={stockById} onDone={notify} />}

      {receiptKey !== null && <ReceiptDialog key={receiptKey} onClose={() => setReceiptKey(null)} onSaved={notify} />}
      {adjust && <AdjustmentDialog key={adjust.key} target={adjust} items={items} onClose={() => setAdjust(null)} onSaved={notify} />}
      <StockCardSheet
        item={cardItem}
        onClose={() => setCardItem(null)}
        onAdjust={(item) => {
          setCardItem(null);
          openAdjust(item);
        }}
      />
      <StockToast toast={toast} onDismiss={dismissToast} />
    </div>
  );
}

const stockRoute = getRouteApi("/_app/manage/stock");

/** StockView bound to the `?view=` search param of the stock route. */
export function StockRouteView(): ReactElement {
  const { view = "stock" } = stockRoute.useSearch();
  const navigate = stockRoute.useNavigate();
  return <StockView view={view} onViewChange={(next) => void navigate({ search: { view: next } })} />;
}
