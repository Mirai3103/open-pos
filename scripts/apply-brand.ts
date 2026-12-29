import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, extname, relative, resolve } from "node:path";
import { renderAndroidBrandXml, renderAndroidLauncherIcons } from "./android-brand";
import { getBrandValue, resolveBrandConfig } from "./brand-config";

export interface ApplyBrandOptions {
  repoRoot?: string;
  check?: boolean;
  reset?: boolean;
  envBrandConfig?: string;
  envBrandConfigJson?: string;
}

function detectEol(content: string): string {
  return content.includes("\r\n") ? "\r\n" : "\n";
}

function detectTrailingNewline(content: string): string {
  if (content.endsWith("\r\n")) return "\r\n";
  if (content.endsWith("\n")) return "\n";
  return "";
}

function formatJsonLike(raw: string, data: unknown, indent: string | number, defaultTrailing = false): string {
  const eol = detectEol(raw);
  const trailing = detectTrailingNewline(raw) || (defaultTrailing ? eol : "");
  return JSON.stringify(data, null, indent).replaceAll("\n", eol) + trailing;
}

function syncTextFile(
  filePath: string,
  nextContent: string,
  check: boolean,
  changed: string[],
  repoRoot: string,
): void {
  const prev = existsSync(filePath) ? readFileSync(filePath, "utf8") : undefined;
  if (prev === nextContent) return;
  changed.push(relative(repoRoot, filePath).replaceAll("\\", "/"));
  if (!check) {
    mkdirSync(dirname(filePath), { recursive: true });
    writeFileSync(filePath, nextContent, "utf8");
  }
}

function syncBinaryFile(
  filePath: string,
  sourcePath: string,
  check: boolean,
  changed: string[],
  repoRoot: string,
): void {
  const nextBuf = readFileSync(sourcePath);
  const prevBuf = existsSync(filePath) ? readFileSync(filePath) : undefined;
  if (prevBuf && prevBuf.equals(nextBuf)) return;
  changed.push(relative(repoRoot, filePath).replaceAll("\\", "/"));
  if (!check) {
    mkdirSync(dirname(filePath), { recursive: true });
    writeFileSync(filePath, nextBuf);
  }
}

function escapeYamlQuoted(val: string): string {
  return val.replaceAll("\\", "\\\\").replaceAll('"', '\\"');
}

function escapeNsisQuoted(val: string): string {
  return val.replaceAll('"', '$\\"');
}

function replaceYamlFields(content: string, fields: Record<string, string>): string {
  let result = content;
  for (const [key, value] of Object.entries(fields)) {
    const pattern = new RegExp(`^(\\s*${key}:\\s*)"(?:\\\\.|[^"\\\\])*"`, "m");
    result = result.replace(pattern, (_match, prefix: string) => `${prefix}"${escapeYamlQuoted(value)}"`);
  }
  return result;
}

function replaceNsisDefines(content: string, defines: Record<string, string>): string {
  let result = content;
  for (const [key, value] of Object.entries(defines)) {
    const pattern = new RegExp(`^(\\s*!define ${key}\\s+)"(?:\\$\\\\"|[^"])*"`, "m");
    result = result.replace(pattern, (_match, prefix: string) => `${prefix}"${escapeNsisQuoted(value)}"`);
  }
  return result;
}

/**
 * Synchronizes resolved brand metadata and icons into desktop (Wails), launcher
 * (MyGo), and Android (values/brand.xml + launcher vector icons) files.
 */
export function applyBrand(options: ApplyBrandOptions = {}): { changed: string[] } {
  const repoRoot = options.repoRoot ?? resolve(import.meta.dirname, "..");
  const check = options.check ?? false;
  const brand = resolveBrandConfig({
    repoRoot,
    envBrandConfig: options.reset ? "" : options.envBrandConfig,
    envBrandConfigJson: options.reset ? "" : options.envBrandConfigJson,
    ignoreLocal: options.reset ?? false,
  });

  const changed: string[] = [];

  // 1. apps/desktop/build/windows/info.json (Windows Task Manager FileDescription & PE metadata)
  const infoPath = resolve(repoRoot, "apps/desktop/build/windows/info.json");
  const infoRaw = readFileSync(infoPath, "utf8");
  const infoJson = JSON.parse(infoRaw) as {
    fixed: { file_version: string; product_version: string };
    info: Record<
      string,
      {
        FileVersion: string;
        ProductVersion: string;
        CompanyName: string;
        FileDescription: string;
        LegalCopyright: string;
        ProductName: string;
        Comments: string;
      }
    >;
  };
  for (const locale of Object.values(infoJson.info)) {
    locale.CompanyName = brand.app.companyName;
    locale.FileDescription = brand.app.desktop.description;
    locale.LegalCopyright = brand.app.copyright;
    locale.ProductName = brand.app.desktop.name;
  }
  syncTextFile(infoPath, formatJsonLike(infoRaw, infoJson, "\t"), check, changed, repoRoot);

  // 2. apps/desktop/build/config.yml (Wails v3 info block)
  const wailsCfgPath = resolve(repoRoot, "apps/desktop/build/config.yml");
  const wailsCfg = replaceYamlFields(readFileSync(wailsCfgPath, "utf8"), {
    companyName: brand.app.companyName,
    productName: brand.app.desktop.name,
    description: brand.app.desktop.description,
    copyright: brand.app.copyright,
  });
  syncTextFile(wailsCfgPath, wailsCfg, check, changed, repoRoot);

  // 3. apps/desktop/build/windows/nsis/wails_tools.nsh
  const nshPath = resolve(repoRoot, "apps/desktop/build/windows/nsis/wails_tools.nsh");
  const nsh = replaceNsisDefines(readFileSync(nshPath, "utf8"), {
    INFO_COMPANYNAME: brand.app.companyName,
    INFO_PRODUCTNAME: brand.app.desktop.name,
    INFO_COPYRIGHT: brand.app.copyright,
  });
  syncTextFile(nshPath, nsh, check, changed, repoRoot);

  // 4. apps/desktop/build/appicon.png & embedded brand_config.json
  syncBinaryFile(
    resolve(repoRoot, "apps/desktop/build/appicon.png"),
    brand.assets.desktopIcon,
    check,
    changed,
    repoRoot,
  );
  syncTextFile(
    resolve(repoRoot, "apps/desktop/brand_config.json"),
    JSON.stringify(
      {
        appName: brand.app.desktop.name,
        description: brand.app.desktop.description,
        windowTitle: brand.app.desktop.windowTitle,
      },
      null,
      2,
    ) + "\n",
    check,
    changed,
    repoRoot,
  );

  // 5. apps/launcher/mygo.json (exe filename & Windows Task Manager name)
  const mygoPath = resolve(repoRoot, "apps/launcher/mygo.json");
  const mygoRaw = readFileSync(mygoPath, "utf8");
  const mygoJson = JSON.parse(mygoRaw) as Record<string, unknown>;
  mygoJson.name = brand.app.launcher.name;
  syncTextFile(mygoPath, formatJsonLike(mygoRaw, mygoJson, 2, true), check, changed, repoRoot);

  // 6. apps/launcher/resources/icon.png & embedded brand_config.json
  syncBinaryFile(
    resolve(repoRoot, "apps/launcher/resources/icon.png"),
    brand.assets.launcherIcon,
    check,
    changed,
    repoRoot,
  );
  syncTextFile(
    resolve(repoRoot, "apps/launcher/internal/brand/brand_config.json"),
    JSON.stringify(
      {
        appName: brand.app.name,
        launcherName: brand.app.launcher.name,
        windowTitle: brand.app.launcher.windowTitle,
      },
      null,
      2,
    ) + "\n",
    check,
    changed,
    repoRoot,
  );

  // 7. apps/android: app_name/launcher background (values/brand.xml) and launcher vectors.
  // The applicationId (com.laffy.openpos) is intentionally fixed, not brand-driven.
  const androidRes = resolve(repoRoot, "apps/android/app/src/main/res");
  syncTextFile(
    resolve(androidRes, "values/brand.xml"),
    renderAndroidBrandXml(brand.app.android.name),
    check,
    changed,
    repoRoot,
  );
  if (extname(brand.assets.logoMark).toLowerCase() !== ".svg") {
    console.warn(
      `Skipping apps/android launcher vector sync: assets.logoMark is not an SVG (${brand.assets.logoMark})`,
    );
  } else {
    let androidIcons: ReturnType<typeof renderAndroidLauncherIcons> | undefined;
    try {
      androidIcons = renderAndroidLauncherIcons(readFileSync(brand.assets.logoMark, "utf8"));
    } catch (err) {
      console.warn(`Skipping apps/android launcher vector sync: ${(err as Error).message}`);
    }
    if (androidIcons) {
      syncTextFile(
        resolve(androidRes, "drawable/ic_launcher_foreground.xml"),
        androidIcons.foreground,
        check,
        changed,
        repoRoot,
      );
      syncTextFile(
        resolve(androidRes, "mipmap-anydpi/ic_launcher.xml"),
        androidIcons.legacy,
        check,
        changed,
        repoRoot,
      );
      syncTextFile(
        resolve(androidRes, "mipmap-anydpi-v26/ic_launcher.xml"),
        androidIcons.adaptive,
        check,
        changed,
        repoRoot,
      );
    }
  }

  return { changed };
}

if (import.meta.main) {
  const args = process.argv.slice(2);
  const printIdx = args.indexOf("--print");
  if (printIdx !== -1) {
    const key = args[printIdx + 1];
    if (!key) {
      console.error("Usage: bun run scripts/apply-brand.ts --print <dot.path>");
      process.exit(2);
    }
    const cfg = resolveBrandConfig();
    process.stdout.write(getBrandValue(cfg, key));
    process.exit(0);
  }

  const check = args.includes("--check");
  const reset = args.includes("--reset");
  const { changed } = applyBrand({ check, reset });

  if (check && changed.length > 0) {
    console.error("Brand files are out of sync with brand config:");
    for (const file of changed) {
      console.error(`  - ${file}`);
    }
    console.error("Run `task brand:sync` to synchronize.");
    process.exit(1);
  }

  if (!check && changed.length > 0) {
    console.log(`Synced brand to ${changed.length} file(s): ${changed.join(", ")}`);
  }
}
