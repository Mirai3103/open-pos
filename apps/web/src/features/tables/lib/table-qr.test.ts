import { describe, expect, it } from "bun:test";
import {
  buildGuestTableUrl,
  chunkForPrintPages,
  copyTextWithFallback,
  GUEST_QR_BASE_URL_STORAGE_KEY,
  isLocalhostUrl,
  loadSavedGuestBaseUrl,
  normalizeBaseUrl,
  saveGuestBaseUrl,
  slugifyTableFileName,
} from "./table-qr";

describe("normalizeBaseUrl", () => {
  it("prepends http:// when scheme is omitted", () => {
    expect(normalizeBaseUrl("192.168.1.50:8080")).toEqual({
      ok: true,
      url: "http://192.168.1.50:8080",
    });
  });

  it("handles localhost:port without confusing hostname for a URL scheme", () => {
    expect(normalizeBaseUrl("  localhost:8080/  ")).toEqual({
      ok: true,
      url: "http://localhost:8080",
    });
  });

  it("preserves https:// and strips trailing slashes", () => {
    expect(normalizeBaseUrl("https://may.cafe///")).toEqual({
      ok: true,
      url: "https://may.cafe",
    });
    expect(normalizeBaseUrl("https://may.cafe/pos//")).toEqual({
      ok: true,
      url: "https://may.cafe/pos",
    });
  });

  it("rejects empty and whitespace-only strings", () => {
    expect(normalizeBaseUrl("").ok).toBe(false);
    expect(normalizeBaseUrl("   ").ok).toBe(false);
  });

  it("rejects unsupported schemes, queries, fragments, and malformed hosts", () => {
    expect(normalizeBaseUrl("ftp://192.168.1.50:8080").ok).toBe(false);
    expect(normalizeBaseUrl("javascript:alert(1)").ok).toBe(false);
    expect(normalizeBaseUrl("http://192.168.1.50:8080?x=1").ok).toBe(false);
    expect(normalizeBaseUrl("http://192.168.1.50:8080#top").ok).toBe(false);
    expect(normalizeBaseUrl("http://192.168.1.50 8080").ok).toBe(false);
    expect(normalizeBaseUrl("://broken").ok).toBe(false);
  });
});

describe("buildGuestTableUrl", () => {
  it("strips trailing slashes from baseUrl and builds /guest/t/<token>", () => {
    expect(buildGuestTableUrl("http://192.168.1.50:8080/", "abc123")).toBe(
      "http://192.168.1.50:8080/guest/t/abc123",
    );
  });

  it("normalizes scheme-less baseUrl and encodes special token characters", () => {
    expect(buildGuestTableUrl("192.168.1.50:8080///", "tok/1+2")).toBe(
      "http://192.168.1.50:8080/guest/t/tok%2F1%2B2",
    );
  });
});

describe("isLocalhostUrl", () => {
  it("detects loopback hosts so staff can be reminded to use their LAN IP", () => {
    expect(isLocalhostUrl("http://localhost:8080")).toBe(true);
    expect(isLocalhostUrl("http://127.0.0.1:5173")).toBe(true);
    expect(isLocalhostUrl("http://192.168.1.50:8080")).toBe(false);
    expect(isLocalhostUrl("https://order.maycoffee.vn")).toBe(false);
  });
});

describe("slugifyTableFileName", () => {
  it("produces clean ASCII PNG filenames from Vietnamese table names", () => {
    expect(slugifyTableFileName("Bàn 04")).toBe("qr-ban-04.png");
    expect(slugifyTableFileName("Bàn Đẹp VIP 2")).toBe("qr-ban-dep-vip-2.png");
    expect(slugifyTableFileName("   ", "tbl-9")).toBe("qr-tbl-9.png");
  });
});

describe("guest base URL persistence", () => {
  it("uses the canonical localStorage key", () => {
    expect(GUEST_QR_BASE_URL_STORAGE_KEY).toBe("may-guest-qr-base-url");
  });

  it("loads saved valid URL and falls back to origin when missing or invalid", () => {
    const store = new Map<string, string>();
    const storage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => {
        store.set(k, v);
      },
    };

    expect(loadSavedGuestBaseUrl("http://localhost:5173/", storage)).toBe("http://localhost:5173");
    expect(saveGuestBaseUrl("192.168.1.50:8080/", storage)).toBe(true);
    expect(store.get(GUEST_QR_BASE_URL_STORAGE_KEY)).toBe("http://192.168.1.50:8080");
    expect(loadSavedGuestBaseUrl("http://localhost:5173", storage)).toBe("http://192.168.1.50:8080");

    expect(saveGuestBaseUrl("   ", storage)).toBe(false);
    store.set(GUEST_QR_BASE_URL_STORAGE_KEY, "ftp://bad");
    expect(loadSavedGuestBaseUrl("http://localhost:5173", storage)).toBe("http://localhost:5173");
  });
});

describe("chunkForPrintPages", () => {
  it("groups tables into 2x2 print pages of 4", () => {
    expect(chunkForPrintPages([])).toEqual([]);
    expect(chunkForPrintPages([1, 2, 3])).toEqual([[1, 2, 3]]);
    expect(chunkForPrintPages([1, 2, 3, 4, 5])).toEqual([[1, 2, 3, 4], [5]]);
  });
});

describe("copyTextWithFallback", () => {
  function withDomGlobals(
    overrides: { navigator?: unknown; document?: unknown },
    fn: () => Promise<void>,
  ): Promise<void> {
    const prevNavigatorDesc = Object.getOwnPropertyDescriptor(globalThis, "navigator");
    const prevDocumentDesc = Object.getOwnPropertyDescriptor(globalThis, "document");

    if ("navigator" in overrides) {
      Object.defineProperty(globalThis, "navigator", {
        value: overrides.navigator,
        configurable: true,
        writable: true,
      });
    }
    if ("document" in overrides) {
      Object.defineProperty(globalThis, "document", {
        value: overrides.document,
        configurable: true,
        writable: true,
      });
    }

    return fn().finally(() => {
      if (prevNavigatorDesc) {
        Object.defineProperty(globalThis, "navigator", prevNavigatorDesc);
      } else {
        Reflect.deleteProperty(globalThis, "navigator");
      }
      if (prevDocumentDesc) {
        Object.defineProperty(globalThis, "document", prevDocumentDesc);
      } else {
        Reflect.deleteProperty(globalThis, "document");
      }
    });
  }

  it("uses navigator.clipboard.writeText when available", async () => {
    let copied = "";
    await withDomGlobals(
      {
        navigator: {
          clipboard: {
            writeText: async (text: string) => {
              copied = text;
            },
          },
        },
        document: undefined,
      },
      async () => {
        const ok = await copyTextWithFallback("http://192.168.1.50:8080/guest/t/abc");
        expect(ok).toBe(true);
        expect(copied).toBe("http://192.168.1.50:8080/guest/t/abc");
      },
    );
  });

  it("falls back to off-screen textarea and execCommand when clipboard API rejects", async () => {
    const appended: unknown[] = [];
    const removed: unknown[] = [];
    let selectedRange: [number, number] | null = null;
    let execCommandName = "";

    const fakeTextarea = {
      value: "",
      style: {} as Record<string, string>,
      attributes: {} as Record<string, string>,
      setAttribute(name: string, val: string) {
        this.attributes[name] = val;
      },
      focus() {},
      select() {},
      setSelectionRange(start: number, end: number) {
        selectedRange = [start, end];
      },
    };

    const fakeDocument = {
      body: {
        appendChild(node: unknown) {
          appended.push(node);
        },
        removeChild(node: unknown) {
          removed.push(node);
        },
      },
      createElement(tag: string) {
        expect(tag).toBe("textarea");
        return fakeTextarea;
      },
      execCommand(cmd: string) {
        execCommandName = cmd;
        return true;
      },
    };

    await withDomGlobals(
      {
        navigator: {
          clipboard: {
            writeText: async () => {
              throw new Error("NotAllowedError");
            },
          },
        },
        document: fakeDocument,
      },
      async () => {
        const url = "http://192.168.1.50:8080/guest/t/tok123";
        const ok = await copyTextWithFallback(url);
        expect(ok).toBe(true);
        expect(fakeTextarea.value).toBe(url);
        expect(fakeTextarea.attributes.readonly).toBe("");
        expect(selectedRange).toEqual([0, url.length]);
        expect(execCommandName).toBe("copy");
        expect(appended).toEqual([fakeTextarea]);
        expect(removed).toEqual([fakeTextarea]);
      },
    );
  });

  it("returns false when both clipboard API and execCommand fallback fail", async () => {
    const removed: unknown[] = [];
    const fakeTextarea = {
      value: "",
      style: {} as Record<string, string>,
      setAttribute() {},
      focus() {},
      select() {},
      setSelectionRange() {},
    };
    const fakeDocument = {
      body: {
        appendChild() {},
        removeChild(node: unknown) {
          removed.push(node);
        },
      },
      createElement: () => fakeTextarea,
      execCommand: () => false,
    };

    await withDomGlobals(
      {
        navigator: {},
        document: fakeDocument,
      },
      async () => {
        const ok = await copyTextWithFallback("http://192.168.1.50:8080/guest/t/tok123");
        expect(ok).toBe(false);
        expect(removed).toEqual([fakeTextarea]);
      },
    );

    await withDomGlobals(
      {
        navigator: {},
        document: undefined,
      },
      async () => {
        const ok = await copyTextWithFallback("http://192.168.1.50:8080/guest/t/tok123");
        expect(ok).toBe(false);
      },
    );
  });
});
