import { afterEach, describe, expect, test } from "bun:test";
import { spawnSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { applyBrand } from "./apply-brand";

const REPO_ROOT = resolve(import.meta.dirname, "..");
const BRAND = JSON.parse(readFileSync(join(REPO_ROOT, "brand.json"), "utf8"));
const tempDirs: string[] = [];

function makeTempRepo(): string {
  const dir = mkdtempSync(join(tmpdir(), "openpos-apply-brand-"));
  tempDirs.push(dir);
  const copy = (rel: string) => {
    const dst = join(dir, rel);
    mkdirSync(resolve(dst, ".."), { recursive: true });
    cpSync(join(REPO_ROOT, rel), dst, { recursive: true });
  };
  copy("brand.json");
  copy("resources/brand/default");
  copy("apps/desktop/build/windows/info.json");
  copy("apps/desktop/build/config.yml");
  copy("apps/desktop/build/windows/nsis/wails_tools.nsh");
  copy("apps/desktop/build/appicon.png");
  copy("apps/launcher/mygo.json");
  copy("apps/launcher/resources/icon.png");
  copy("apps/android/app/src/main/res");
  mkdirSync(join(dir, "apps/launcher/internal/brand"), { recursive: true });
  applyBrand({ repoRoot: dir, reset: true });
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    rmSync(tempDirs.pop()!, { recursive: true, force: true });
  }
});

describe("applyBrand", () => {
  test("syncs custom brand into desktop and launcher manifests, icons, and embedded json", () => {
    const root = makeTempRepo();
    const fakePng = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x01, 0x02]);
    writeFileSync(join(root, "custom-icon.png"), fakePng);
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        store: { name: "Sun Coffee", transferPrefix: "SUN" },
        app: {
          name: "Sun POS",
          desktop: { description: "Sun POS Terminal" },
          launcher: { name: "Sun POS Launcher" },
        },
        assets: { desktopIcon: "custom-icon.png" },
      }),
    );

    const res = applyBrand({ repoRoot: root, envBrandConfig: "" });
    expect(res.changed.length).toBeGreaterThan(0);

    const infoRaw = readFileSync(join(root, "apps/desktop/build/windows/info.json"), "utf8");
    const info = JSON.parse(infoRaw);
    expect(info.fixed.file_version).toBe("0.1.0");
    expect(info.info["0409"].FileVersion).toBe("0.1.0");
    expect(info.info["0409"].ProductVersion).toBe("0.1.0");
    expect(info.info["0409"].FileDescription).toBe("Sun POS Terminal");
    expect(info.info["0409"].ProductName).toBe("Sun POS");
    expect(info.info["0409"].CompanyName).toBe("Sun POS");
    expect(info.info["0409"].LegalCopyright).toBe("(c) 2026, Sun POS");
    expect(infoRaw.endsWith("\n")).toBe(false);

    const mygo = JSON.parse(readFileSync(join(root, "apps/launcher/mygo.json"), "utf8"));
    expect(mygo.name).toBe("Sun POS Launcher");
    expect(mygo.identifier).toBe("com.openpos.launcher");

    const wailsCfg = readFileSync(join(root, "apps/desktop/build/config.yml"), "utf8");
    expect(wailsCfg).toContain('productName: "Sun POS"');
    expect(wailsCfg).toContain('companyName: "Sun POS"');
    expect(wailsCfg).toContain('description: "Sun POS Terminal"');
    expect(wailsCfg).toContain('copyright: "(c) 2026, Sun POS"');
    expect(wailsCfg).toContain('productIdentifier: "com.openpos.desktop"');

    const nsh = readFileSync(join(root, "apps/desktop/build/windows/nsis/wails_tools.nsh"), "utf8");
    expect(nsh).toContain('!define INFO_COMPANYNAME "Sun POS"');
    expect(nsh).toContain('!define INFO_PRODUCTNAME "Sun POS"');
    expect(nsh).toContain('!define INFO_COPYRIGHT "(c) 2026, Sun POS"');

    expect(readFileSync(join(root, "apps/desktop/build/appicon.png"))).toEqual(fakePng);
    expect(readFileSync(join(root, "apps/launcher/resources/icon.png"))).toEqual(fakePng);

    const desktopBrand = JSON.parse(readFileSync(join(root, "apps/desktop/brand_config.json"), "utf8"));
    expect(desktopBrand).toEqual({
      appName: "Sun POS",
      description: "Sun POS Terminal",
      windowTitle: "Sun POS",
    });

    const launcherBrand = JSON.parse(
      readFileSync(join(root, "apps/launcher/internal/brand/brand_config.json"), "utf8"),
    );
    expect(launcherBrand).toEqual({
      appName: "Sun POS",
      launcherName: "Sun POS Launcher",
      windowTitle: "Sun POS Launcher",
    });

    const androidBrand = readFileSync(
      join(root, "apps/android/app/src/main/res/values/brand.xml"),
      "utf8",
    );
    expect(androidBrand).toContain('<string name="app_name">Sun POS</string>');

    // Second run is idempotent and --check passes
    const res2 = applyBrand({ repoRoot: root, envBrandConfig: "" });
    expect(res2.changed).toEqual([]);
    const check = applyBrand({ repoRoot: root, check: true, envBrandConfig: "" });
    expect(check.changed).toEqual([]);
  });

  test("syncs Android app name escaping and vector icons from an SVG logoMark", () => {
    const root = makeTempRepo();
    writeFileSync(
      join(root, "custom-mark.svg"),
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50">' +
        '<path d="M0 0 H100 V50 H0 Z" />' +
        '<path d="M10 10 L20 10 L20 20 Z" fill-rule="evenodd" transform="translate(5 5)" />' +
        "</svg>",
    );
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        app: { name: "Sun & Moon", android: { name: "Sun & Moon POS" } },
        assets: { logoMark: "custom-mark.svg" },
      }),
    );

    applyBrand({ repoRoot: root, envBrandConfig: "" });
    const res = join(root, "apps/android/app/src/main/res");
    expect(readFileSync(join(res, "values/brand.xml"), "utf8")).toContain(
      '<string name="app_name">Sun &amp; Moon POS</string>',
    );
    const foreground = readFileSync(join(res, "drawable/ic_launcher_foreground.xml"), "utf8");
    expect(foreground).toContain('android:pathData="M0 0 H100 V50 H0 Z"');
    expect(foreground).toContain('android:fillType="evenOdd"');
    expect(foreground).toContain('android:translateX="5"');
    expect(foreground).toContain('android:viewportWidth="108"');
    expect(readFileSync(join(res, "mipmap-anydpi/ic_launcher.xml"), "utf8")).toContain(
      'android:fillColor="#FF6B3A1E"',
    );
    expect(readFileSync(join(res, "mipmap-anydpi-v26/ic_launcher.xml"), "utf8")).toContain(
      '<monochrome android:drawable="@drawable/ic_launcher_foreground" />',
    );
    expect(applyBrand({ repoRoot: root, check: true, envBrandConfig: "" }).changed).toEqual([]);
  });

  test("--check reports out-of-sync files without modifying them", () => {
    const root = makeTempRepo();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ app: { name: "Other POS" } }),
    );
    const check = applyBrand({ repoRoot: root, check: true, envBrandConfig: "" });
    expect(check.changed.length).toBeGreaterThan(0);
    const mygo = JSON.parse(readFileSync(join(root, "apps/launcher/mygo.json"), "utf8"));
    expect(mygo.name).toBe(BRAND.app.launcher.name);
  });

  test("reset restores default brand.json values while ignoring brand.local.json", () => {
    const root = makeTempRepo();
    const fakePng = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x03, 0x04]);
    writeFileSync(join(root, "custom-icon.png"), fakePng);
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        app: { name: "Temp Brand" },
        assets: { desktopIcon: "custom-icon.png" },
      }),
    );

    applyBrand({ repoRoot: root, envBrandConfig: "" });
    expect(JSON.parse(readFileSync(join(root, "apps/launcher/mygo.json"), "utf8")).name).toBe(
      "Temp Brand Launcher",
    );

    const resetRes = applyBrand({ repoRoot: root, reset: true });
    expect(resetRes.changed.length).toBeGreaterThan(0);
    expect(JSON.parse(readFileSync(join(root, "apps/launcher/mygo.json"), "utf8")).name).toBe(
      BRAND.app.launcher.name,
    );
    expect(readFileSync(join(root, "apps/desktop/build/appicon.png"))).toEqual(
      readFileSync(join(root, "resources/brand/default/desktop-icon.png")),
    );
  });

  test("escapes quotes in YAML and NSIS manifests without breaking subsequent syncs", () => {
    const root = makeTempRepo();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        app: {
          name: 'Cafe "Alpha"\\Beta',
          copyright: '(c) 2026 "Alpha"',
        },
      }),
    );

    applyBrand({ repoRoot: root, envBrandConfig: "" });
    const wailsCfg = readFileSync(join(root, "apps/desktop/build/config.yml"), "utf8");
    expect(wailsCfg).toContain('productName: "Cafe \\"Alpha\\"\\\\Beta"');
    expect(wailsCfg).toContain('copyright: "(c) 2026 \\"Alpha\\""');

    const nsh = readFileSync(join(root, "apps/desktop/build/windows/nsis/wails_tools.nsh"), "utf8");
    expect(nsh).toContain('!define INFO_PRODUCTNAME "Cafe $\\"Alpha$\\"\\Beta"');
    expect(nsh).toContain('!define INFO_COPYRIGHT "(c) 2026 $\\"Alpha$\\""');

    // Subsequent idempotency check and reset both work cleanly despite escaped quotes
    expect(applyBrand({ repoRoot: root, check: true, envBrandConfig: "" }).changed).toEqual([]);
    applyBrand({ repoRoot: root, reset: true });
    const resetCfg = readFileSync(join(root, "apps/desktop/build/config.yml"), "utf8");
    expect(resetCfg).toContain(`productName: "${BRAND.app.name}"`);
    const resetNsh = readFileSync(join(root, "apps/desktop/build/windows/nsis/wails_tools.nsh"), "utf8");
    expect(resetNsh).toContain(`!define INFO_PRODUCTNAME "${BRAND.app.name}"`);
  });

  test("CLI --print outputs scalar brand values and fails on missing key", () => {
    const scriptPath = resolve(REPO_ROOT, "scripts/apply-brand.ts");
    const root = makeTempRepo();
    const overridePath = join(root, "ci-brand.json");
    writeFileSync(
      overridePath,
      JSON.stringify({ store: { name: "CLI Cafe", transferPrefix: "CLI" } }),
    );

    const ok = spawnSync("bun", ["run", scriptPath, "--print", "store.name"], {
      cwd: REPO_ROOT,
      env: { ...process.env, BRAND_CONFIG: overridePath, BRAND_CONFIG_JSON: "" },
      encoding: "utf8",
    });
    expect(ok.status).toBe(0);
    expect(ok.stdout).toBe("CLI Cafe");

    const okJson = spawnSync("bun", ["run", scriptPath, "--print", "app.launcher.name"], {
      cwd: REPO_ROOT,
      env: {
        ...process.env,
        BRAND_CONFIG: "",
        BRAND_CONFIG_JSON: JSON.stringify({ app: { launcher: { name: "CI JSON Launcher" } } }),
      },
      encoding: "utf8",
    });
    expect(okJson.status).toBe(0);
    expect(okJson.stdout).toBe("CI JSON Launcher");

    const missing = spawnSync("bun", ["run", scriptPath, "--print"], {
      cwd: REPO_ROOT,
      encoding: "utf8",
    });
    expect(missing.status).toBe(2);
  });

  test("skips Android launcher icon sync with a warning when logoMark is PNG or uses non-path SVG shapes", () => {
    const root = makeTempRepo();
    const res = join(root, "apps/android/app/src/main/res");
    const originalForeground = readFileSync(join(res, "drawable/ic_launcher_foreground.xml"), "utf8");
    const fakePng = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x05, 0x06]);
    writeFileSync(join(root, "custom-mark.png"), fakePng);
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        app: { name: "Png Cafe" },
        assets: { logoMark: "custom-mark.png", logoFull: "custom-mark.png" },
      }),
    );

    const warnings: string[] = [];
    const origWarn = console.warn;
    console.warn = (...args: unknown[]) => {
      warnings.push(args.map(String).join(" "));
    };
    try {
      const pngRes = applyBrand({ repoRoot: root, envBrandConfig: "" });
      expect(pngRes.changed).toContain("apps/android/app/src/main/res/values/brand.xml");
      expect(readFileSync(join(res, "values/brand.xml"), "utf8")).toContain(
        '<string name="app_name">Png Cafe</string>',
      );
      expect(readFileSync(join(res, "drawable/ic_launcher_foreground.xml"), "utf8")).toBe(
        originalForeground,
      );
      expect(warnings.some((w) => w.includes("not an SVG"))).toBe(true);
      expect(applyBrand({ repoRoot: root, check: true, envBrandConfig: "" }).changed).toEqual([]);

      // Also tolerate SVG logoMark containing non-<path> primitives such as <circle>
      warnings.length = 0;
      writeFileSync(
        join(root, "circle-mark.svg"),
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="32" r="24" /></svg>',
      );
      writeFileSync(
        join(root, "brand.local.json"),
        JSON.stringify({
          app: { name: "Circle Cafe" },
          assets: { logoMark: "circle-mark.svg", logoFull: "circle-mark.svg" },
        }),
      );
      const circleRes = applyBrand({ repoRoot: root, envBrandConfig: "" });
      expect(circleRes.changed).toContain("apps/android/app/src/main/res/values/brand.xml");
      expect(readFileSync(join(res, "drawable/ic_launcher_foreground.xml"), "utf8")).toBe(
        originalForeground,
      );
      expect(warnings.some((w) => w.includes("supports only <path>"))).toBe(true);
      expect(applyBrand({ repoRoot: root, check: true, envBrandConfig: "" }).changed).toEqual([]);
    } finally {
      console.warn = origWarn;
    }
  });
});
