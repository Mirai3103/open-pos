import { BRAND_NAME } from "@/lib/brand";

/** The last store name the server gave, so screens do not flash on load. */
export const STORE_NAME_STORAGE_KEY = "pos_store_name";

function defaultStorage(): Storage | null {
  return typeof localStorage === "undefined" ? null : localStorage;
}

export function readCachedStoreName(storage: Pick<Storage, "getItem"> | null = defaultStorage()): string {
  try {
    return storage?.getItem(STORE_NAME_STORAGE_KEY)?.trim() || BRAND_NAME;
  } catch {
    return BRAND_NAME;
  }
}

export function writeCachedStoreName(name: string, storage: Pick<Storage, "setItem"> | null = defaultStorage()): void {
  if (!name.trim()) return;
  try {
    storage?.setItem(STORE_NAME_STORAGE_KEY, name.trim());
  } catch {
    // A full or denied storage only costs a flash of the fallback name.
  }
}
