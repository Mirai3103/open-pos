import { readFileSync } from "node:fs";
import { extname, resolve } from "node:path";
import type { Plugin } from "vite";
import { resolveBrandConfig, type ResolvedBrandConfig } from "./brand-config.ts";

export type BrandLogoAsset =
  | { kind: "svg-inline"; viewBox: string; innerHtml: string }
  | { kind: "img"; src: string };

export interface BrandRuntimePayload {
  storeName: string;
  appName: string;
  logoFull: BrandLogoAsset;
  logoMark: BrandLogoAsset;
}

const MIME_BY_EXT: Record<string, string> = {
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".webp": "image/webp",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".ico": "image/x-icon",
};

function mimeFor(filePath: string): string {
  return MIME_BY_EXT[extname(filePath).toLowerCase()] ?? "application/octet-stream";
}

function escapeHtml(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function parseInlineSvg(filePath: string): BrandLogoAsset {
  const raw = readFileSync(filePath, "utf8");
  const openMatch = raw.match(/<svg\b([^>]*)>/i);
  const closeIdx = raw.toLowerCase().lastIndexOf("</svg>");
  if (!openMatch || closeIdx === -1) {
    throw new Error(
      `Invalid SVG file ${filePath}: missing <svg> root element. Provide a valid SVG or set logoMonochrome: false.`,
    );
  }
  const attrs = openMatch[1];
  const viewBoxMatch = attrs.match(/\bviewBox\s*=\s*["']([^"']+)["']/i);
  if (!viewBoxMatch) {
    throw new Error(
      `SVG file ${filePath} is missing a viewBox attribute. Add viewBox or set logoMonochrome: false.`,
    );
  }
  const bodyStart = openMatch.index! + openMatch[0].length;
  const innerHtml = raw.slice(bodyStart, closeIdx).trim();
  return {
    kind: "svg-inline",
    viewBox: viewBoxMatch[1].trim(),
    innerHtml,
  };
}

function toDataUri(filePath: string): BrandLogoAsset {
  const buf = readFileSync(filePath);
  const mime = mimeFor(filePath);
  return {
    kind: "img",
    src: `data:${mime};base64,${buf.toString("base64")}`,
  };
}

function buildLogoAsset(filePath: string, monochrome: boolean): BrandLogoAsset {
  if (monochrome && extname(filePath).toLowerCase() === ".svg") {
    return parseInlineSvg(filePath);
  }
  return toDataUri(filePath);
}

export function buildBrandRuntimePayload(config: ResolvedBrandConfig): BrandRuntimePayload {
  return {
    storeName: config.store.name,
    appName: config.app.name,
    logoFull: buildLogoAsset(config.assets.logoFull, config.assets.logoMonochrome),
    logoMark: buildLogoAsset(config.assets.logoMark, config.assets.logoMonochrome),
  };
}

export function transformBrandHtml(
  html: string,
  storeName: string,
  base: string,
  faviconFileName: string,
  faviconMime: string,
): string {
  const normalizedBase = base.endsWith("/") ? base : `${base}/`;
  const faviconTag = `<link rel="icon" type="${faviconMime}" href="${normalizedBase}${faviconFileName}" />`;
  const withoutOldIcon = html.replace(/<link\b[^>]*rel=["']icon["'][^>]*>\s*/gi, "");
  const withTitle = withoutOldIcon.replace(
    /<title>[\s\S]*?<\/title>/i,
    () => `<title>${escapeHtml(storeName)}</title>`,
  );
  return withTitle.replace(
    /<head([^>]*)>/i,
    (_, attrs: string) => `<head${attrs}>\n    ${faviconTag}`,
  );
}

export function openPosBrandPlugin(options: { repoRoot?: string } = {}): Plugin {
  const repoRoot = options.repoRoot ?? resolve(import.meta.dirname, "..");
  let brand = resolveBrandConfig({ repoRoot });
  let base = "/";

  const faviconExt = () => extname(brand.assets.favicon).toLowerCase() || ".svg";
  const faviconFileName = () => `favicon${faviconExt()}`;

  return {
    name: "open-pos-brand",
    config() {
      brand = resolveBrandConfig({ repoRoot });
      const payload = buildBrandRuntimePayload(brand);
      return {
        define: {
          __BRAND_CONFIG__: JSON.stringify(payload),
        },
      };
    },
    configResolved(resolved) {
      base = resolved.base || "/";
    },
    transformIndexHtml(html) {
      return transformBrandHtml(
        html,
        brand.store.name,
        base,
        faviconFileName(),
        mimeFor(brand.assets.favicon),
      );
    },
    configureServer(server) {
      const watchPaths = [
        ...new Set(
          [
            resolve(repoRoot, "brand.json"),
            resolve(repoRoot, "brand.local.json"),
            ...brand.sources,
            brand.assets.logoFull,
            brand.assets.logoMark,
            brand.assets.favicon,
          ].map((p) => resolve(p)),
        ),
      ];
      for (const p of watchPaths) {
        server.watcher.add(p);
      }
      server.watcher.on("change", (changed) => {
        if (watchPaths.includes(resolve(changed))) {
          server.restart();
        }
      });

      server.middlewares.use((req, res, next) => {
        const normalizedBase = base.endsWith("/") ? base : `${base}/`;
        const targetUrl = `${normalizedBase}${faviconFileName()}`;
        const reqPath = (req.url ?? "").split("?")[0];
        if (reqPath === targetUrl) {
          res.setHeader("Content-Type", mimeFor(brand.assets.favicon));
          res.end(readFileSync(brand.assets.favicon));
          return;
        }
        next();
      });
    },
    generateBundle() {
      this.emitFile({
        type: "asset",
        fileName: faviconFileName(),
        source: readFileSync(brand.assets.favicon),
      });
    },
  };
}
