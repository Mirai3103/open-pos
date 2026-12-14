import * as React from "react";
import {
  AlertCircle,
  Check,
  Clock,
  Layers,
  Loader2,
  Minus,
  Plus,
  RotateCcw,
  Trash2,
  X,
} from "lucide-react";
import type {
  GuestorderConfirmGuestOrderCommand,
  GuestorderRejectGuestOrderCommand,
  GuestorderStaffInboxOrderResponse,
} from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Textarea } from "@/components/ui/textarea";
import { newRequestId } from "@/lib/command";
import { playErrorBuzz, playSuccessChirp, playTapChirp } from "@/lib/sound";
import { formatVND } from "@/lib/utils";
import {
  buildConfirmPayload,
  canRejectWithReason,
  CREATE_NEW_SESSION_VALUE,
  formatRelativeTimeVi,
  guestOrderErrorMessage,
  MAX_GUEST_ITEM_QUANTITY,
  MAX_REJECTION_NOTE_LENGTH,
  REJECTION_REASONS,
  type RejectionReasonCode,
} from "../lib/inbox-helpers";

export interface PendingOrderCardProps {
  order: GuestorderStaffInboxOrderResponse;
  nowMs: number;
  onConfirm: (orderId: string, payload: GuestorderConfirmGuestOrderCommand) => Promise<unknown>;
  onReject: (orderId: string, payload: GuestorderRejectGuestOrderCommand) => Promise<unknown>;
}

export function PendingOrderCard({ order, nowMs, onConfirm, onReject }: PendingOrderCardProps) {
  const originalItems = order.items ?? [];
  const activeSessions = order.active_sessions ?? [];
  const needsSessionSelection = activeSessions.length > 1;

  const [editedQuantities, setEditedQuantities] = React.useState<Record<string, number>>({});
  const [selectedSessionChoice, setSelectedSessionChoice] = React.useState<string>("");
  const [isConfirming, setIsConfirming] = React.useState(false);
  const [confirmError, setConfirmError] = React.useState<string | null>(null);

  const [rejectOpen, setRejectOpen] = React.useState(false);
  const [rejectReason, setRejectReason] = React.useState<RejectionReasonCode>("GUEST_CHANGED_MIND");
  const [rejectNote, setRejectNote] = React.useState("");
  const [isRejecting, setIsRejecting] = React.useState(false);
  const [rejectError, setRejectError] = React.useState<string | null>(null);

  // Stable request_id per distinct payload attempt so retries are idempotent
  // while staff edits generate a fresh request_id (avoiding REQUEST_CONFLICT).
  const confirmRequestRef = React.useRef<{ key: string; id: string } | null>(null);
  const rejectRequestRef = React.useRef<{ key: string; id: string } | null>(null);

  // Derive valid session selection so a stale session cleared by polling is never submitted.
  const effectiveSessionChoice =
    selectedSessionChoice === CREATE_NEW_SESSION_VALUE ||
    activeSessions.some((s) => s.id === selectedSessionChoice)
      ? selectedSessionChoice
      : "";

  const confirmPreview = buildConfirmPayload(
    "preview",
    originalItems,
    editedQuantities,
    needsSessionSelection ? effectiveSessionChoice : undefined,
    needsSessionSelection && effectiveSessionChoice === CREATE_NEW_SESSION_VALUE,
  );

  const visibleItems = originalItems.filter((item) => {
    if (!item.id) return false;
    const qty = item.id in editedQuantities ? editedQuantities[item.id] : (item.quantity ?? 0);
    return qty > 0;
  });
  const removedCount = originalItems.length - visibleItems.length;

  const sessionReady = !needsSessionSelection || effectiveSessionChoice.length > 0;
  const canSubmitConfirm =
    Boolean(order.id) &&
    confirmPreview.canConfirm &&
    sessionReady &&
    !isConfirming &&
    !isRejecting;

  const updateItemQuantity = (itemId: string, nextQty: number) => {
    playTapChirp();
    setConfirmError(null);
    setEditedQuantities((prev) => ({
      ...prev,
      [itemId]: Math.max(0, Math.min(nextQty, MAX_GUEST_ITEM_QUANTITY)),
    }));
  };

  const restoreRemovedItems = () => {
    playTapChirp();
    setConfirmError(null);
    setEditedQuantities((prev) => {
      const next = { ...prev };
      for (const item of originalItems) {
        if (item.id && next[item.id] === 0) {
          delete next[item.id];
        }
      }
      return next;
    });
  };

  const handleConfirm = async () => {
    if (!order.id || !confirmPreview.canConfirm || !sessionReady) return;
    setConfirmError(null);

    const payloadKey = JSON.stringify({
      items: confirmPreview.payload?.items ?? [],
      target: confirmPreview.payload?.target_service_session_id ?? null,
      createNew: confirmPreview.payload?.create_new_session ?? false,
    });
    const requestId =
      confirmRequestRef.current?.key === payloadKey
        ? confirmRequestRef.current.id
        : newRequestId();
    confirmRequestRef.current = { key: payloadKey, id: requestId };

    const built = buildConfirmPayload(
      requestId,
      originalItems,
      editedQuantities,
      needsSessionSelection ? effectiveSessionChoice : undefined,
      needsSessionSelection && effectiveSessionChoice === CREATE_NEW_SESSION_VALUE,
    );
    if (!built.canConfirm || !built.payload) return;

    setIsConfirming(true);
    try {
      await onConfirm(order.id, built.payload);
      playSuccessChirp();
    } catch (err) {
      playErrorBuzz();
      setConfirmError(guestOrderErrorMessage(err));
    } finally {
      setIsConfirming(false);
    }
  };

  const effectiveRejectNote = rejectReason === "OTHER" ? rejectNote : "";
  const canSubmitReject =
    Boolean(order.id) &&
    canRejectWithReason(rejectReason, effectiveRejectNote) &&
    !isRejecting &&
    !isConfirming;

  const handleReject = async () => {
    if (!order.id || !canSubmitReject) return;
    setRejectError(null);

    const trimmedNote = rejectReason === "OTHER" ? rejectNote.trim() : "";
    const payloadKey = `${rejectReason}::${trimmedNote}`;
    const requestId =
      rejectRequestRef.current?.key === payloadKey
        ? rejectRequestRef.current.id
        : newRequestId();
    rejectRequestRef.current = { key: payloadKey, id: requestId };

    setIsRejecting(true);
    try {
      await onReject(order.id, {
        request_id: requestId,
        reason_code: rejectReason,
        ...(trimmedNote ? { note: trimmedNote } : {}),
      });
      playSuccessChirp();
      setRejectOpen(false);
    } catch (err) {
      playErrorBuzz();
      setRejectError(guestOrderErrorMessage(err));
    } finally {
      setIsRejecting(false);
    }
  };

  const relativeTime = formatRelativeTimeVi(order.created_at, nowMs);

  return (
    <article className="rounded-2xl border border-warning/35 bg-card p-4 shadow-card space-y-3">
      {/* Header */}
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h3 className="font-mono text-base font-bold text-foreground truncate">
              {order.table_name ?? "Bàn"}
            </h3>
            <span className="inline-flex items-center rounded-full border border-warning/35 bg-warning-soft px-2 py-0.5 text-2xs font-bold text-warning">
              Chờ duyệt
            </span>
          </div>
          {relativeTime && (
            <div className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
              <Clock className="size-3.5 shrink-0" />
              <span>{relativeTime}</span>
            </div>
          )}
        </div>
        <div className="text-right shrink-0">
          <div className="text-3xs font-semibold uppercase tracking-wider text-muted-foreground">
            Tạm tính
          </div>
          <div className="font-mono text-sm font-bold text-foreground tabular-nums">
            {formatVND(confirmPreview.estimatedTotalVnd)}
          </div>
        </div>
      </div>

      {/* Items */}
      <div className="divide-y divide-border rounded-xl border border-border bg-background/60">
        {visibleItems.map((item) => {
          const itemId = item.id!;
          const qty = itemId in editedQuantities ? editedQuantities[itemId] : (item.quantity ?? 1);
          const unitPrice = item.unit_price_vnd ?? 0;
          const lineTotal = unitPrice * qty;
          const modifiers = item.modifiers ?? [];

          return (
            <div key={itemId} className="p-3 space-y-2">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-sm font-semibold text-foreground leading-snug">
                      {item.item_name}
                    </span>
                    {item.size_name && (
                      <span className="rounded-md bg-muted px-1.5 py-0.5 text-2xs font-semibold text-muted-foreground">
                        {item.size_name}
                      </span>
                    )}
                  </div>
                  {modifiers.length > 0 && (
                    <div className="flex flex-wrap gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                      {modifiers.map((mod, idx) => (
                        <span key={mod.option_id ?? `${itemId}-mod-${idx}`}>
                          + {mod.name}
                          {mod.surcharge_vnd ? (
                            <span className="font-mono tabular-nums">
                              {` (+${formatVND(mod.surcharge_vnd)})`}
                            </span>
                          ) : null}
                        </span>
                      ))}
                    </div>
                  )}
                  {item.preparation_note && (
                    <p className="rounded-lg bg-muted/70 px-2 py-1 text-xs italic text-muted-foreground">
                      Ghi chú: {item.preparation_note}
                    </p>
                  )}
                </div>

                <div className="text-right shrink-0 font-mono text-sm font-bold text-foreground tabular-nums">
                  {formatVND(lineTotal)}
                </div>
              </div>

              {/* Inline - / + / Xóa controls */}
              <div className="flex items-center justify-between gap-2 pt-1">
                <span className="font-mono text-2xs text-muted-foreground tabular-nums">
                  {`${formatVND(unitPrice)} / món`}
                </span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    aria-label={`Giảm số lượng ${item.item_name}`}
                    disabled={qty <= 1 || isConfirming || isRejecting}
                    onClick={() => updateItemQuantity(itemId, qty - 1)}
                    className="flex h-9 w-9 items-center justify-center rounded-lg border border-border bg-card text-foreground transition hover:bg-muted disabled:opacity-40 disabled:cursor-not-allowed"
                  >
                    <Minus className="size-4" />
                  </button>
                  <span className="min-w-7 text-center font-mono text-sm font-bold text-foreground tabular-nums">
                    {qty}
                  </span>
                  <button
                    type="button"
                    aria-label={`Tăng số lượng ${item.item_name}`}
                    disabled={qty >= MAX_GUEST_ITEM_QUANTITY || isConfirming || isRejecting}
                    onClick={() => updateItemQuantity(itemId, qty + 1)}
                    className="flex h-9 w-9 items-center justify-center rounded-lg border border-border bg-card text-foreground transition hover:bg-muted disabled:opacity-40 disabled:cursor-not-allowed"
                  >
                    <Plus className="size-4" />
                  </button>
                  <button
                    type="button"
                    aria-label={`Xóa ${item.item_name}`}
                    disabled={isConfirming || isRejecting}
                    onClick={() => updateItemQuantity(itemId, 0)}
                    className="ml-1 inline-flex h-9 items-center gap-1 rounded-lg border border-destructive/30 bg-destructive-soft px-2.5 text-xs font-semibold text-destructive transition hover:bg-destructive/20 disabled:opacity-40"
                  >
                    <Trash2 className="size-3.5" />
                    <span>Xóa</span>
                  </button>
                </div>
              </div>
            </div>
          );
        })}

        {visibleItems.length === 0 && (
          <div className="p-3 text-center text-xs font-medium text-warning">
            Để bỏ tất cả món, hãy chọn Từ chối
          </div>
        )}
      </div>

      {removedCount > 0 && (
        <div className="flex items-center justify-between rounded-xl bg-muted/60 px-3 py-2 text-xs text-muted-foreground">
          <span>{`Đã bỏ ${removedCount} món khỏi lượt xác nhận này`}</span>
          <button
            type="button"
            disabled={isConfirming || isRejecting}
            onClick={restoreRemovedItems}
            className="inline-flex items-center gap-1 font-semibold text-primary hover:underline disabled:opacity-50"
          >
            <RotateCcw className="size-3.5" />
            <span>Khôi phục</span>
          </button>
        </div>
      )}

      {/* Multi-session disambiguation */}
      {needsSessionSelection && (
        <div className="rounded-xl border border-warning/35 bg-warning-soft/60 p-3 space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-bold text-warning">
            <Layers className="size-4 shrink-0" />
            <span>Bàn đang có nhiều phiên — chọn phiên để ghép đơn:</span>
          </div>
          <div className="flex flex-wrap gap-2">
            {activeSessions.map((session) => {
              if (!session.id) return null;
              const isSelected = effectiveSessionChoice === session.id;
              return (
                <button
                  key={session.id}
                  type="button"
                  disabled={isConfirming || isRejecting}
                  onClick={() => {
                    playTapChirp();
                    setConfirmError(null);
                    setSelectedSessionChoice(session.id!);
                  }}
                  aria-pressed={isSelected}
                  className={`min-h-[40px] rounded-xl border px-3 py-1.5 font-mono text-xs font-bold transition ${
                    isSelected
                      ? "border-primary bg-primary text-primary-foreground shadow-xs"
                      : "border-border bg-card text-foreground hover:bg-muted"
                  }`}
                >
                  {`#${session.service_number ?? session.id.slice(0, 6)}`}
                </button>
              );
            })}
            <button
              type="button"
              disabled={isConfirming || isRejecting}
              onClick={() => {
                playTapChirp();
                setConfirmError(null);
                setSelectedSessionChoice(CREATE_NEW_SESSION_VALUE);
              }}
              aria-pressed={effectiveSessionChoice === CREATE_NEW_SESSION_VALUE}
              className={`min-h-[40px] rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                effectiveSessionChoice === CREATE_NEW_SESSION_VALUE
                  ? "border-primary bg-primary text-primary-foreground shadow-xs"
                  : "border-border bg-card text-foreground hover:bg-muted"
              }`}
            >
              + Tạo phiên mới
            </button>
          </div>
          {!effectiveSessionChoice && (
            <p className="text-2xs font-medium text-warning">
              Vui lòng chọn 1 phiên phục vụ hoặc tạo phiên mới trước khi xác nhận.
            </p>
          )}
        </div>
      )}

      {/* Inline API Error */}
      {confirmError && (
        <div
          role="alert"
          className="flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-medium text-destructive"
        >
          <AlertCircle className="size-4 shrink-0 mt-0.5" />
          <span>{confirmError}</span>
        </div>
      )}

      {/* Actions */}
      <div className="flex items-center gap-2 pt-1">
        <Button
          type="button"
          disabled={!canSubmitConfirm}
          onClick={() => void handleConfirm()}
          className="flex-1 min-h-[44px] rounded-xl font-bold"
        >
          {isConfirming ? (
            <>
              <Loader2 className="size-4 animate-spin" />
              <span>Đang gửi...</span>
            </>
          ) : (
            <>
              <Check className="size-4" />
              <span>Xác nhận gửi pha chế</span>
            </>
          )}
        </Button>

        <Popover
          open={rejectOpen}
          onOpenChange={(nextOpen) => {
            setRejectOpen(nextOpen);
            if (nextOpen) {
              setRejectError(null);
            }
          }}
        >
          <PopoverTrigger
            render={
              <Button
                type="button"
                variant="outline"
                disabled={isConfirming || isRejecting}
                className="min-h-[44px] rounded-xl border-destructive/35 text-destructive hover:bg-destructive-soft hover:text-destructive font-semibold"
              />
            }
          >
            <X className="size-4" />
            <span>Từ chối</span>
          </PopoverTrigger>
          <PopoverContent align="end" className="z-60 w-80 space-y-3 border border-border">
            <div className="space-y-1">
              <h4 className="text-sm font-bold text-foreground">Lý do từ chối yêu cầu</h4>
              <p className="text-xs text-muted-foreground">
                Khách tại {order.table_name ?? "bàn"} sẽ thấy trạng thái từ chối này.
              </p>
            </div>

            <div className="grid grid-cols-2 gap-1.5">
              {REJECTION_REASONS.map((reason) => {
                const selected = rejectReason === reason.code;
                return (
                  <button
                    key={reason.code}
                    type="button"
                    onClick={() => {
                      playTapChirp();
                      setRejectReason(reason.code);
                      if (reason.code !== "OTHER") {
                        setRejectNote("");
                      }
                      setRejectError(null);
                    }}
                    aria-pressed={selected}
                    className={`min-h-[40px] rounded-xl border px-2.5 py-2 text-xs font-semibold text-left transition ${
                      selected
                        ? "border-destructive bg-destructive-soft text-destructive"
                        : "border-border bg-card text-foreground hover:bg-muted"
                    }`}
                  >
                    {reason.label}
                  </button>
                );
              })}
            </div>

            {rejectReason === "OTHER" && (
              <div className="space-y-1">
                <label className="text-xs font-semibold text-foreground">
                  Ghi chú lý do <span className="text-destructive">*</span>
                </label>
                <Textarea
                  value={rejectNote}
                  onChange={(e) => {
                    setRejectNote(e.target.value);
                    setRejectError(null);
                  }}
                  maxLength={MAX_REJECTION_NOTE_LENGTH}
                  placeholder="Nhập lý do cụ thể..."
                  className="min-h-20 text-sm"
                />
              </div>
            )}

            {rejectError && (
              <p role="alert" className="text-xs font-medium text-destructive">
                {rejectError}
              </p>
            )}

            <div className="flex items-center justify-end gap-2">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={isRejecting}
                onClick={() => setRejectOpen(false)}
                className="rounded-xl"
              >
                Đóng
              </Button>
              <Button
                type="button"
                variant="destructive"
                size="sm"
                disabled={!canSubmitReject}
                onClick={() => void handleReject()}
                className="min-h-[36px] rounded-xl font-bold"
              >
                {isRejecting ? (
                  <>
                    <Loader2 className="size-3.5 animate-spin" />
                    <span>Đang xử lý...</span>
                  </>
                ) : (
                  <span>Xác nhận từ chối</span>
                )}
              </Button>
            </div>
          </PopoverContent>
        </Popover>
      </div>
    </article>
  );
}
