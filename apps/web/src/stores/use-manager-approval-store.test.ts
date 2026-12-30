import { describe, expect, it } from "bun:test";
import { useManagerApprovalStore } from "./use-manager-approval-store";

describe("useManagerApprovalStore", () => {
  it("starts in closed state with null request", () => {
    const state = useManagerApprovalStore.getState();
    expect(state.isOpen).toBe(false);
    expect(state.request).toBeNull();
  });

  it("opens modal and resolves approved credentials on confirm", async () => {
    const store = useManagerApprovalStore.getState();
    const promptPromise = store.promptApproval({
      title: "Xác nhận duyệt",
      description: "Yêu cầu mã PIN Quản lý",
    });

    expect(useManagerApprovalStore.getState().isOpen).toBe(true);
    expect(useManagerApprovalStore.getState().request?.title).toBe("Xác nhận duyệt");

    useManagerApprovalStore.getState().confirm({
      approverLoginCode: "MGR01",
      managerPin: "1234",
    });

    const result = await promptPromise;
    expect(result).toEqual({
      status: "approved",
      credentials: { approverLoginCode: "MGR01", managerPin: "1234" },
    });
    expect(useManagerApprovalStore.getState().isOpen).toBe(false);
    expect(useManagerApprovalStore.getState().request).toBeNull();
  });

  it("resolves cancelled on cancel", async () => {
    const store = useManagerApprovalStore.getState();
    const promptPromise = store.promptApproval({
      title: "Huỷ thao tác",
      description: "Thao tác huỷ",
    });

    useManagerApprovalStore.getState().cancel();

    expect(await promptPromise).toEqual({ status: "cancelled" });
    expect(useManagerApprovalStore.getState().isOpen).toBe(false);
  });

  it("resolves the previous prompt as superseded when promptApproval is called again", async () => {
    const store = useManagerApprovalStore.getState();
    const firstPromise = store.promptApproval({
      title: "Yêu cầu 1",
      description: "Thao tác 1",
    });

    const secondPromise = store.promptApproval({
      title: "Yêu cầu 2",
      description: "Thao tác 2",
    });

    expect(await firstPromise).toEqual({ status: "superseded" });

    useManagerApprovalStore.getState().confirm({
      approverLoginCode: "MGR02",
      managerPin: "9999",
    });

    expect(await secondPromise).toEqual({
      status: "approved",
      credentials: { approverLoginCode: "MGR02", managerPin: "9999" },
    });
    expect(useManagerApprovalStore.getState().isOpen).toBe(false);
  });
});
