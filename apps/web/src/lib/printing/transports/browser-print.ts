import { QRCodeSVG } from "qrcode.react";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type {
  PrintBlock,
  PrintDocument,
  PrintOptions,
  PrintPaperSize,
  PrintTicketItemRow,
  PrintTransport,
} from "../types";

const PRINT_ROOT_ID = "open-pos-print-root";
const PRINT_PAGE_STYLE_ID = "open-pos-print-page-style";
const CLEANUP_FALLBACK_MS = 120_000;
const DEFAULT_THERMAL_HEIGHT_MM = 297;
const MIN_THERMAL_HEIGHT_MM = 45;
const RECEIPT_VERTICAL_PADDING_MM = 12;
const CUT_DIVIDER_HTML = '<div class="open-pos-print-cut-divider">✂ - - - - - - - - - -</div>';

const TICKET_BADGE_LABELS: Record<NonNullable<PrintTicketItemRow["badge"]>, string> = {
  REMAKE: "LÀM LẠI",
  CANCELLED: "HỦY",
};

const HTML_ESCAPE_MAP: Record<string, string> = {
  "&": "&amp;",
  "<": "&lt;",
  ">": "&gt;",
  '"': "&quot;",
  "'": "&#39;",
};

/** Callback that renders a QR payload into inline SVG markup at the given pixel size. */
export type QrSvgRenderer = (payload: string, sizePx: number) => string;

/** Renders a VietQR payload as an offline inline SVG element via `qrcode.react`. */
export function renderQrCodeSvgMarkup(payload: string, sizePx: number): string {
  return renderToStaticMarkup(
    createElement(QRCodeSVG, {
      value: payload,
      size: sizePx,
      level: "M",
      marginSize: 4,
      bgColor: "#ffffff",
      fgColor: "#000000",
      title: "VietQR",
    }),
  );
}

/** Escape HTML special characters before interpolating document text into markup. */
export function escapeHTML(value: string): string {
  return value.replace(/[&<>"']/g, (ch) => HTML_ESCAPE_MAP[ch] ?? ch);
}

function renderBlockHTML(
  block: PrintBlock,
  paper: PrintPaperSize,
  renderQrSvg: QrSvgRenderer,
): string {
  switch (block.type) {
    case "header": {
      const linesHtml = (block.lines ?? [])
        .map((line) => `<p class="open-pos-print-header-line">${escapeHTML(line)}</p>`)
        .join("");
      return [
        '<header class="open-pos-print-header">',
        `<div class="open-pos-print-store">${escapeHTML(block.storeName)}</div>`,
        linesHtml,
        `<h1 class="open-pos-print-title">${escapeHTML(block.title)}</h1>`,
        "</header>",
      ].join("");
    }
    case "meta": {
      const itemsHtml = block.items
        .map(
          (item) =>
            `<div class="open-pos-print-meta-item"><span class="open-pos-print-meta-label">${escapeHTML(item.label)}:</span> <span class="open-pos-print-meta-value">${escapeHTML(item.value)}</span></div>`,
        )
        .join("");
      return `<div class="open-pos-print-meta">${itemsHtml}</div>`;
    }
    case "divider": {
      const style = block.style ?? "solid";
      return `<hr class="open-pos-print-divider" data-style="${escapeHTML(style)}" />`;
    }
    case "section":
      return `<h2 class="open-pos-print-section">${escapeHTML(block.title)}</h2>`;
    case "kv": {
      const rowsHtml = block.rows
        .map((row) => {
          const emphasis = row.emphasis ?? "normal";
          return `<div class="open-pos-print-kv-row" data-emphasis="${escapeHTML(emphasis)}"><span class="open-pos-print-kv-label">${escapeHTML(row.label)}</span><span class="open-pos-print-kv-value">${escapeHTML(row.value)}</span></div>`;
        })
        .join("");
      return `<div class="open-pos-print-kv">${rowsHtml}</div>`;
    }
    case "table": {
      const headHtml = block.columns
        .map(
          (col) =>
            `<th data-align="${escapeHTML(col.align ?? "left")}">${escapeHTML(col.label)}</th>`,
        )
        .join("");
      const bodyHtml = block.rows
        .map((row) => {
          const cells = row
            .map((cell, idx) => {
              const align = block.columns[idx]?.align ?? "left";
              return `<td data-align="${escapeHTML(align)}">${escapeHTML(cell)}</td>`;
            })
            .join("");
          return `<tr>${cells}</tr>`;
        })
        .join("");
      const footerHtml = block.footerRow
        ? `<tfoot><tr>${block.footerRow
            .map((cell, idx) => {
              const align = block.columns[idx]?.align ?? "left";
              return `<td data-align="${escapeHTML(align)}">${escapeHTML(cell)}</td>`;
            })
            .join("")}</tr></tfoot>`
        : "";
      return [
        '<table class="open-pos-print-table">',
        `<thead><tr>${headHtml}</tr></thead>`,
        `<tbody>${bodyHtml}</tbody>`,
        footerHtml,
        "</table>",
      ].join("");
    }
    case "note": {
      const titleHtml = block.title
        ? `<div class="open-pos-print-note-title">${escapeHTML(block.title)}</div>`
        : "";
      const linesHtml = block.lines.map((line) => `<p>${escapeHTML(line)}</p>`).join("");
      return `<div class="open-pos-print-note">${titleHtml}${linesHtml}</div>`;
    }
    case "signatures": {
      const colsHtml = block.labels
        .map(
          (label) =>
            `<div class="open-pos-print-signature"><div class="open-pos-print-signature-label">${escapeHTML(label)}</div><div class="open-pos-print-signature-space"></div></div>`,
        )
        .join("");
      return `<div class="open-pos-print-signatures">${colsHtml}</div>`;
    }
    case "footer":
      return `<footer class="open-pos-print-footer">${escapeHTML(block.text)}</footer>`;
    case "banner": {
      const tone = block.tone ?? "station";
      const counterHtml = block.counter
        ? `<span class="open-pos-print-banner-counter">${escapeHTML(block.counter)}</span>`
        : "";
      return `<div class="open-pos-print-banner" data-tone="${escapeHTML(tone)}"><span class="open-pos-print-banner-text">${escapeHTML(block.text)}</span>${counterHtml}</div>`;
    }
    case "ticket-items": {
      const itemsHtml = block.items
        .map((item) => {
          const sizeHtml = item.sizeName
            ? ` <span class="open-pos-print-ticket-size">(${escapeHTML(item.sizeName)})</span>`
            : "";
          const badgeHtml = item.badge
            ? `<span class="open-pos-print-ticket-badge" data-badge="${escapeHTML(item.badge)}">${escapeHTML(TICKET_BADGE_LABELS[item.badge] ?? item.badge)}</span>`
            : "";
          const modifiersHtml =
            item.modifiers.length > 0
              ? `<ul class="open-pos-print-ticket-modifiers">${item.modifiers
                  .map((mod) => `<li>+ ${escapeHTML(mod)}</li>`)
                  .join("")}</ul>`
              : "";
          const noteHtml = item.note
            ? `<div class="open-pos-print-ticket-note">${escapeHTML(item.note)}</div>`
            : "";
          const badgeAttr = item.badge ? ` data-badge="${escapeHTML(item.badge)}"` : "";
          return [
            `<div class="open-pos-print-ticket-item"${badgeAttr}>`,
            '<div class="open-pos-print-ticket-item-head">',
            `<span class="open-pos-print-ticket-qty">${escapeHTML(String(item.quantity))}x</span>`,
            `<span class="open-pos-print-ticket-name">${escapeHTML(item.itemName)}${sizeHtml}</span>`,
            badgeHtml,
            "</div>",
            modifiersHtml,
            noteHtml,
            "</div>",
          ].join("");
        })
        .join("");
      return `<div class="open-pos-print-ticket-items">${itemsHtml}</div>`;
    }
    case "cup-label": {
      const remakeHtml = block.isRemake
        ? '<span class="open-pos-print-cup-label-remake">LÀM LẠI</span>'
        : "";
      const headerHtml = [
        '<div class="open-pos-print-cup-label-header">',
        `<span class="open-pos-print-cup-label-service">${escapeHTML(block.serviceBadge)}</span>`,
        remakeHtml,
        `<span class="open-pos-print-cup-label-index">${escapeHTML(block.indexText)}</span>`,
        "</div>",
      ].join("");
      const sizeHtml = block.sizeName
        ? ` <span class="open-pos-print-cup-label-size">(${escapeHTML(block.sizeName)})</span>`
        : "";
      const itemHtml = `<div class="open-pos-print-cup-label-item">${escapeHTML(block.itemName)}${sizeHtml}</div>`;
      const detailParts: string[] = [];
      if (block.modifiersText) {
        detailParts.push(
          `<span class="open-pos-print-cup-label-modifiers">${escapeHTML(block.modifiersText)}</span>`,
        );
      }
      if (block.note) {
        detailParts.push(
          `<span class="open-pos-print-cup-label-note">${escapeHTML(block.note)}</span>`,
        );
      }
      const detailsHtml =
        detailParts.length > 0
          ? `<div class="open-pos-print-cup-label-details">${detailParts.join(" · ")}</div>`
          : "";
      const priceHtml = block.priceText
        ? `<span class="open-pos-print-cup-label-price">${escapeHTML(block.priceText)}</span>`
        : "";
      const footerHtml = [
        '<div class="open-pos-print-cup-label-footer">',
        `<span class="open-pos-print-cup-label-time">${escapeHTML(block.timeText)}</span>`,
        priceHtml,
        "</div>",
      ].join("");
      const remakeAttr = block.isRemake ? ' data-remake="true"' : "";
      return [
        `<div class="open-pos-print-cup-label"${remakeAttr}>`,
        headerHtml,
        `<div class="open-pos-print-cup-label-body">${itemHtml}${detailsHtml}</div>`,
        footerHtml,
        "</div>",
      ].join("");
    }
    case "receipt-items": {
      const itemsHtml = block.items
        .map((item) => {
          const sizeHtml = item.sizeName
            ? ` <span class="open-pos-print-receipt-item-size">(${escapeHTML(item.sizeName)})</span>`
            : "";
          const modifiersHtml =
            item.modifiers.length > 0
              ? `<ul class="open-pos-print-receipt-item-modifiers">${item.modifiers
                  .map((mod) => `<li>+ ${escapeHTML(mod)}</li>`)
                  .join("")}</ul>`
              : "";
          const noteHtml = item.note
            ? `<div class="open-pos-print-receipt-item-note">Ghi chú: ${escapeHTML(item.note)}</div>`
            : "";
          const discountsHtml = (item.discounts ?? [])
            .map(
              (discount) =>
                `<div class="open-pos-print-receipt-item-discount"><span class="open-pos-print-receipt-item-discount-name">${escapeHTML(discount.label)}</span><span class="open-pos-print-receipt-item-discount-amount">${escapeHTML(discount.amountText)}</span></div>`,
            )
            .join("");
          return [
            '<div class="open-pos-print-receipt-item">',
            '<div class="open-pos-print-receipt-item-head">',
            `<span class="open-pos-print-receipt-item-name">${escapeHTML(item.itemName)}${sizeHtml}</span>`,
            `<span class="open-pos-print-receipt-item-total">${escapeHTML(item.lineTotalText)}</span>`,
            "</div>",
            `<div class="open-pos-print-receipt-item-calc">${escapeHTML(String(item.quantity))} × ${escapeHTML(item.unitPriceText)}</div>`,
            modifiersHtml,
            noteHtml,
            discountsHtml,
            "</div>",
          ].join("");
        })
        .join("");
      return `<div class="open-pos-print-receipt-items">${itemsHtml}</div>`;
    }
    case "qr": {
      const payload = block.payload.trim();
      if (!payload) {
        return "";
      }
      const sizePx = paper === "58mm" ? 120 : 144;
      const titleHtml = block.title
        ? `<div class="open-pos-print-qr-title">${escapeHTML(block.title)}</div>`
        : "";
      const svgMarkup = renderQrSvg(payload, sizePx);
      const linesHtml =
        block.lines && block.lines.length > 0
          ? `<div class="open-pos-print-qr-lines">${block.lines
              .map((line) => `<p>${escapeHTML(line)}</p>`)
              .join("")}</div>`
          : "";
      return [
        '<div class="open-pos-print-qr">',
        titleHtml,
        `<div class="open-pos-print-qr-code">${svgMarkup}</div>`,
        linesHtml,
        "</div>",
      ].join("");
    }
  }
}

function isThermalPaper(paper: PrintPaperSize): paper is "80mm" | "58mm" {
  return paper === "80mm" || paper === "58mm";
}

function renderSingleDocumentHTML(
  doc: PrintDocument,
  paper: PrintPaperSize,
  isBatchLast: boolean,
  renderQrSvg: QrSvgRenderer,
): string {
  const blocksHtml = doc.blocks
    .map((block) => renderBlockHTML(block, paper, renderQrSvg))
    .join("");
  const kindAttr = doc.kind ? ` data-kind="${escapeHTML(doc.kind)}"` : "";
  const batchLastAttr = isBatchLast ? ' data-batch-last="true"' : "";
  return `<article class="open-pos-print-doc" data-paper="${escapeHTML(paper)}" data-doc-id="${escapeHTML(doc.id)}"${kindAttr}${batchLastAttr} aria-label="${escapeHTML(doc.title)}">${blocksHtml}</article>`;
}

/** Pure HTML serializer for {@link PrintDocument}, safe for untrusted store/item text. */
export function renderPrintDocumentHTML(
  doc: PrintDocument,
  paper: PrintPaperSize,
  renderQrSvg: QrSvgRenderer = renderQrCodeSvgMarkup,
): string {
  return renderSingleDocumentHTML(doc, paper, true, renderQrSvg);
}

/**
 * Pure HTML serializer for a batch of {@link PrintDocument}s.
 * Emits cut dividers between consecutive thermal receipts (80mm/58mm),
 * omits divider elements for label stickers, and marks the final doc with `data-batch-last="true"`.
 */
export function renderPrintBatchHTML(
  docs: readonly PrintDocument[],
  paper: PrintPaperSize,
  renderQrSvg: QrSvgRenderer = renderQrCodeSvgMarkup,
): string {
  if (docs.length === 0) {
    return "";
  }
  const thermal = isThermalPaper(paper);
  const parts: string[] = [];
  for (let i = 0; i < docs.length; i += 1) {
    const doc = docs[i]!;
    const isLast = i === docs.length - 1;
    parts.push(renderSingleDocumentHTML(doc, paper, isLast, renderQrSvg));
    if (!isLast && thermal && doc.cutAfter !== false) {
      parts.push(CUT_DIVIDER_HTML);
    }
  }
  return parts.join("");
}

function measureThermalHeightMm(rootEl: HTMLElement, paper: "80mm" | "58mm"): number {
  const prevStyle = rootEl.getAttribute("style");
  rootEl.style.position = "fixed";
  rootEl.style.left = "-9999px";
  rootEl.style.top = "0";
  rootEl.style.display = "block";
  rootEl.style.visibility = "hidden";
  rootEl.style.width = paper === "58mm" ? "50mm" : "72mm";
  const px = rootEl.scrollHeight;
  if (prevStyle === null) {
    rootEl.removeAttribute("style");
  } else {
    rootEl.setAttribute("style", prevStyle);
  }
  if (!Number.isFinite(px) || px <= 0) {
    return DEFAULT_THERMAL_HEIGHT_MM;
  }
  const mm = Math.ceil((px * 25.4) / 96) + RECEIPT_VERTICAL_PADDING_MM;
  return Math.max(MIN_THERMAL_HEIGHT_MM, mm);
}

function pageRuleForPaper(paper: PrintPaperSize, thermalHeightMm?: number): string {
  switch (paper) {
    case "80mm": {
      const h =
        thermalHeightMm && thermalHeightMm > 0 ? thermalHeightMm : DEFAULT_THERMAL_HEIGHT_MM;
      return `@page { size: 80mm ${h}mm; margin: 4mm; }`;
    }
    case "58mm": {
      const h =
        thermalHeightMm && thermalHeightMm > 0 ? thermalHeightMm : DEFAULT_THERMAL_HEIGHT_MM;
      return `@page { size: 58mm ${h}mm; margin: 3mm; }`;
    }
    case "label_50x30":
      return "@page { size: 50mm 30mm; margin: 0; }";
    case "label_40x30":
      return "@page { size: 40mm 30mm; margin: 0; }";
    case "a4":
      return "@page { size: A4 portrait; margin: 12mm; }";
  }
}

/**
 * Browser print transport rendering into a temporary `#open-pos-print-root` portal
 * with dynamic `@page` sizing and automatic `afterprint` cleanup.
 */
export class BrowserPrintTransport implements PrintTransport {
  readonly id = "browser";
  readonly supportedPapers: readonly PrintPaperSize[] = [
    "80mm",
    "58mm",
    "a4",
    "label_50x30",
    "label_40x30",
  ];
  private activeCleanup: (() => void) | null = null;
  private readonly renderQrSvg: QrSvgRenderer;

  constructor(renderQrSvg: QrSvgRenderer = renderQrCodeSvgMarkup) {
    this.renderQrSvg = renderQrSvg;
  }

  async print(doc: PrintDocument, options: PrintOptions): Promise<void> {
    await this.printBatch([doc], options);
  }

  async printBatch(docs: readonly PrintDocument[], options: PrintOptions): Promise<void> {
    if (docs.length === 0) {
      return;
    }
    if (!this.supportedPapers.includes(options.paper)) {
      throw new Error(`BrowserPrintTransport does not support paper "${options.paper}".`);
    }
    if (typeof window === "undefined" || typeof document === "undefined") {
      throw new Error("Browser print transport requires a browser window and document.");
    }

    this.activeCleanup?.();

    const rootEl = document.createElement("div");
    rootEl.id = PRINT_ROOT_ID;
    rootEl.setAttribute("data-paper", options.paper);
    rootEl.innerHTML = renderPrintBatchHTML(docs, options.paper, this.renderQrSvg);

    document.body.appendChild(rootEl);

    const styleEl = document.createElement("style");
    styleEl.id = PRINT_PAGE_STYLE_ID;
    const thermalHeightMm = isThermalPaper(options.paper)
      ? measureThermalHeightMm(rootEl, options.paper)
      : undefined;
    styleEl.textContent = pageRuleForPaper(options.paper, thermalHeightMm);

    const previousTitle = document.title;
    const batchTitle = docs[0]?.title ?? "";
    let cleaned = false;
    let fallbackTimer: ReturnType<typeof setTimeout> | undefined;

    const cleanup = () => {
      if (cleaned) return;
      cleaned = true;
      if (fallbackTimer !== undefined) {
        clearTimeout(fallbackTimer);
        fallbackTimer = undefined;
      }
      window.removeEventListener("afterprint", cleanup);
      rootEl.remove();
      styleEl.remove();
      if (batchTitle && document.title === batchTitle) {
        document.title = previousTitle;
      }
      if (this.activeCleanup === cleanup) {
        this.activeCleanup = null;
      }
    };

    this.activeCleanup = cleanup;
    document.head.appendChild(styleEl);
    if (batchTitle) {
      document.title = batchTitle;
    }

    window.addEventListener("afterprint", cleanup, { once: true });
    fallbackTimer = setTimeout(cleanup, CLEANUP_FALLBACK_MS);

    try {
      window.print();
    } catch (error) {
      cleanup();
      throw error;
    }
  }
}
