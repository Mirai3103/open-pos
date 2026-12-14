import { afterEach, describe, expect, it } from "bun:test";
import {
  fetchDesktopConfig,
  normalizeServerUrlInput,
  parseDesktopConfigResponse,
  saveDesktopServerUrl,
  testDesktopServerUrl,
} from "./desktop-config";

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
});

describe("normalizeServerUrlInput", () => {
  it("prepends http:// when scheme is omitted and trims trailing slash", () => {
    expect(normalizeServerUrlInput("192.168.1.50:8080/")).toBe("http://192.168.1.50:8080");
    expect(normalizeServerUrlInput("  http://192.168.1.50:8080///  ")).toBe("http://192.168.1.50:8080");
    expect(normalizeServerUrlInput("https://pos.local:8443/")).toBe("https://pos.local:8443");
  });

  it("returns empty string for blank input", () => {
    expect(normalizeServerUrlInput("   ")).toBe("");
  });
});

describe("parseDesktopConfigResponse", () => {
  it("detects desktop mode only on 200 JSON with isDesktop: true", async () => {
    const okRes = new Response(
      JSON.stringify({ isDesktop: true, serverUrl: null, lockedByEnv: false, appVersion: "v1.0.0" }),
      { status: 200, headers: { "Content-Type": "application/json" } },
    );
    expect(await parseDesktopConfigResponse(okRes)).toEqual({
      isDesktop: true,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "v1.0.0",
    });

    const htmlFallback = new Response("<!doctype html><html></html>", {
      status: 200,
      headers: { "Content-Type": "text/html" },
    });
    expect(await parseDesktopConfigResponse(htmlFallback)).toEqual({
      isDesktop: false,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "",
    });

    const notFound = new Response("not found", { status: 404 });
    expect(await parseDesktopConfigResponse(notFound)).toEqual({
      isDesktop: false,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "",
    });
  });

  it("returns NOT_DESKTOP on malformed JSON", async () => {
    const badJson = new Response("{not-json", {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
    expect(await parseDesktopConfigResponse(badJson)).toEqual({
      isDesktop: false,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "",
    });
  });
});

describe("fetchDesktopConfig", () => {
  it("fetches /_desktop/config with cache: no-store and parses Desktop response", async () => {
    let seenUrl = "";
    let seenInit: RequestInit | undefined;
    globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      seenUrl = String(input);
      seenInit = init;
      return new Response(
        JSON.stringify({
          isDesktop: true,
          serverUrl: "http://192.168.1.50:8080",
          lockedByEnv: true,
          appVersion: "v1.2.3",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }) as typeof fetch;

    const cfg = await fetchDesktopConfig();
    expect(seenUrl).toBe("/_desktop/config");
    expect(seenInit?.cache).toBe("no-store");
    expect(cfg).toEqual({
      isDesktop: true,
      serverUrl: "http://192.168.1.50:8080",
      lockedByEnv: true,
      appVersion: "v1.2.3",
    });
  });

  it("returns NOT_DESKTOP when fetch rejects", async () => {
    globalThis.fetch = (async () => {
      throw new Error("network down");
    }) as typeof fetch;

    expect(await fetchDesktopConfig()).toEqual({
      isDesktop: false,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "",
    });
  });
});

describe("testDesktopServerUrl", () => {
  it("posts serverUrl to /_desktop/test and returns result", async () => {
    let seenUrl = "";
    let seenInit: RequestInit | undefined;
    globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      seenUrl = String(input);
      seenInit = init;
      return new Response(
        JSON.stringify({ ok: true, status: "ok", database: "ok", version: "v1.2.3" }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }) as typeof fetch;

    const res = await testDesktopServerUrl("http://192.168.1.50:8080");
    expect(seenUrl).toBe("/_desktop/test");
    expect(seenInit?.method).toBe("POST");
    expect(seenInit?.body).toBe(JSON.stringify({ serverUrl: "http://192.168.1.50:8080" }));
    expect(res).toEqual({ ok: true, status: "ok", database: "ok", version: "v1.2.3" });
  });
});

describe("saveDesktopServerUrl", () => {
  it("PUTs serverUrl to /_desktop/config and returns updated DesktopConfig", async () => {
    let seenUrl = "";
    let seenInit: RequestInit | undefined;
    globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      seenUrl = String(input);
      seenInit = init;
      return new Response(
        JSON.stringify({
          isDesktop: true,
          serverUrl: "http://192.168.1.50:8080",
          lockedByEnv: false,
          appVersion: "v1.2.3",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }) as typeof fetch;

    const cfg = await saveDesktopServerUrl("http://192.168.1.50:8080");
    expect(seenUrl).toBe("/_desktop/config");
    expect(seenInit?.method).toBe("PUT");
    expect(seenInit?.body).toBe(JSON.stringify({ serverUrl: "http://192.168.1.50:8080" }));
    expect(cfg).toEqual({
      isDesktop: true,
      serverUrl: "http://192.168.1.50:8080",
      lockedByEnv: false,
      appVersion: "v1.2.3",
    });
  });

  it("throws server error message on non-OK response", async () => {
    globalThis.fetch = (async () =>
      new Response(JSON.stringify({ error: "Địa chỉ máy chủ không hợp lệ." }), {
        status: 400,
        headers: { "Content-Type": "application/json" },
      })) as typeof fetch;

    await expect(saveDesktopServerUrl("bad-url")).rejects.toThrow("Địa chỉ máy chủ không hợp lệ.");
  });

  it("throws default error message when non-OK response omits error field", async () => {
    globalThis.fetch = (async () =>
      new Response(JSON.stringify({}), {
        status: 500,
        headers: { "Content-Type": "application/json" },
      })) as typeof fetch;

    await expect(saveDesktopServerUrl("http://192.168.1.50:8080")).rejects.toThrow(
      "Không thể lưu địa chỉ máy chủ.",
    );
  });
});
