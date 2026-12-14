import { afterEach, describe, expect, it } from "bun:test";
import { ensureDesktopConfigLoaded, useDesktopStore } from "./use-desktop-store";

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
});

describe("useDesktopStore and ensureDesktopConfigLoaded", () => {
  it("memoizes initial fetchDesktopConfig and returns updated serverUrl after setConfig", async () => {
    let fetchCount = 0;
    let resolveFetch: ((value: Response) => void) | null = null;
    globalThis.fetch = (() => {
      fetchCount += 1;
      return new Promise<Response>((resolve) => {
        resolveFetch = resolve;
      });
    }) as unknown as typeof fetch;

    // Concurrent calls before initial fetch settles share one fetch request.
    const firstCall = ensureDesktopConfigLoaded();
    const secondCall = ensureDesktopConfigLoaded();
    expect(fetchCount).toBe(1);

    resolveFetch!(
      new Response(
        JSON.stringify({
          isDesktop: true,
          serverUrl: null,
          lockedByEnv: false,
          appVersion: "v1.0.0",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    const [firstCfg, secondCfg] = await Promise.all([firstCall, secondCall]);
    expect(firstCfg).toEqual({
      isDesktop: true,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "v1.0.0",
    });
    expect(secondCfg).toEqual(firstCfg);
    expect(useDesktopStore.getState().loaded).toBe(true);

    // Subsequent call when already loaded does not trigger another fetch.
    const thirdCfg = await ensureDesktopConfigLoaded();
    expect(fetchCount).toBe(1);
    expect(thirdCfg).toEqual(firstCfg);

    // First-run setup saves a serverUrl via setConfig; ensureDesktopConfigLoaded must return the updated value.
    useDesktopStore.getState().setConfig({
      isDesktop: true,
      serverUrl: "http://192.168.1.50:8080",
      lockedByEnv: false,
      appVersion: "v1.0.0",
    });

    const afterSetupCfg = await ensureDesktopConfigLoaded();
    expect(fetchCount).toBe(1);
    expect(afterSetupCfg).toEqual({
      isDesktop: true,
      serverUrl: "http://192.168.1.50:8080",
      lockedByEnv: false,
      appVersion: "v1.0.0",
    });

    // Switching servers via ChangeServerDialog updates serverUrl again.
    useDesktopStore.getState().setConfig({
      isDesktop: true,
      serverUrl: "http://192.168.1.99:8080",
      lockedByEnv: false,
      appVersion: "v1.0.0",
    });

    const afterSwitchCfg = await ensureDesktopConfigLoaded();
    expect(afterSwitchCfg.serverUrl).toBe("http://192.168.1.99:8080");
  });

  it("opens and closes the change server dialog", () => {
    useDesktopStore.getState().closeChangeDialog();
    expect(useDesktopStore.getState().changeDialogOpen).toBe(false);

    useDesktopStore.getState().openChangeDialog();
    expect(useDesktopStore.getState().changeDialogOpen).toBe(true);

    useDesktopStore.getState().closeChangeDialog();
    expect(useDesktopStore.getState().changeDialogOpen).toBe(false);
  });
});
