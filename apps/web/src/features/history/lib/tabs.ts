export type HistoryTabTo = "/history" | "/history/audit";

export interface HistoryTab {
  to: HistoryTabTo;
  label: string;
  capability: string;
}

/** Both tabs exist and route somewhere; the single source for the tab bar and the route guards. */
export const HISTORY_TABS: readonly HistoryTab[] = [
  { to: "/history", label: "Đơn đã bán", capability: "sales.operate" },
  { to: "/history/audit", label: "Nhật ký", capability: "audit.inspect" },
];

export function permittedHistoryTabs(held: readonly string[]): HistoryTab[] {
  return HISTORY_TABS.filter((tab) => held.includes(tab.capability));
}
