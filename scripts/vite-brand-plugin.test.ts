import { afterEach, describe, expect, test } from "bun:test";
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { resolveBrandConfig } from "./brand-config";
import {
  buildBrandRuntimePayload,
  openPosBrandPlugin,
  transformBrandHtml,
} from "./vite-brand-plugin";

const REPO_ROOT = resolve(import.meta.dir, "..");
const BRAND = JSON.parse(readFileSync(join(REPO_ROOT, "brand.json"), "utf8"));
const tempDirs: string[] = [];

function makeTempWorkspace(): string {
  const dir = mkdtempSync(join(tmpdir(), "openpos-vite-brand-"));
  tempDirs.push(dir);
  cpSync(join(REPO_ROOT, "brand.json"), join(dir, "brand.json"));
  cpSync(join(REPO_ROOT, "resources/brand/default"), join(dir, "resources/brand/default"), {
    recursive: true,
  });
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    rmSync(tempDirs.pop()!, { recursive: true, force: true });
  }
});

describe("buildBrandRuntimePayload", () => {
  test("extracts svg-inline for default monochrome SVG logos", () => {
    const cfg = resolveBrandConfig({ repoRoot: REPO_ROOT, ignoreLocal: true });
    const payload = buildBrandRuntimePayload(cfg);
    expect(payload.storeName).toBe("The MAY Coffee");
    expect(payload.appName).toBe(BRAND.app.name);
    expect(payload.logoFull.kind).toBe("svg-inline");
    expect(payload.logoMark.kind).toBe("svg-inline");
    if (payload.logoMark.kind === "svg-inline") {
      expect(payload.logoMark.viewBox).toContain("446.3");
      expect(payload.logoMark.innerHtml).toContain("<path");
    }
  });

  test("returns img data URI for PNG logo", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "logo.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ store: { name: "Roast Lab" }, assets: { logoFull: "logo.png" } }),
    );
    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    const payload = buildBrandRuntimePayload(cfg);
    expect(payload.logoFull.kind).toBe("img");
    expect(payload.logoMark.kind).toBe("img");
    if (payload.logoFull.kind === "img") {
      expect(payload.logoFull.src.startsWith("data:image/png;base64,")).toBe(true);
    }
  });

  test("returns img data URI for color SVG when logoMonochrome is false", () => {
    const root = makeTempWorkspace();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { logoMonochrome: false } }),
    );
    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    const payload = buildBrandRuntimePayload(cfg);
    expect(payload.logoFull.kind).toBe("img");
    if (payload.logoFull.kind === "img") {
      expect(payload.logoFull.src.startsWith("data:image/svg+xml;base64,")).toBe(true);
    }
  });

  test("transformBrandHtml updates title and injects favicon link", () => {
    const html = `<!doctype html><html><head><title>Old</title></head><body></body></html>`;
    const out = transformBrandHtml(html, "Sun & Moon Cafe", "/guest/", "favicon.png", "image/png");
    expect(out).toContain("<title>Sun &amp; Moon Cafe</title>");
    expect(out).toContain('<link rel="icon" type="image/png" href="/guest/favicon.png" />');
  });

  test("transformBrandHtml removes existing icon links and preserves dollar signs in storeName", () => {
    const html = `<!doctype html><html><head><link rel="icon" href="/old.ico" /><title>Old</title></head><body></body></html>`;
    const out = transformBrandHtml(html, "Cafe $$ & $1", "/app", "favicon.svg", "image/svg+xml");
    expect(out).not.toContain("/old.ico");
    expect(out).toContain("<title>Cafe $$ &amp; $1</title>");
    expect(out).toContain('<link rel="icon" type="image/svg+xml" href="/app/favicon.svg" />');
  });

  test("fails fast on invalid monochrome SVG without viewBox or svg root", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "bad-no-svg.svg"), "<div>not an svg</div>");
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { logoFull: "bad-no-svg.svg" } }),
    );
    const cfgNoSvg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    expect(() => buildBrandRuntimePayload(cfgNoSvg)).toThrow(/missing <svg> root element/);

    writeFileSync(join(root, "bad-no-viewbox.svg"), '<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>');
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { logoFull: "bad-no-viewbox.svg" } }),
    );
    const cfgNoViewBox = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    expect(() => buildBrandRuntimePayload(cfgNoViewBox)).toThrow(/missing a viewBox attribute/);
  });

  test("openPosBrandPlugin wires config, transformIndexHtml, and generateBundle", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "fav.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ store: { name: "Moon Roasters" }, assets: { favicon: "fav.png" } }),
    );

    const prevEnv = process.env.BRAND_CONFIG;
    process.env.BRAND_CONFIG = "";
    try {
      const plugin = openPosBrandPlugin({ repoRoot: root });
      expect(plugin.name).toBe("open-pos-brand");

      const configHook = plugin.config as () => { define: Record<string, string> };
      const configResult = configHook();
      const parsed = JSON.parse(configResult.define.__BRAND_CONFIG__);
      expect(parsed.storeName).toBe("Moon Roasters");
      expect(parsed.logoFull.kind).toBe("svg-inline");

      const configResolvedHook = plugin.configResolved as (resolved: { base: string }) => void;
      configResolvedHook({ base: "/guest/" });

      const transformHook = plugin.transformIndexHtml as (html: string) => string;
      const html = transformHook("<!doctype html><html><head><title>App</title></head></html>");
      expect(html).toContain("<title>Moon Roasters</title>");
      expect(html).toContain('<link rel="icon" type="image/png" href="/guest/favicon.png" />');

      const emitted: Array<{ type: string; fileName: string; source: Uint8Array }> = [];
      const generateBundleHook = plugin.generateBundle as {
        call: (ctx: { emitFile: (asset: { type: string; fileName: string; source: Uint8Array }) => void }) => void;
      };
      generateBundleHook.call({
        emitFile(asset) {
          emitted.push(asset);
        },
      });
      expect(emitted).toHaveLength(1);
      expect(emitted[0].fileName).toBe("favicon.png");
      expect(Buffer.from(emitted[0].source)).toEqual(Buffer.from([0x89, 0x50, 0x4e, 0x47]));

      const watched: string[] = [];
      let changeHandler: ((file: string) => void) | undefined;
      let restartCount = 0;
      let middleware:
        | ((
            req: { url?: string },
            res: { setHeader: (k: string, v: string) => void; end: (b: Buffer) => void },
            next: () => void,
          ) => void)
        | undefined;

      const configureServerHook = plugin.configureServer as (server: {
        watcher: { add: (p: string) => void; on: (ev: string, cb: (f: string) => void) => void };
        restart: () => void;
        middlewares: { use: (fn: NonNullable<typeof middleware>) => void };
      }) => void;
      configureServerHook({
        watcher: {
          add(p) {
            watched.push(p);
          },
          on(ev, cb) {
            if (ev === "change") changeHandler = cb;
          },
        },
        restart() {
          restartCount += 1;
        },
        middlewares: {
          use(fn) {
            middleware = fn;
          },
        },
      });

      expect(watched).toContain(join(root, "brand.json"));
      expect(watched).toContain(join(root, "brand.local.json"));
      expect(watched).toContain(join(root, "fav.png"));

      changeHandler?.(join(root, "unrelated.ts"));
      expect(restartCount).toBe(0);
      changeHandler?.(join(root, "brand.local.json"));
      expect(restartCount).toBe(1);

      const headers: Record<string, string> = {};
      let body: Buffer | undefined;
      let nextCalled = false;
      middleware?.(
        { url: "/guest/favicon.png?v=1" },
        {
          setHeader(k, v) {
            headers[k] = v;
          },
          end(b) {
            body = b;
          },
        },
        () => {
          nextCalled = true;
        },
      );
      expect(nextCalled).toBe(false);
      expect(headers["Content-Type"]).toBe("image/png");
      expect(body).toEqual(Buffer.from([0x89, 0x50, 0x4e, 0x47]));

      middleware?.(
        { url: "/guest/other.png" },
        { setHeader() {}, end() {} },
        () => {
          nextCalled = true;
        },
      );
      expect(nextCalled).toBe(true);
    } finally {
      if (prevEnv === undefined) {
        delete process.env.BRAND_CONFIG;
      } else {
        process.env.BRAND_CONFIG = prevEnv;
      }
    }
  });

  test("openPosBrandPlugin defaults repoRoot to repository root", () => {
    const prevEnv = process.env.BRAND_CONFIG;
    const prevJson = process.env.BRAND_CONFIG_JSON;
    process.env.BRAND_CONFIG = "";
    process.env.BRAND_CONFIG_JSON = "";
    try {
      const expected = resolveBrandConfig({
        repoRoot: REPO_ROOT,
        envBrandConfig: "",
        envBrandConfigJson: "",
      });
      const plugin = openPosBrandPlugin();
      const configHook = plugin.config as () => { define: Record<string, string> };
      const parsed = JSON.parse(configHook().define.__BRAND_CONFIG__);
      expect(parsed.appName).toBe(expected.app.name);
      expect(parsed.storeName).toBe(expected.store.name);
      expect(parsed.logoFull.kind).toBe("svg-inline");
    } finally {
      if (prevEnv === undefined) {
        delete process.env.BRAND_CONFIG;
      } else {
        process.env.BRAND_CONFIG = prevEnv;
      }
      if (prevJson === undefined) {
        delete process.env.BRAND_CONFIG_JSON;
      } else {
        process.env.BRAND_CONFIG_JSON = prevJson;
      }
    }
  });
});
