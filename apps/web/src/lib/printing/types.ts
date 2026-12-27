/** Supported physical paper targets for print documents and transports. */
export type PrintPaperSize = "80mm" | "58mm" | "a4" | "label_50x30" | "label_40x30";

/** Semantic document category for routing, previewing, and transport customization. */
export type PrintDocumentKind =
  | "report"
  | "handover"
  | "kitchen_ticket"
  | "cup_label"
  | "pre_check"
  | "payment_receipt";

/** Horizontal text alignment for table cells and headers. */
export type PrintAlignment = "left" | "center" | "right";

/** Semantic emphasis levels rendered by transports without coupling to CSS/ESC-POS. */
export type PrintEmphasis = "normal" | "strong" | "muted" | "danger";

/** Header block for store identity and document title. */
export interface PrintHeaderBlock {
  type: "header";
  storeName: string;
  title: string;
  lines?: readonly string[];
}

/** Key-value metadata grid (shift ID, timestamps, staff, reporting period). */
export interface PrintMetaBlock {
  type: "meta";
  items: readonly { label: string; value: string }[];
}

/** Visual separator line. */
export interface PrintDividerBlock {
  type: "divider";
  style?: "dashed" | "solid";
}

/** Named section heading. */
export interface PrintSectionBlock {
  type: "section";
  title: string;
}

/** Single key-value row inside a {@link PrintKeyValueBlock}. */
export interface PrintKeyValueRow {
  label: string;
  value: string;
  emphasis?: PrintEmphasis;
}

/** Vertical list of label/value rows (KPIs, reconciliation lines). */
export interface PrintKeyValueBlock {
  type: "kv";
  rows: readonly PrintKeyValueRow[];
}

/** Column definition for a {@link PrintTableBlock}. */
export interface PrintTableColumn {
  label: string;
  align?: PrintAlignment;
}

/** Tabular data block with optional summary footer row. */
export interface PrintTableBlock {
  type: "table";
  columns: readonly PrintTableColumn[];
  rows: readonly (readonly string[])[];
  footerRow?: readonly string[];
}

/** Free-form note or callout lines. */
export interface PrintNoteBlock {
  type: "note";
  title?: string;
  lines: readonly string[];
}

/** Signature boxes placed at the bottom of handover receipts. */
export interface PrintSignaturesBlock {
  type: "signatures";
  labels: readonly string[];
}

/** Document print timestamp and attribution footer. */
export interface PrintFooterBlock {
  type: "footer";
  text: string;
}

/** High-contrast inverted station or alert banner for kitchen tickets. */
export interface PrintBannerBlock {
  type: "banner";
  text: string;
  counter?: string | null;
  tone?: "station" | "alert";
}

/** Single drink/food line inside a {@link PrintTicketItemsBlock}. */
export interface PrintTicketItemRow {
  quantity: number;
  itemName: string;
  sizeName?: string | null;
  modifiers: readonly string[];
  note?: string | null;
  badge?: "REMAKE" | "CANCELLED";
}

/** Kitchen ticket item list block with quantities, modifiers, notes, and remake/cancel badges. */
export interface PrintTicketItemsBlock {
  type: "ticket-items";
  items: readonly PrintTicketItemRow[];
}

/** Compact cup sticker layout block for 50x30mm and 40x30mm thermal labels. */
export interface PrintCupLabelBlock {
  type: "cup-label";
  serviceBadge: string;
  indexText: string;
  timeText: string;
  itemName: string;
  sizeName?: string | null;
  modifiersText?: string | null;
  note?: string | null;
  priceText?: string | null;
  isRemake?: boolean;
}

/** Single customer-facing receipt item line with pre-formatted VND strings. */
export interface PrintReceiptItemRow {
  quantity: number;
  itemName: string;
  sizeName?: string | null;
  modifiers: readonly string[];
  note?: string | null;
  unitPriceText: string;
  lineTotalText: string;
  /** Item-Promotion discounts on this line; absent when it has none. */
  discounts?: readonly { label: string; amountText: string }[];
}

/** Customer receipt item list block with stacked 2-tier layout safe for 80mm and 58mm rolls. */
export interface PrintReceiptItemsBlock {
  type: "receipt-items";
  items: readonly PrintReceiptItemRow[];
}

/** Transport-agnostic QR block (e.g., VietQR on Pre-check). */
export interface PrintQrBlock {
  type: "qr";
  payload: string;
  title?: string | null;
  lines?: readonly string[];
}

/** Pure, transport-agnostic AST node for printable documents. */
export type PrintBlock =
  | PrintHeaderBlock
  | PrintMetaBlock
  | PrintDividerBlock
  | PrintSectionBlock
  | PrintKeyValueBlock
  | PrintTableBlock
  | PrintNoteBlock
  | PrintSignaturesBlock
  | PrintFooterBlock
  | PrintBannerBlock
  | PrintTicketItemsBlock
  | PrintCupLabelBlock
  | PrintReceiptItemsBlock
  | PrintQrBlock;

/** Transport-agnostic printable document AST. */
export interface PrintDocument {
  id: string;
  title: string;
  defaultPaper: PrintPaperSize;
  blocks: readonly PrintBlock[];
  kind?: PrintDocumentKind;
  stationName?: string | null;
  cutAfter?: boolean;
}

/** Options supplied to a {@link PrintTransport} during printing. */
export interface PrintOptions {
  paper: PrintPaperSize;
}

/**
 * Output adapter contract for printing {@link PrintDocument}s.
 * Browser print, TCP/IP ESC-POS (9100), and Bluetooth adapters all implement this.
 */
export interface PrintTransport {
  readonly id: string;
  readonly supportedPapers: readonly PrintPaperSize[];
  print(doc: PrintDocument, options: PrintOptions): Promise<void>;
  printBatch(docs: readonly PrintDocument[], options: PrintOptions): Promise<void>;
}
