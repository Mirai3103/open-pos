import { describe, expect, it } from "bun:test";
import { BRAND_NAME } from "@/lib/brand";
import { STORE_NAME_STORAGE_KEY, readCachedStoreName, writeCachedStoreName } from "./store-name";

function memoryStorage(initial: Record<string, string> = {}) {
  const data = { ...initial };
  return {
    data,
    getItem: (key: string) => (key in data ? data[key] : null),
    setItem: (key: string, value: string) => {
      data[key] = value;
    },
  };
}

describe("store name cache", () => {
  it("falls back to the brand name with no storage or no value", () => {
    expect(readCachedStoreName(null)).toBe(BRAND_NAME);
    expect(readCachedStoreName(memoryStorage())).toBe(BRAND_NAME);
  });

  it("returns the last name the server gave", () => {
    expect(readCachedStoreName(memoryStorage({ [STORE_NAME_STORAGE_KEY]: "Quán Mây" }))).toBe("Quán Mây");
  });

  it("writes and ignores blank names", () => {
    const storage = memoryStorage();
    writeCachedStoreName("Quán Mây", storage);
    expect(storage.data[STORE_NAME_STORAGE_KEY]).toBe("Quán Mây");
    writeCachedStoreName("  ", storage);
    expect(storage.data[STORE_NAME_STORAGE_KEY]).toBe("Quán Mây");
  });

  it("survives a storage that throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("denied");
      },
    };
    expect(readCachedStoreName(broken)).toBe(BRAND_NAME);
    expect(() => writeCachedStoreName("x", broken)).not.toThrow();
  });
});
