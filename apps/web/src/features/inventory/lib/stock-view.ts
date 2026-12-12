export const STOCK_VIEWS = ["stock", "receipts", "productions"] as const;

export type StockViewKey = (typeof STOCK_VIEWS)[number];

export const STOCK_VIEW_LABEL: Record<StockViewKey, string> = {
  stock: "Tồn kho",
  receipts: "Phiếu nhập",
  productions: "Mẻ nấu",
};

export function parseStockView(value: unknown): StockViewKey {
  return STOCK_VIEWS.includes(value as StockViewKey) ? (value as StockViewKey) : "stock";
}
