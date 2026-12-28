import { afterAll, afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToString } from "react-dom/server";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import type { FeatureMap } from "@/features/store-features/lib/store-features";
import {
  WORKSPACE_STORAGE_KEY,
  useSessionStore,
  type SessionSnapshot,
} from "@/stores/use-session-store";

// Preserve all real exports and scope stubs to this file so other test files
// loaded later in the same Bun process keep working cleanly.
const realRouter = { ...(await import("@tanstack/react-router")) };
const realAuth = { ...(await import("../api/use-auth")) };

let isolated = true;
afterAll(() => {
  isolated = false;
});

const navigateMock = mock(async (opts: unknown) => {
  void opts;
});
const signOutMutateMock = mock(
  (_vars: unknown, options?: { onSettled?: () => void }) => {
    options?.onSettled?.();
  },
);

mock.module("@tanstack/react-router", () => ({
  ...realRouter,
  useNavigate: (...args: Parameters<typeof realRouter.useNavigate>) =>
    isolated ? navigateMock : realRouter.useNavigate(...args),
}));

mock.module("../api/use-auth", () => ({
  ...realAuth,
  useDeclareWorkspace: (...args: Parameters<typeof realAuth.useDeclareWorkspace>) =>
    isolated
      ? {
          mutate: () => {},
          isPending: false,
          isError: false,
          error: null,
        }
      : realAuth.useDeclareWorkspace(...args),
  useSignOut: (...args: Parameters<typeof realAuth.useSignOut>) =>
    isolated
      ? {
          mutate: signOutMutateMock,
          isPending: false,
          isError: false,
          error: null,
        }
      : realAuth.useSignOut(...args),
}));

const { WorkspacePicker } = await import("./workspace-picker");

// Zustand 5 passes getInitialState as getServerSnapshot to useSyncExternalStore,
// so renderToString reads getInitialState() while live callers read getState().
// Update and restore both snapshots so tests stay isolated regardless of prior setState calls.
const initialSession = useSessionStore.getInitialState();
const originalInitialSession = { ...initialSession };
const originalLiveSession = { ...useSessionStore.getState() };

const withSession = (session: Partial<SessionSnapshot>) => {
  Object.assign(initialSession, session);
  useSessionStore.setState(session);
};

const originalLocalStorage = globalThis.localStorage;

function setRememberedWorkspace(value: string | null) {
  const store = new Map<string, string>();
  if (value !== null) store.set(WORKSPACE_STORAGE_KEY, value);
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, val: string) => void store.set(key, val),
      removeItem: (key: string) => void store.delete(key),
    },
  });
}

function renderPicker(features?: FeatureMap): string {
  const client = new QueryClient();
  if (features !== undefined) {
    client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: features });
  }
  return renderToString(
    <QueryClientProvider client={client}>
      <WorkspacePicker />
    </QueryClientProvider>,
  );
}

describe("WorkspacePicker", () => {
  beforeEach(() => {
    navigateMock.mockClear();
    signOutMutateMock.mockClear();
    setRememberedWorkspace(null);
    withSession({
      state: "authenticated",
      displayName: "Nhân viên Test",
      roles: ["CASHIER"],
      capabilities: ["sales.operate", "preparation.operate"],
    });
  });

  afterEach(() => {
    Object.assign(initialSession, originalInitialSession);
    useSessionStore.setState(originalLiveSession, true);
    Object.defineProperty(globalThis, "localStorage", {
      configurable: true,
      value: originalLocalStorage,
    });
  });

  it("shows Pha chế KDS when kds is true or unloaded and user holds preparation.operate", () => {
    expect(renderPicker({ kds: true })).toContain("Pha chế KDS");
    expect(renderPicker(undefined)).toContain("Pha chế KDS");
  });

  it("hides Pha chế KDS from Cashier-only staff even when kds is true", () => {
    withSession({
      state: "authenticated",
      displayName: "Thu ngân C",
      roles: ["CASHIER"],
      capabilities: ["sales.operate"],
    });

    const html = renderPicker({ kds: true });
    expect(html).toContain("Quầy thu ngân");
    expect(html).not.toContain("Pha chế KDS");
    expect(html).not.toContain("Quản lý Ca");
  });

  it("hides Pha chế KDS when kds is false", () => {
    const html = renderPicker({ kds: false });
    expect(html).not.toContain("Pha chế KDS");
    expect(html).toContain("Quầy thu ngân");
  });

  it("falls back to cashier when remembered workspace is preparation and user has sales.operate", () => {
    setRememberedWorkspace("preparation");
    withSession({
      state: "authenticated",
      displayName: "Thu ngân A",
      roles: ["CASHIER"],
      capabilities: ["sales.operate"],
    });

    const html = renderPicker({ kds: false });
    expect(html).not.toContain("Pha chế KDS");
    expect(html).toMatch(/aria-pressed="true"[^>]*>[\s\S]*?Quầy thu ngân/);
    expect(html).not.toMatch(/disabled=""[^>]*>Xác nhận vào trạm làm việc/);
  });

  it("shows an inline KDS-off notice and disables submit for Barista-only staff when kds is false", () => {
    setRememberedWorkspace("preparation");
    withSession({
      state: "authenticated",
      displayName: "Barista B",
      roles: ["BARISTA"],
      capabilities: ["preparation.operate"],
    });

    const html = renderPicker({ kds: false });
    expect(html).not.toContain("Pha chế KDS");
    expect(html).not.toContain("Quầy thu ngân");
    expect(html).not.toContain("Quản lý Ca");
    expect(html).toContain("Bếp KDS hiện đang tắt cho toàn cửa hàng.");
    expect(html).toContain('role="alert"');
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Xác nhận vào trạm làm việc<\/button>/);
    expect(html).toContain("Đăng xuất");
  });

  it("shows a generic no-workspace notice when a user lacks all workspace permissions", () => {
    withSession({
      state: "authenticated",
      displayName: "Tài khoản trống",
      roles: [],
      capabilities: [],
    });

    const htmlOn = renderPicker({ kds: true });
    expect(htmlOn).not.toContain("Pha chế KDS");
    expect(htmlOn).not.toContain("Quầy thu ngân");
    expect(htmlOn).not.toContain("Quản lý Ca");
    expect(htmlOn).toContain("Chưa có trạm làm việc khả dụng.");
    expect(htmlOn).toContain('role="alert"');
    expect(htmlOn).toMatch(/<button[^>]*disabled=""[^>]*>Xác nhận vào trạm làm việc<\/button>/);

    const htmlOff = renderPicker({ kds: false });
    expect(htmlOff).toContain("Chưa có trạm làm việc khả dụng.");
    expect(htmlOff).not.toContain("Bếp KDS hiện đang tắt");
  });
});
