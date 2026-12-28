import * as React from "react"

/**
 * Shared modal surface for the staff POS.
 *
 * Every dialog/alert-dialog in the app renders through this component so the
 * modal contract lives in one place:
 * - `role="dialog"` (or `alertdialog`) + `aria-modal` + `aria-labelledby`;
 * - focus moves into the panel, Tab/Shift+Tab stay inside it;
 * - Escape closes unless the caller marks the dialog busy;
 * - the background is made `inert` / `aria-hidden`, and focus returns to the
 *   control that opened the dialog when it closes.
 *
 * It deliberately renders inline (no portal) so SSR output still contains the
 * dialog markup for tests and the first paint.
 */

const FOCUSABLE_SELECTOR = [
  "a[href]",
  "area[href]",
  "button:not([disabled])",
  'input:not([disabled]):not([type="hidden"])',
  "select:not([disabled])",
  "textarea:not([disabled])",
  "iframe",
  "object",
  "embed",
  "audio[controls]",
  "video[controls]",
  '[contenteditable="true"]',
  '[tabindex]:not([tabindex="-1"])',
].join(",")

function focusableIn(panel: HTMLElement): HTMLElement[] {
  return Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
    (element) =>
      element.tabIndex >= 0 &&
      !element.hasAttribute("disabled") &&
      element.getAttribute("aria-hidden") !== "true" &&
      element.getClientRects().length > 0
  )
}

interface InertSnapshot {
  element: Element
  hadInert: boolean
  ariaHidden: string | null
}

function makeBackgroundInert(overlay: Element): InertSnapshot[] {
  const touched: InertSnapshot[] = []
  let node: Element | null = overlay
  while (node && node !== document.body && node.parentElement) {
    const parent: HTMLElement = node.parentElement
    for (const sibling of Array.from(parent.children)) {
      if (sibling === node) continue
      touched.push({
        element: sibling,
        hadInert: sibling.hasAttribute("inert"),
        ariaHidden: sibling.getAttribute("aria-hidden"),
      })
      sibling.setAttribute("inert", "")
      sibling.setAttribute("aria-hidden", "true")
    }
    node = parent
  }
  return touched
}

function restoreBackground(touched: InertSnapshot[]) {
  for (const { element, hadInert, ariaHidden } of touched) {
    if (!hadInert) element.removeAttribute("inert")
    if (ariaHidden === null) element.removeAttribute("aria-hidden")
    else element.setAttribute("aria-hidden", ariaHidden)
  }
}

// oxlint-disable-next-line react/only-export-components
export const TOP_OVERLAY_SELECTOR =
  '[data-slot="modal-overlay"], [data-slot="sheet-overlay"]'

// oxlint-disable-next-line react/only-export-components
export function isTopmostOverlay(
  overlay: Element,
  root: ParentNode = document,
): boolean {
  const overlays = root.querySelectorAll(TOP_OVERLAY_SELECTOR)
  return overlays[overlays.length - 1] === overlay
}

export interface ModalProps {
  /** Render nothing when false. */
  open?: boolean
  /** Called for Escape (and any caller-owned dismissal); guarded by `dismissible`. */
  onClose?: () => void
  /** id of the heading element that names the dialog. */
  labelledBy?: string
  describedBy?: string
  role?: "dialog" | "alertdialog"
  /** Defaults to the POS scrim + xs blur. */
  overlayClassName?: string
  /** Classes for the dialog panel (width, padding, radius...). */
  panelClassName?: string
  /** False disables Escape while a request is in flight. */
  dismissible?: boolean
  children: React.ReactNode
}

export function Modal({
  open = true,
  onClose,
  labelledBy,
  describedBy,
  role = "dialog",
  overlayClassName,
  panelClassName,
  dismissible = true,
  children,
}: ModalProps) {
  const panelRef = React.useRef<HTMLDivElement>(null)
  const onCloseRef = React.useRef(onClose)
  const dismissibleRef = React.useRef(dismissible)

  React.useEffect(() => {
    onCloseRef.current = onClose
    dismissibleRef.current = dismissible
  }, [onClose, dismissible])

  React.useEffect(() => {
    if (!open) return
    const panel = panelRef.current
    if (!panel) return
    const overlay = panel.parentElement
    if (!overlay) return

    const previouslyFocused =
      document.activeElement instanceof HTMLElement ? document.activeElement : null
    const touched = makeBackgroundInert(overlay)

    if (!panel.contains(document.activeElement)) {
      const candidates = focusableIn(panel)
      const auto =
        panel.querySelector<HTMLElement>("[autofocus]") ?? candidates[0] ?? panel
      auto.focus({ preventScroll: true })
    }

    const onKeyDown = (event: KeyboardEvent) => {
      if (!isTopmostOverlay(overlay, document)) return
      if (event.key === "Escape") {
        if (!dismissibleRef.current) {
          event.preventDefault()
          event.stopPropagation()
          return
        }
        event.preventDefault()
        event.stopImmediatePropagation()
        onCloseRef.current?.()
        return
      }
      if (event.key !== "Tab") return
      const items = focusableIn(panel)
      if (items.length === 0) {
        event.preventDefault()
        panel.focus({ preventScroll: true })
        return
      }
      const first = items[0]
      const last = items[items.length - 1]
      const active = document.activeElement
      const inside = panel.contains(active)
      if (event.shiftKey) {
        if (!inside || active === first || active === panel) {
          event.preventDefault()
          last.focus({ preventScroll: true })
        }
      } else if (!inside || active === last) {
        event.preventDefault()
        first.focus({ preventScroll: true })
      }
    }

    document.addEventListener("keydown", onKeyDown, true)
    return () => {
      document.removeEventListener("keydown", onKeyDown, true)
      restoreBackground(touched)
      if (previouslyFocused && previouslyFocused.isConnected) {
        previouslyFocused.focus({ preventScroll: true })
      }
    }
  }, [open])

  if (!open) return null

  return (
    <div
      data-slot="modal-overlay"
      className={
        overlayClassName ??
        "fixed inset-0 z-50 flex items-center justify-center bg-scrim/40 p-4 backdrop-blur-xs"
      }
    >
      <div
        ref={panelRef}
        data-slot="modal-panel"
        role={role}
        aria-modal="true"
        aria-labelledby={labelledBy}
        aria-describedby={describedBy}
        tabIndex={-1}
        className={
          panelClassName ??
          "flex max-h-[90vh] w-full max-w-md flex-col gap-4 overflow-y-auto rounded-2xl border border-border bg-card p-5 shadow-modal outline-none"
        }
      >
        {children}
      </div>
    </div>
  )
}
