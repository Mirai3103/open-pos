import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

/**
 * Extracts a 3-part numeric MAJOR.MINOR.PATCH version for Windows version
 * resources (info.json and NSIS VIProductVersion), falling back to 0.0.0.
 */
export function extractWindowsNumericVersion(raw: string): string {
  const match = raw.trim().match(/^v?(\d+\.\d+\.\d+)/);
  return match ? match[1] : "0.0.0";
}

if (import.meta.main) {
  const rawVersion = process.argv[2] ?? "0.0.0";
  const numeric = extractWindowsNumericVersion(rawVersion);
  const infoPath = resolve(import.meta.dir, "../apps/desktop/build/windows/info.json");
  const info = JSON.parse(readFileSync(infoPath, "utf8")) as {
    fixed: { file_version: string; product_version: string };
    info: Record<string, { FileVersion: string; ProductVersion: string }>;
  };
  info.fixed.file_version = numeric;
  info.fixed.product_version = numeric;
  for (const locale of Object.values(info.info)) {
    locale.FileVersion = numeric;
    locale.ProductVersion = numeric;
  }
  writeFileSync(infoPath, JSON.stringify(info, null, "\t") + "\n", "utf8");
  console.log(numeric);
}
