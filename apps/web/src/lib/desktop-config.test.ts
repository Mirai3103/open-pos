import { describe, expect, it } from "bun:test";
import { normalizeServerUrlInput, parseDesktopConfigResponse } from "./desktop-config";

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
});
