import { afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToString } from "react-dom/server";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import type { FeatureMap } from "@/features/store-features/lib/store-features";
import {
  WORKSPACE_STORAGE_KEY,
  useSessionStore,
  type SessionSnapshot,
} from "@/stores/use-session-store";

mock.module("@tanstack/react-router", () => ({
  useNavigate: () => async () => {},
}));

mock.module("../api/use-auth", () => ({
  useDeclareWorkspace: () => ({
    mutate: () => {},
    isPending: false,
    isError: false,
    error: null,
  }),
}));

import { WorkspacePicker } from "./workspace-picker";

const initialSession = useSessionStore.getInitialState();
const originalSession = { ...initialSession };
const withSession = (session: Partial<SessionSnapshot>) => Object.assign(initialSession, session);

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
    setRememberedWorkspace(null);
    withSession({
      state: "authenticated",
      displayName: "Nhân viên Test",
      roles: ["CASHIER"],
      capabilities: ["sales.operate", "preparation.operate"],
    });
  });

  afterEach(() => {
    Object.assign(initialSession, originalSession);
    Object.defineProperty(globalThis, "localStorage", {
      configurable: true,
      value: originalLocalStorage,
    });
  });

  it("shows Pha chế KDS when kds is true or unloaded", () => {
    expect(renderPicker({ kds: true })).toContain("Pha chế KDS");
    expect(renderPicker(undefined)).toContain("Pha chế KDS");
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

  it("shows an inline notice and disables submit for Barista-only staff when kds is false", () => {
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
    expect(html).toContain("Bếp KDS");
    expect(html).toContain('role="alert"');
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Xác nhận vào trạm làm việc<\/button>/);
  });
});
