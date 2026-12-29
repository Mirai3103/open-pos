import { existsSync, readFileSync } from "node:fs";
import { dirname, extname, isAbsolute, resolve } from "node:path";

export interface RawBrandConfig {
  $schema?: string;
  store?: {
    name?: string;
    transferPrefix?: string;
  };
  app?: {
    name?: string;
    companyName?: string;
    copyright?: string;
    desktop?: {
      name?: string;
      description?: string;
      windowTitle?: string;
    };
    launcher?: {
      name?: string;
      description?: string;
      windowTitle?: string;
    };
    android?: {
      name?: string;
    };
  };
  assets?: {
    logoFull?: string;
    logoMark?: string;
    logoMonochrome?: boolean;
    favicon?: string;
    desktopIcon?: string;
    launcherIcon?: string;
  };
}

export interface ResolvedBrandConfig {
  store: {
    name: string;
    transferPrefix: string;
  };
  app: {
    name: string;
    companyName: string;
    copyright: string;
    desktop: {
      name: string;
      description: string;
      windowTitle: string;
    };
    launcher: {
      name: string;
      description: string;
      windowTitle: string;
    };
    android: {
      name: string;
    };
  };
  assets: {
    logoFull: string;
    logoMark: string;
    logoMonochrome: boolean;
    favicon: string;
    desktopIcon: string;
    launcherIcon: string;
  };
  sources: string[];
}

export interface ResolveBrandOptions {
  repoRoot?: string;
  envBrandConfig?: string;
  envBrandConfigJson?: string;
  ignoreLocal?: boolean;
}

const DEFAULT_REPO_ROOT = resolve(import.meta.dirname, "..");
const LOGO_EXTENSIONS = new Set([".svg", ".png", ".webp", ".jpg", ".jpeg"]);
const FAVICON_EXTENSIONS = new Set([".svg", ".png", ".ico"]);
const TRANSFER_PREFIX_RE = /^[A-Z]{2,5}$/;

function parseBrandJson(text: string, label: string): RawBrandConfig {
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch (err) {
    throw new Error(`Failed to parse brand config ${label}: ${(err as Error).message}`);
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error(`Failed to parse brand config ${label}: Root JSON value must be an object`);
  }
  return parsed as RawBrandConfig;
}

function readJsonFile(filePath: string): RawBrandConfig {
  let text: string;
  try {
    text = readFileSync(filePath, "utf8");
  } catch (err) {
    throw new Error(`Failed to read brand config ${filePath}: ${(err as Error).message}`);
  }
  return parseBrandJson(text, filePath);
}

function resolveAssetPath(
  rawPath: string,
  preferredBaseDir: string,
  repoRoot: string,
  field: string,
): string {
  const candidates = isAbsolute(rawPath)
    ? [rawPath]
    : [resolve(preferredBaseDir, rawPath), resolve(repoRoot, rawPath)];
  for (const candidate of candidates) {
    if (existsSync(candidate)) {
      return candidate;
    }
  }
  throw new Error(
    `Brand asset "${field}" not found: "${rawPath}" (checked ${candidates.join(", ")})`,
  );
}

function validateExt(filePath: string, allowed: Set<string>, field: string): void {
  const ext = extname(filePath).toLowerCase();
  if (!allowed.has(ext)) {
    throw new Error(
      `Brand asset "${field}" (${filePath}) must use one of: ${[...allowed].join(", ")}`,
    );
  }
}

export function resolveBrandConfig(options: ResolveBrandOptions = {}): ResolvedBrandConfig {
  const repoRoot = options.repoRoot ?? DEFAULT_REPO_ROOT;
  const basePath = resolve(repoRoot, "brand.json");
  if (!existsSync(basePath)) {
    throw new Error(`Default brand config not found at ${basePath}`);
  }
  const base = readJsonFile(basePath);
  const sources = [basePath];

  const envJsonRaw =
    options.envBrandConfigJson !== undefined
      ? options.envBrandConfigJson
      : (process.env.BRAND_CONFIG_JSON ?? "");
  const envPathRaw =
    options.envBrandConfig !== undefined ? options.envBrandConfig : (process.env.BRAND_CONFIG ?? "");
  let overridePath: string | undefined;
  let override: RawBrandConfig = {};

  if (envJsonRaw.trim() !== "") {
    override = parseBrandJson(envJsonRaw, "BRAND_CONFIG_JSON");
  } else if (envPathRaw.trim() !== "") {
    const trimmed = envPathRaw.trim();
    if (trimmed.startsWith("{")) {
      override = parseBrandJson(trimmed, "BRAND_CONFIG");
    } else {
      const cwdCandidate = resolve(process.cwd(), trimmed);
      const rootCandidate = resolve(repoRoot, trimmed);
      overridePath = existsSync(cwdCandidate)
        ? cwdCandidate
        : existsSync(rootCandidate)
          ? rootCandidate
          : cwdCandidate;
      if (!existsSync(overridePath)) {
        throw new Error(`BRAND_CONFIG file not found: ${overridePath}`);
      }
      override = readJsonFile(overridePath);
      sources.push(overridePath);
    }
  } else if (!options.ignoreLocal) {
    const localPath = resolve(repoRoot, "brand.local.json");
    if (existsSync(localPath)) {
      overridePath = localPath;
      override = readJsonFile(localPath);
      sources.push(localPath);
    }
  }

  const overrideDir = overridePath ? dirname(overridePath) : repoRoot;

  // Store
  const storeName = (override.store?.name ?? base.store?.name ?? "").trim();
  if (storeName.length < 1 || storeName.length > 80) {
    throw new Error(`store.name must be 1–80 characters (got "${storeName}")`);
  }
  const transferPrefix = (override.store?.transferPrefix ?? base.store?.transferPrefix ?? "").trim();
  if (!TRANSFER_PREFIX_RE.test(transferPrefix)) {
    throw new Error(
      `store.transferPrefix must match ^[A-Z]{2,5}$ (got "${transferPrefix}")`,
    );
  }

  // App metadata with derived defaults when override changes app.name
  const appNameOverridden = override.app?.name !== undefined;
  const appName = (override.app?.name ?? base.app?.name ?? "").trim();
  if (appName.length < 1 || appName.length > 80) {
    throw new Error(`app.name must be 1–80 characters (got "${appName}")`);
  }
  const companyName = (
    override.app?.companyName ??
    (appNameOverridden ? appName : base.app?.companyName ?? appName)
  ).trim();
  const copyright = (
    override.app?.copyright ??
    (appNameOverridden ? `(c) 2026, ${appName}` : base.app?.copyright ?? `(c) 2026, ${appName}`)
  ).trim();

  const desktopName = (
    override.app?.desktop?.name ??
    (appNameOverridden ? appName : base.app?.desktop?.name ?? appName)
  ).trim();
  const desktopDesc = (
    override.app?.desktop?.description ??
    (appNameOverridden ? `${desktopName} desktop app` : base.app?.desktop?.description ?? `${desktopName} desktop app`)
  ).trim();
  const desktopWindowTitle = (
    override.app?.desktop?.windowTitle ??
    (appNameOverridden ? desktopName : base.app?.desktop?.windowTitle ?? desktopName)
  ).trim();

  const launcherName = (
    override.app?.launcher?.name ??
    (appNameOverridden ? `${appName} Launcher` : base.app?.launcher?.name ?? `${appName} Launcher`)
  ).trim();
  const launcherDesc = (
    override.app?.launcher?.description ??
    (appNameOverridden ? launcherName : base.app?.launcher?.description ?? launcherName)
  ).trim();
  const launcherWindowTitle = (
    override.app?.launcher?.windowTitle ??
    (appNameOverridden ? launcherName : base.app?.launcher?.windowTitle ?? launcherName)
  ).trim();

  const androidName = (
    override.app?.android?.name ??
    (appNameOverridden ? appName : base.app?.android?.name ?? appName)
  ).trim();
  if (androidName.length < 1 || androidName.length > 80) {
    throw new Error(`app.android.name must be 1–80 characters (got "${androidName}")`);
  }

  // Assets with smart cross-fallbacks
  const ovAssets = override.assets ?? {};
  const baseAssets = base.assets ?? {};

  const rawLogoFull = ovAssets.logoFull ?? ovAssets.logoMark ?? baseAssets.logoFull ?? baseAssets.logoMark;
  const rawLogoMark = ovAssets.logoMark ?? ovAssets.logoFull ?? baseAssets.logoMark ?? baseAssets.logoFull;
  if (!rawLogoFull || !rawLogoMark) {
    throw new Error("assets.logoFull or assets.logoMark must be configured");
  }
  const logoFull = resolveAssetPath(
    rawLogoFull,
    ovAssets.logoFull || ovAssets.logoMark ? overrideDir : repoRoot,
    repoRoot,
    "assets.logoFull",
  );
  const logoMark = resolveAssetPath(
    rawLogoMark,
    ovAssets.logoMark || ovAssets.logoFull ? overrideDir : repoRoot,
    repoRoot,
    "assets.logoMark",
  );
  validateExt(logoFull, LOGO_EXTENSIONS, "assets.logoFull");
  validateExt(logoMark, LOGO_EXTENSIONS, "assets.logoMark");

  const logoOverridden = ovAssets.logoFull !== undefined || ovAssets.logoMark !== undefined;
  const rawFavicon = ovAssets.favicon ?? (logoOverridden ? rawLogoMark : baseAssets.favicon ?? rawLogoMark);
  const favicon = resolveAssetPath(
    rawFavicon,
    ovAssets.favicon || logoOverridden ? overrideDir : repoRoot,
    repoRoot,
    "assets.favicon",
  );
  validateExt(favicon, FAVICON_EXTENSIONS, "assets.favicon");

  const rawDesktopIcon =
    ovAssets.desktopIcon ?? ovAssets.launcherIcon ?? baseAssets.desktopIcon ?? baseAssets.launcherIcon;
  const rawLauncherIcon =
    ovAssets.launcherIcon ?? ovAssets.desktopIcon ?? baseAssets.launcherIcon ?? baseAssets.desktopIcon;
  if (!rawDesktopIcon || !rawLauncherIcon) {
    throw new Error("assets.desktopIcon or assets.launcherIcon must be configured");
  }
  const desktopIcon = resolveAssetPath(
    rawDesktopIcon,
    ovAssets.desktopIcon || ovAssets.launcherIcon ? overrideDir : repoRoot,
    repoRoot,
    "assets.desktopIcon",
  );
  const launcherIcon = resolveAssetPath(
    rawLauncherIcon,
    ovAssets.launcherIcon || ovAssets.desktopIcon ? overrideDir : repoRoot,
    repoRoot,
    "assets.launcherIcon",
  );
  validateExt(desktopIcon, new Set([".png"]), "assets.desktopIcon");
  validateExt(launcherIcon, new Set([".png"]), "assets.launcherIcon");

  const bothSvg =
    extname(logoFull).toLowerCase() === ".svg" && extname(logoMark).toLowerCase() === ".svg";
  const requestedMonochrome = ovAssets.logoMonochrome ?? baseAssets.logoMonochrome ?? true;
  const logoMonochrome = bothSvg && requestedMonochrome;

  return {
    store: { name: storeName, transferPrefix },
    app: {
      name: appName,
      companyName,
      copyright,
      desktop: { name: desktopName, description: desktopDesc, windowTitle: desktopWindowTitle },
      launcher: { name: launcherName, description: launcherDesc, windowTitle: launcherWindowTitle },
      android: { name: androidName },
    },
    assets: {
      logoFull,
      logoMark,
      logoMonochrome,
      favicon,
      desktopIcon,
      launcherIcon,
    },
    sources,
  };
}

export function getBrandValue(config: ResolvedBrandConfig, dotPath: string): string {
  let cur: unknown = config;
  for (const part of dotPath.split(".")) {
    if (cur && typeof cur === "object" && part in cur) {
      cur = (cur as Record<string, unknown>)[part];
    } else {
      throw new Error(`Unknown brand config key: "${dotPath}"`);
    }
  }
  if (typeof cur !== "string" && typeof cur !== "boolean") {
    throw new Error(`Brand config key "${dotPath}" is not a scalar value`);
  }
  return String(cur);
}
