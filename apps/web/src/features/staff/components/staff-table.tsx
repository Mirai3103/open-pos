import type { ReactElement } from "react";
import { cn } from "@/lib/utils";
import { isSelf, ROLE_LABELS, type StaffRow } from "../lib/staff";

const ACTION =
  "h-12 min-h-[48px] rounded-xl border border-border bg-card px-3 text-xs font-bold text-foreground hover:bg-muted";

export interface StaffTableProps {
  rows: StaffRow[];
  selfId: string | null;
  onEdit: (row: StaffRow) => void;
  onResetPin: (row: StaffRow) => void;
  onToggle: (row: StaffRow) => void;
}

export function StaffTable({ rows, selfId, onEdit, onResetPin, onToggle }: StaffTableProps): ReactElement {
  if (rows.length === 0) {
    return <p className="rounded-2xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">Không có nhân viên phù hợp</p>;
  }
  return (
    <div className="overflow-x-auto rounded-2xl border border-border bg-card">
      <table className="w-full text-left text-sm">
        <caption className="sr-only">Danh sách nhân viên và vai trò</caption>
        <thead className="border-b border-border bg-muted text-xs uppercase text-muted-foreground">
          <tr>
            <th scope="col" className="px-4 py-3">Tên</th>
            <th scope="col" className="px-4 py-3">Mã</th>
            <th scope="col" className="px-4 py-3">Vai trò</th>
            <th scope="col" className="px-4 py-3">Trạng thái</th>
            <th scope="col" className="px-4 py-3">
              <span className="sr-only">Thao tác</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => {
            const self = isSelf(row, selfId);
            return (
              <tr key={row.id} className="border-b border-border last:border-0">
                <td className={cn("px-4 py-3 font-semibold", row.enabled ? "text-foreground" : "text-muted-foreground")}>
                  {row.displayName}
                  {self && <span className="ml-2 rounded-full bg-primary-soft px-2 py-0.5 text-2xs font-bold text-primary">Bạn</span>}
                </td>
                <td className={cn("px-4 py-3 font-mono", row.enabled ? "text-foreground" : "text-muted-foreground")}>{row.loginCode}</td>
                <td className="px-4 py-3">
                  <div className="flex flex-wrap gap-1">
                    {row.roles.map((role) => (
                      <span key={role} className="rounded-full border border-border bg-muted px-2 py-0.5 text-2xs font-bold text-foreground">
                        {ROLE_LABELS[role]}
                      </span>
                    ))}
                  </div>
                </td>
                <td className="px-4 py-3 text-xs font-semibold">
                  {row.enabled ? <span className="text-success">● Hoạt động</span> : <span className="text-muted-foreground">○ Đã khóa</span>}
                </td>
                <td className="px-4 py-3">
                  <div className="flex justify-end gap-2">
                    <button type="button" className={ACTION} onClick={() => onEdit(row)}>
                      Sửa
                    </button>
                    {!self && (
                      <>
                        <button type="button" className={ACTION} onClick={() => onResetPin(row)}>
                          Đặt lại PIN
                        </button>
                        <button type="button" className={ACTION} onClick={() => onToggle(row)}>
                          {row.enabled ? "Khóa" : "Mở khóa"}
                        </button>
                      </>
                    )}
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
