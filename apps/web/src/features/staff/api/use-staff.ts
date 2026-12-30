import { useCallback, useMemo } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  getGetStaffQueryKey,
  patchStaffId,
  patchStaffIdEnabled,
  postStaff,
  postStaffIdResetPin,
  useGetStaff,
} from "@/api/generated/endpoints/staff/staff";
import type { GetStaff200 } from "@/api/generated/models";
import { fetchSessionState } from "@/features/auth";
import { runCommand, useRetryableRequestId, type CommandResult } from "@/lib/command";
import { ApiError, unwrap, unwrapNullable } from "@/lib/unwrap";
import type {
  ManagerApprovalCredentials,
  ManagerApprovalRequest,
} from "@/stores/use-manager-approval-store";
import { useSessionStore } from "@/stores/use-session-store";
import { toStaffRows, type StaffForm, type StaffRow } from "../lib/staff";

const selectRows = (res: GetStaff200) => toStaffRows(unwrapNullable(res));

export function useStaffList() {
  const query = useGetStaff<StaffRow[], ApiError>({ query: { select: selectRows } });
  return {
    rows: query.data ?? [],
    isPending: query.isPending,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

/**
 * Every staff command: ask for the Manager PIN, send once with a payload-keyed
 * retryable request_id, then refetch the list whether it worked or not.
 */
export function useStaffCommands() {
  const queryClient = useQueryClient();
  const createIds = useRetryableRequestId();
  const updateIds = useRetryableRequestId();
  const resetPinIds = useRetryableRequestId();
  const setEnabledIds = useRetryableRequestId();

  const invalidate = useCallback(
    () => queryClient.invalidateQueries({ queryKey: getGetStaffQueryKey() }),
    [queryClient],
  );

  const run = useCallback(
    <T,>(
      approval: ManagerApprovalRequest,
      send: (pin: string) => Promise<T>,
    ): Promise<CommandResult<T>> =>
      runCommand((credentials: ManagerApprovalCredentials) => send(credentials.managerPin), {
        approval,
        invalidate,
      }),
    [invalidate],
  );

  return useMemo(
    () => ({
      create: async (form: StaffForm) => {
        const payload = {
          display_name: form.displayName.trim(),
          login_code: form.loginCode.trim().toUpperCase(),
          roles: form.roles,
          pin: form.pin,
          enabled: form.enabled,
        };
        const requestId = createIds.idFor(payload);
        const result = await run(
          {
            title: "Thêm nhân viên",
            description: `Tạo tài khoản cho ${payload.display_name}.`,
            confirmLabel: "Xác nhận & Tạo",
          },
          async (pin) =>
            unwrap(
              await postStaff({
                request_id: requestId,
                ...payload,
                manager_pin: pin,
              }),
            ),
        );
        if (result.ok) createIds.reset();
        return result;
      },

      update: async (row: StaffRow, form: StaffForm) => {
        const payload = {
          display_name: form.displayName.trim(),
          login_code: form.loginCode.trim().toUpperCase(),
          roles: form.roles,
        };
        const requestId = updateIds.idFor({ rowId: row.id, ...payload });
        const result = await run(
          {
            title: "Lưu thông tin nhân viên",
            description: `Cập nhật ${row.displayName}.`,
            confirmLabel: "Xác nhận & Lưu",
          },
          async (pin) => {
            unwrap(
              await patchStaffId(row.id, {
                request_id: requestId,
                ...payload,
                manager_pin: pin,
              }),
            );
            // Editing yourself changes the header name and the stored login code.
            if (row.id === useSessionStore.getState().staffId) {
              useSessionStore.getState().applyServerState(await fetchSessionState());
            }
          },
        );
        if (result.ok) updateIds.reset();
        return result;
      },

      resetPin: async (row: StaffRow, newPin: string) => {
        const requestId = resetPinIds.idFor({ rowId: row.id, pin: newPin });
        const result = await run(
          {
            title: "Đặt lại PIN",
            description: `${row.displayName} sẽ bị đăng xuất trên mọi thiết bị.`,
            confirmLabel: "Xác nhận & Đặt lại",
          },
          async (pin) =>
            unwrap(
              await postStaffIdResetPin(row.id, {
                request_id: requestId,
                pin: newPin,
                manager_pin: pin,
              }),
            ),
        );
        if (result.ok) resetPinIds.reset();
        return result;
      },

      setEnabled: async (row: StaffRow, enabled: boolean) => {
        const requestId = setEnabledIds.idFor({
          rowId: row.id,
          enabled,
          expected_enabled: row.enabled,
        });
        const result = await run(
          {
            title: enabled ? "Mở khóa tài khoản" : "Khóa tài khoản",
            description: enabled
              ? `${row.displayName} có thể đăng nhập lại.`
              : `${row.displayName} sẽ bị đăng xuất trên mọi thiết bị.`,
            confirmLabel: enabled ? "Xác nhận & Mở khóa" : "Xác nhận & Khóa",
          },
          async (pin) =>
            unwrap(
              await patchStaffIdEnabled(row.id, {
                request_id: requestId,
                expected_enabled: row.enabled,
                enabled,
                manager_pin: pin,
              }),
            ),
        );
        if (result.ok) setEnabledIds.reset();
        return result;
      },
    }),
    [run, createIds, updateIds, resetPinIds, setEnabledIds],
  );
}
