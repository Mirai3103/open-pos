import type {
  PrintBlock,
  PrintDocument,
  PrintOptions,
  PrintPaperSize,
  PrintTransport,
} from "../types";

const PRINT_ROOT_ID = "open-pos-print-root";
const PRINT_PAGE_STYLE_ID = "open-pos-print-page-style";
const CLEANUP_FALLBACK_MS = 120_000;
const DEFAULT_80MM_HEIGHT_MM = 297;
const MIN_80MM_HEIGHT_MM = 120;
const RECEIPT_VERTICAL_PADDING_MM = 16;

const HTML_ESCAPE_MAP: Record<string, string> = {
  "&": "&amp;",
  "<": "&lt;",
  ">": "&gt;",
  '"': "&quot;",
  "'": "&#39;",
};

/** Escape HTML special characters before interpolating document text into markup. */
export function escapeHTML(value: string): string {
  return value.replace(/[&<>"']/g, (ch) => HTML_ESCAPE_MAP[ch] ?? ch);
}

function renderBlockHTML(block: PrintBlock): string {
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
  }
}

/** Pure HTML serializer for {@link PrintDocument}, safe for untrusted store/item text. */
export function renderPrintDocumentHTML(doc: PrintDocument, paper: PrintPaperSize): string {
  const blocksHtml = doc.blocks.map(renderBlockHTML).join("");
  return `<article class="open-pos-print-doc" data-paper="${escapeHTML(paper)}" data-doc-id="${escapeHTML(doc.id)}" aria-label="${escapeHTML(doc.title)}">${blocksHtml}</article>`;
}

function measure80mmHeightMm(rootEl: HTMLElement): number {
  const prevStyle = rootEl.getAttribute("style");
  rootEl.style.position = "fixed";
  rootEl.style.left = "-9999px";
  rootEl.style.top = "0";
  rootEl.style.display = "block";
  rootEl.style.visibility = "hidden";
  rootEl.style.width = "72mm";
  const px = rootEl.scrollHeight;
  if (prevStyle === null) {
    rootEl.removeAttribute("style");
  } else {
    rootEl.setAttribute("style", prevStyle);
  }
  if (!Number.isFinite(px) || px <= 0) {
    return DEFAULT_80MM_HEIGHT_MM;
  }
  const mm = Math.ceil((px * 25.4) / 96) + RECEIPT_VERTICAL_PADDING_MM;
  return Math.max(MIN_80MM_HEIGHT_MM, mm);
}

function pageRuleForPaper(paper: PrintPaperSize, height80mm?: number): string {
  if (paper === "80mm") {
    const h = height80mm && height80mm > 0 ? height80mm : DEFAULT_80MM_HEIGHT_MM;
    return `@page { size: 80mm ${h}mm; margin: 4mm; }`;
  }
  return "@page { size: A4 portrait; margin: 12mm; }";
}

/**
 * Browser print transport rendering into a temporary `#open-pos-print-root` portal
 * with dynamic `@page` sizing and automatic `afterprint` cleanup.
 */
export class BrowserPrintTransport implements PrintTransport {
  readonly id = "browser";
  readonly supportedPapers: readonly PrintPaperSize[] = ["80mm", "a4"];
  private activeCleanup: (() => void) | null = null;

  async print(doc: PrintDocument, options: PrintOptions): Promise<void> {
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
    rootEl.innerHTML = renderPrintDocumentHTML(doc, options.paper);

    document.body.appendChild(rootEl);

    const styleEl = document.createElement("style");
    styleEl.id = PRINT_PAGE_STYLE_ID;
    const height80mm = options.paper === "80mm" ? measure80mmHeightMm(rootEl) : undefined;
    styleEl.textContent = pageRuleForPaper(options.paper, height80mm);

    const previousTitle = document.title;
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
      if (doc.title && document.title === doc.title) {
        document.title = previousTitle;
      }
      if (this.activeCleanup === cleanup) {
        this.activeCleanup = null;
      }
    };

    this.activeCleanup = cleanup;
    document.head.appendChild(styleEl);
    if (doc.title) {
      document.title = doc.title;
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
