import { describe, expect, it } from "bun:test";
import { planRelease } from "./detect-release-changes";

const FULL_V001_ASSETS = [
  "open-pos_v0.0.1_linux_amd64.tar.gz",
  "open-pos_v0.0.1_linux_arm64.tar.gz",
  "open-pos_v0.0.1_windows_amd64.zip",
  "open-pos-desktop-setup_v0.0.1_windows_amd64.exe",
  "open-pos-launcher_v0.0.1_windows_amd64.exe",
  "SHA256SUMS.txt",
];

describe("planRelease", () => {
  it("rebuilds only server (plus web+guest embeds) when only apps/server changes", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: ["apps/server/internal/orders/service.go"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(true);
    expect(plan.server.version).toBe("v0.0.2");
    expect(plan.desktop.build).toBe(false);
    expect(plan.desktop.version).toBe("v0.0.1");
    expect(plan.launcher.build).toBe(false);
    expect(plan.launcher.version).toBe("v0.0.1");
    expect(plan.buildWeb).toBe(true);
    expect(plan.buildGuest).toBe(true);
    expect(plan.buildFrontend).toBe(true);
  });

  it("rebuilds only desktop (plus web embed, skipping guest) when only apps/desktop changes", () => {
    const plan = planRelease({
      version: "v0.0.3",
      prevReleaseTag: "v0.0.2",
      prevReleaseAssets: [
        "open-pos_v0.0.2_linux_amd64.tar.gz",
        "open-pos_v0.0.2_linux_arm64.tar.gz",
        "open-pos_v0.0.2_windows_amd64.zip",
        "open-pos-desktop-setup_v0.0.1_windows_amd64.exe",
        "open-pos-launcher_v0.0.1_windows_amd64.exe",
      ],
      changedFiles: ["apps/desktop/main.go"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(false);
    expect(plan.server.version).toBe("v0.0.2");
    expect(plan.desktop.build).toBe(true);
    expect(plan.desktop.version).toBe("v0.0.3");
    expect(plan.launcher.build).toBe(false);
    expect(plan.launcher.version).toBe("v0.0.1");
    expect(plan.buildWeb).toBe(true);
    expect(plan.buildGuest).toBe(false);
    expect(plan.buildFrontend).toBe(true);
  });

  it("rebuilds only launcher and skips frontend completely when only apps/launcher changes", () => {
    const plan = planRelease({
      version: "v0.0.4",
      prevReleaseTag: "v0.0.3",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: ["apps/launcher/main.go", "apps/launcher/resources/icon.png"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(false);
    expect(plan.desktop.build).toBe(false);
    expect(plan.launcher.build).toBe(true);
    expect(plan.launcher.version).toBe("v0.0.4");
    expect(plan.buildWeb).toBe(false);
    expect(plan.buildGuest).toBe(false);
    expect(plan.buildFrontend).toBe(false);
  });

  it("rebuilds both server and desktop (but not launcher) when apps/web changes", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: ["apps/web/src/App.tsx"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(true);
    expect(plan.desktop.build).toBe(true);
    expect(plan.launcher.build).toBe(false);
    expect(plan.buildWeb).toBe(true);
    expect(plan.buildGuest).toBe(true);
  });

  it("rebuilds only server when apps/guest changes", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: ["apps/guest/src/App.tsx"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(true);
    expect(plan.desktop.build).toBe(false);
    expect(plan.launcher.build).toBe(false);
  });

  it("rebuilds server and desktop when root package.json or bun.lock changes", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: ["bun.lock"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(true);
    expect(plan.desktop.build).toBe(true);
    expect(plan.launcher.build).toBe(false);
  });

  it("ignores markdown docs inside apps/ and carries forward existing versions across hops", () => {
    const plan = planRelease({
      version: "v0.0.3",
      prevReleaseTag: "v0.0.2",
      prevReleaseAssets: [
        "open-pos_v0.0.2_linux_amd64.tar.gz",
        "open-pos_v0.0.2_linux_arm64.tar.gz",
        "open-pos_v0.0.2_windows_amd64.zip",
        "open-pos-desktop-setup_v0.0.1_windows_amd64.exe",
        "open-pos-launcher_v0.0.1_windows_amd64.exe",
      ],
      changedFiles: [
        "README.md",
        "apps/server/README.md",
        "apps/desktop/AGENTS.md",
        "apps/launcher/AGENTS.md",
      ],
      forceAll: false,
    });

    expect(plan.server.build).toBe(false);
    expect(plan.server.version).toBe("v0.0.2");
    expect(plan.desktop.build).toBe(false);
    expect(plan.desktop.version).toBe("v0.0.1");
    expect(plan.launcher.build).toBe(false);
    expect(plan.launcher.version).toBe("v0.0.1");
    expect(plan.buildFrontend).toBe(false);
  });

  it("builds a component automatically when its asset was missing from previous release", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: [
        "open-pos_v0.0.1_linux_amd64.tar.gz",
        "open-pos_v0.0.1_linux_arm64.tar.gz",
        "open-pos_v0.0.1_windows_amd64.zip",
        "open-pos-desktop-setup_v0.0.1_windows_amd64.exe",
      ],
      changedFiles: ["README.md"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(false);
    expect(plan.desktop.build).toBe(false);
    expect(plan.launcher.build).toBe(true);
    expect(plan.launcher.reason).toContain("missing asset");
  });

  it("rebuilds server when any of the 3 server archives is missing from previous release", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: [
        "open-pos_v0.0.1_linux_amd64.tar.gz",
        "open-pos_v0.0.1_windows_amd64.zip",
        "open-pos-desktop-setup_v0.0.1_windows_amd64.exe",
        "open-pos-launcher_v0.0.1_windows_amd64.exe",
      ],
      changedFiles: [],
      forceAll: false,
    });

    expect(plan.server.build).toBe(true);
    expect(plan.desktop.build).toBe(false);
    expect(plan.launcher.build).toBe(false);
  });

  it("builds everything when there is no previous release or forceAll is true", () => {
    const noPrev = planRelease({
      version: "v0.0.1",
      prevReleaseTag: null,
      prevReleaseAssets: [],
      changedFiles: [],
      forceAll: false,
    });
    expect(noPrev.server.build).toBe(true);
    expect(noPrev.desktop.build).toBe(true);
    expect(noPrev.launcher.build).toBe(true);

    const forced = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: [],
      forceAll: true,
    });
    expect(forced.server.build).toBe(true);
    expect(forced.desktop.build).toBe(true);
    expect(forced.launcher.build).toBe(true);
    expect(forced.server.reason).toBe("forced rebuild");
  });

  it("rebuilds all components (and frontends) when brand config, assets, or sync scripts change", () => {
    for (const file of [
      "brand.json",
      "resources/brand/logo.png",
      "scripts/brand-config.ts",
      "scripts/apply-brand.ts",
    ]) {
      const plan = planRelease({
        version: "v0.0.2",
        prevReleaseTag: "v0.0.1",
        prevReleaseAssets: FULL_V001_ASSETS,
        changedFiles: [file],
        forceAll: false,
      });

      expect(plan.server.build).toBe(true);
      expect(plan.desktop.build).toBe(true);
      expect(plan.launcher.build).toBe(true);
      expect(plan.buildWeb).toBe(true);
      expect(plan.buildGuest).toBe(true);
      expect(plan.buildFrontend).toBe(true);
    }
  });

  it("rebuilds server and desktop (but not launcher) when scripts/vite-brand-plugin.ts changes", () => {
    const plan = planRelease({
      version: "v0.0.2",
      prevReleaseTag: "v0.0.1",
      prevReleaseAssets: FULL_V001_ASSETS,
      changedFiles: ["scripts/vite-brand-plugin.ts"],
      forceAll: false,
    });

    expect(plan.server.build).toBe(true);
    expect(plan.desktop.build).toBe(true);
    expect(plan.launcher.build).toBe(false);
    expect(plan.buildWeb).toBe(true);
    expect(plan.buildGuest).toBe(true);
    expect(plan.buildFrontend).toBe(true);
  });
});
