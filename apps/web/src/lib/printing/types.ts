/** Supported physical paper targets for print documents and transports. */
export type PrintPaperSize = "80mm" | "a4";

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
  | PrintFooterBlock;

/** Transport-agnostic printable document AST. */
export interface PrintDocument {
  id: string;
  title: string;
  defaultPaper: PrintPaperSize;
  blocks: readonly PrintBlock[];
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
}
