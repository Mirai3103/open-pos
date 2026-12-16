import { afterEach, describe, expect, test } from "bun:test";
import { cpSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { getBrandValue, resolveBrandConfig } from "./brand-config";

const REPO_ROOT = resolve(import.meta.dir, "..");
const tempDirs: string[] = [];

function makeTempWorkspace(): string {
  const dir = mkdtempSync(join(tmpdir(), "openpos-brand-test-"));
  tempDirs.push(dir);
  cpSync(join(REPO_ROOT, "brand.json"), join(dir, "brand.json"));
  cpSync(join(REPO_ROOT, "resources/brand/default"), join(dir, "resources/brand/default"), {
    recursive: true,
  });
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    const dir = tempDirs.pop()!;
    rmSync(dir, { recursive: true, force: true });
  }
});

describe("resolveBrandConfig", () => {
  test("loads default brand.json from repo root", () => {
    const cfg = resolveBrandConfig({ repoRoot: REPO_ROOT, ignoreLocal: true });
    expect(cfg.store.name).toBe("The MAY Coffee");
    expect(cfg.store.transferPrefix).toBe("MAY");
    expect(cfg.app.name).toBe("Open POS");
    expect(cfg.app.desktop.description).toBe("Open POS desktop app");
    expect(cfg.app.launcher.name).toBe("Open POS Launcher");
    expect(cfg.assets.logoMonochrome).toBe(true);
    expect(cfg.assets.logoFull.endsWith("logo-full.svg")).toBe(true);
    expect(getBrandValue(cfg, "store.name")).toBe("The MAY Coffee");
    expect(getBrandValue(cfg, "app.launcher.name")).toBe("Open POS Launcher");
  });

  test("applies brand.local.json with deep-merge and derived fallbacks", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "custom-logo.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        store: { name: "Sun Coffee", transferPrefix: "SUN" },
        app: { name: "Sun POS" },
        assets: { logoFull: "custom-logo.png" },
      }),
    );

    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    expect(cfg.store.name).toBe("Sun Coffee");
    expect(cfg.store.transferPrefix).toBe("SUN");
    expect(cfg.app.name).toBe("Sun POS");
    expect(cfg.app.companyName).toBe("Sun POS");
    expect(cfg.app.desktop.name).toBe("Sun POS");
    expect(cfg.app.desktop.description).toBe("Sun POS desktop app");
    expect(cfg.app.launcher.name).toBe("Sun POS Launcher");
    // Single logoFull falls back to logoMark and favicon; PNG disables monochrome.
    expect(cfg.assets.logoFull).toBe(join(root, "custom-logo.png"));
    expect(cfg.assets.logoMark).toBe(join(root, "custom-logo.png"));
    expect(cfg.assets.favicon).toBe(join(root, "custom-logo.png"));
    expect(cfg.assets.logoMonochrome).toBe(false);
  });

  test("BRAND_CONFIG env overrides brand.local.json", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "brand.local.json"), JSON.stringify({ store: { name: "Local Cafe" } }));
    const envFile = join(root, "ci-brand.json");
    writeFileSync(envFile, JSON.stringify({ store: { name: "CI Cafe", transferPrefix: "CIC" } }));

    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: envFile });
    expect(cfg.store.name).toBe("CI Cafe");
    expect(cfg.store.transferPrefix).toBe("CIC");
  });

  test("single desktopIcon falls back to launcherIcon", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "my-icon.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { desktopIcon: "my-icon.png" } }),
    );

    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    expect(cfg.assets.desktopIcon).toBe(join(root, "my-icon.png"));
    expect(cfg.assets.launcherIcon).toBe(join(root, "my-icon.png"));
  });

  test("fails fast on invalid transferPrefix, missing asset, or non-PNG app icon", () => {
    const root = makeTempWorkspace();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ store: { transferPrefix: "bad-1" } }),
    );
    expect(() => resolveBrandConfig({ repoRoot: root, envBrandConfig: "" })).toThrow(
      /transferPrefix/,
    );

    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { logoFull: "does-not-exist.svg" } }),
    );
    expect(() => resolveBrandConfig({ repoRoot: root, envBrandConfig: "" })).toThrow(
      /does-not-exist\.svg/,
    );

    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { desktopIcon: "resources/brand/default/logo-mark.svg" } }),
    );
    expect(() => resolveBrandConfig({ repoRoot: root, envBrandConfig: "" })).toThrow(/\.png/i);
  });
});
