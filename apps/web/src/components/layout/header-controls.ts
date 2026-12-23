/** The pure rules behind what the header shows. */

export function salesHeaderControls(capabilities: readonly string[], pathname: string) {
  const canSell = capabilities.includes("sales.operate");
  // Đơn chờ (and its F4) belong to the sales screen.
  return { showShift: canSell, showPendingOrders: canSell && pathname === "/" };
}

/** Null when the server has not answered, so the header never guesses "no shift". */
export function shiftStatusLabel(
  shift: { state?: string } | null | undefined,
  isLoading: boolean,
  isError: boolean,
): string | null {
  if (isLoading || shift === undefined || (isError && !shift)) return null;
  if (shift?.state === "OPEN") return "Đã mở ca";
  if (!shift || shift.state === "CLOSED") return "Chưa mở ca";
  return "Đang chốt ca";
}

export function initialsOf(name: string | null | undefined): string {
  const words = (name ?? "").trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  const picked = words.length === 1 ? [words[0]] : [words[0], words[words.length - 1]];
  return picked.map((word) => word[0]).join("").toUpperCase();
}

/** A long tab row only fits a narrow screen with inactive tabs as icons. */
export function collapsesInactiveTabs(tabCount: number): boolean {
  return tabCount > 4;
}
