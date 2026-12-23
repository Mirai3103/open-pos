/**
 * Print-only palette for the table QR tent card PNG export.
 *
 * Mirrors the `--print-*` custom properties in `src/index.css` (print media)
 * so the QR image, the printable DOM card and the browser print styles stay in
 * sync. The QR squares themselves stay pure black on white for scanners.
 */
export const QR_PRINT_PALETTE = {
  paper: "#ffffff",
  ink: "#2b1810",
  brand: "#4a2310",
  muted: "#6f5a4b",
  border: "#d8c9b6",
  rule: "#e2d6c6",
} as const
