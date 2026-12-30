import { describe, expect, it } from "bun:test";
import { downloadBlobFile } from "./download-blob";

describe("downloadBlobFile", () => {
  it("creates an object URL, clicks a hidden anchor, removes it, and revokes the URL later", () => {
    const clicks: number[] = [];
    const removed: number[] = [];
    const revoked: string[] = [];
    let createdBlob: Blob | null = null;
    let revokedAfterMs = -1;

    const hadDocument = "document" in globalThis;
    const hadWindow = "window" in globalThis;
    const originalDocument = globalThis.document;
    const originalWindow = globalThis.window;
    const originalCreate = URL.createObjectURL;
    const originalRevoke = URL.revokeObjectURL;

    const anchor = {
      href: "",
      download: "",
      style: { display: "" } as Record<string, string>,
      click() {
        clicks.push(1);
      },
      remove() {
        removed.push(1);
      },
    };
    const body = {
      children: [] as unknown[],
      appendChild(node: unknown) {
        this.children.push(node);
        return node;
      },
    };

    Object.defineProperty(globalThis, "document", {
      configurable: true,
      value: {
        createElement(tag: string) {
          expect(tag).toBe("a");
          return anchor;
        },
        body,
      },
    });
    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: {
        setTimeout(fn: () => void, ms: number) {
          revokedAfterMs = ms;
          fn();
          return 1;
        },
      },
    });
    URL.createObjectURL = (blob: Blob) => {
      createdBlob = blob;
      return "blob:test-url";
    };
    URL.revokeObjectURL = (url: string) => {
      revoked.push(url);
    };

    try {
      const blob = new Blob(["hello"], { type: "application/vnd.ms-excel" });
      downloadBlobFile(blob, "bao-cao.xlsx");

      expect(createdBlob).toBe(blob);
      expect(anchor.download).toBe("bao-cao.xlsx");
      expect(anchor.href).toBe("blob:test-url");
      expect(anchor.style.display).toBe("none");
      expect(clicks.length).toBe(1);
      expect(removed.length).toBe(1);
      expect(revoked).toEqual(["blob:test-url"]);
      expect(revokedAfterMs).toBe(1000);
      expect(body.children.length).toBe(1);
    } finally {
      if (hadDocument) Object.defineProperty(globalThis, "document", { configurable: true, value: originalDocument });
      else delete (globalThis as { document?: unknown }).document;
      if (hadWindow) Object.defineProperty(globalThis, "window", { configurable: true, value: originalWindow });
      else delete (globalThis as { window?: unknown }).window;
      URL.createObjectURL = originalCreate;
      URL.revokeObjectURL = originalRevoke;
    }
  });

  it("throws a Vietnamese message when the browser DOM is unavailable", () => {
    const hadDocument = "document" in globalThis;
    const hadWindow = "window" in globalThis;
    const originalDocument = globalThis.document;
    const originalWindow = globalThis.window;
    Object.defineProperty(globalThis, "document", { configurable: true, value: undefined });
    Object.defineProperty(globalThis, "window", { configurable: true, value: undefined });
    try {
      expect(() => downloadBlobFile(new Blob(["x"]), "x.xlsx")).toThrow(
        "Trình duyệt không hỗ trợ tải xuống tập tin Excel.",
      );
    } finally {
      if (hadDocument) Object.defineProperty(globalThis, "document", { configurable: true, value: originalDocument });
      else delete (globalThis as { document?: unknown }).document;
      if (hadWindow) Object.defineProperty(globalThis, "window", { configurable: true, value: originalWindow });
      else delete (globalThis as { window?: unknown }).window;
    }
  });
});
