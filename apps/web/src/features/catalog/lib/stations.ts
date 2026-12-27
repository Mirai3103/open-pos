// apps/web/src/features/catalog/lib/stations.ts
import type { PreparationStation } from "../api/use-stations";
import type { CatCategory } from "./catalog-model";
import type { FieldErrors } from "./validation";

export const MAX_STATION_NAME = 60;

export interface StationDraft {
  name: string;
  displayOrder: number;
}

export function countAssignedCategories(categories: readonly CatCategory[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const c of categories) {
    if (!c.preparationStationId) continue;
    counts.set(c.preparationStationId, (counts.get(c.preparationStationId) ?? 0) + 1);
  }
  return counts;
}

export function nextStationDisplayOrder(stations: readonly PreparationStation[]): number {
  const max = stations.reduce((acc, s) => Math.max(acc, s.displayOrder), 0);
  return Math.min(max + 1, 9999);
}

const RESERVED_STATION_NAME_KEYS = new Set(["__unassigned__", "quầy chung"]);

export function validateStationDraft(draft: StationDraft): FieldErrors {
  const errors: FieldErrors = {};
  const trimmed = draft.name.trim();
  const normalizedKey = trimmed.toLowerCase().replace(/\s+/g, " ");
  if (!trimmed) {
    errors.name = "Vui lòng nhập tên quầy";
  } else if (Array.from(trimmed).length > MAX_STATION_NAME) {
    errors.name = `Tên quầy tối đa ${MAX_STATION_NAME} ký tự`;
  } else if (RESERVED_STATION_NAME_KEYS.has(normalizedKey)) {
    errors.name = "Tên này dành cho nhóm chưa gán quầy, vui lòng chọn tên khác";
  }
  if (!Number.isInteger(draft.displayOrder) || draft.displayOrder < 0 || draft.displayOrder > 9999) {
    errors.displayOrder = "Thứ tự hiển thị từ 0 đến 9999";
  }
  return errors;
}

export function retireStationWarning(assignedCount: number): string {
  if (assignedCount > 0) {
    return `Hiện có ${assignedCount} danh mục đang gán vào quầy này. Khi ngừng sử dụng, các danh mục đó sẽ tự động chuyển về Quầy chung. Thao tác không thể hoàn tác.`;
  }
  return "Chưa có danh mục nào gán vào quầy này. Thao tác ngừng sử dụng không thể hoàn tác.";
}
