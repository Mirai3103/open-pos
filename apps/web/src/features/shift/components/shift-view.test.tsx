import { afterAll, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import type { ShiftCurrentShiftResponse } from "@/api/generated/models";

const realShiftApi = { ...(await import("@/features/shift/api/use-shift")) };
let isolated = true;
let mockedState: {
  data: ShiftCurrentShiftResponse | null | undefined;
  isLoading: boolean;
  isError: boolean;
  error: Error | null;
} = { data: undefined, isLoading: false, isError: false, error: null };

mock.module("@/features/shift/api/use-shift", () => ({
  ...realShiftApi,
  useCurrentShift: () =>
    isolated
      ? { ...mockedState, refetch: () => Promise.resolve() }
      : realShiftApi.useCurrentShift(),
}));

// mock.module must register before ShiftView imports the mocked hook.
const { ShiftView } = await import("./shift-view");

afterAll(() => {
  isolated = false;
});

function renderShiftView(state: typeof mockedState): string {
  mockedState = state;
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <ShiftView />
    </QueryClientProvider>,
  );
}

describe("ShiftView load-error boundary", () => {
  it("shows the loading state while the first shift read is in flight", () => {
    const html = renderShiftView({
      data: undefined,
      isLoading: true,
      isError: false,
      error: null,
    });
    expect(html).toContain("Đang tải thông tin ca làm việc");
  });

  it("shows the load error only when the shift was never read", () => {
    const html = renderShiftView({
      data: undefined,
      isLoading: false,
      isError: true,
      error: new Error("Mất kết nối"),
    });
    expect(html).toContain("Không thể tải thông tin ca");
    expect(html).toContain("Mất kết nối");
  });

  it("keeps the no-active-shift view when a refresh fails after a null read", () => {
    const html = renderShiftView({
      data: null,
      isLoading: false,
      isError: true,
      error: new Error("Mất kết nối"),
    });
    expect(html).toContain("Chưa có ca làm việc nào đang mở");
    expect(html).not.toContain("Không thể tải thông tin ca");
  });

  it("narrows a malformed current shift to the no-active-shift path", () => {
    const html = renderShiftView({
      data: { id: "shift-1", state: "CLOSED" },
      isLoading: false,
      isError: false,
      error: null,
    });
    expect(html).toContain("Chưa có ca làm việc nào đang mở");
    expect(html).not.toContain("Không thể tải thông tin ca");
  });
});
