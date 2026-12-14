export interface DesktopConfig {
  isDesktop: boolean;
  serverUrl: string | null;
  lockedByEnv: boolean;
  appVersion: string;
}

export interface DesktopTestResult {
  ok: boolean;
  status?: string;
  database?: string;
  version?: string;
  error?: string;
}

const NOT_DESKTOP: DesktopConfig = {
  isDesktop: false,
  serverUrl: null,
  lockedByEnv: false,
  appVersion: "",
};

/**
 * Normalizes cashier-entered LAN addresses: prepends http:// when no scheme is
 * provided and strips trailing slashes.
 */
export function normalizeServerUrlInput(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  const withScheme = /^https?:\/\//i.test(trimmed) ? trimmed : `http://${trimmed}`;
  return withScheme.replace(/\/+$/, "");
}

export async function parseDesktopConfigResponse(res: Response): Promise<DesktopConfig> {
  if (!res.ok) return NOT_DESKTOP;
  const contentType = res.headers.get("content-type") ?? "";
  if (!contentType.toLowerCase().includes("application/json")) {
    return NOT_DESKTOP;
  }
  try {
    const data = (await res.json()) as Partial<DesktopConfig>;
    if (data.isDesktop !== true) return NOT_DESKTOP;
    return {
      isDesktop: true,
      serverUrl: typeof data.serverUrl === "string" && data.serverUrl.length > 0 ? data.serverUrl : null,
      lockedByEnv: Boolean(data.lockedByEnv),
      appVersion: typeof data.appVersion === "string" ? data.appVersion : "dev",
    };
  } catch {
    return NOT_DESKTOP;
  }
}

export async function fetchDesktopConfig(): Promise<DesktopConfig> {
  try {
    const res = await fetch("/_desktop/config", { cache: "no-store" });
    return await parseDesktopConfigResponse(res);
  } catch {
    return NOT_DESKTOP;
  }
}

export async function testDesktopServerUrl(serverUrl: string): Promise<DesktopTestResult> {
  const res = await fetch("/_desktop/test", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ serverUrl }),
  });
  return (await res.json()) as DesktopTestResult;
}

export async function saveDesktopServerUrl(serverUrl: string): Promise<DesktopConfig> {
  const res = await fetch("/_desktop/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ serverUrl }),
  });
  const data = (await res.json()) as Partial<DesktopConfig> & { error?: string };
  if (!res.ok) {
    throw new Error(data.error ?? "Không thể lưu địa chỉ máy chủ.");
  }
  return {
    isDesktop: true,
    serverUrl: typeof data.serverUrl === "string" ? data.serverUrl : null,
    lockedByEnv: Boolean(data.lockedByEnv),
    appVersion: typeof data.appVersion === "string" ? data.appVersion : "dev",
  };
}
