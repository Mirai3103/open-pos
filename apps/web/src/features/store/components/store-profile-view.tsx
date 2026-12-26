import { useCallback, useEffect, useState, type ReactElement } from "react";
import { useBlocker } from "@tanstack/react-router";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import { useRetryableRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { ApiError } from "@/lib/unwrap";
import { useSessionStore } from "@/stores/use-session-store";
import { useSaveStoreProfile, useStoreBanks, useStoreProfile } from "../api/use-store-profile";
import { draftFromProfile, fieldForErrorCode, isDraftDirty, toUpdateCommand, type StoreDraft, type StoreField } from "../lib/store-form";
import { StoreProfileForm } from "./store-profile-form";

export function StoreProfileView(): ReactElement {
  const { profile, isPending, error } = useStoreProfile();
  const { banks } = useStoreBanks();
  const save = useSaveStoreProfile();

  const [saved, setSaved] = useState<StoreDraft | null>(null);
  const [draft, setDraft] = useState<StoreDraft | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<StoreField, string>>>({});
  const [isSaving, setIsSaving] = useState(false);
  const [toast, setToast] = useState<StockToastMessage | null>(null);
  // One request id per save intent, kept across a retry of the same draft.
  const requestId = useRetryableRequestId();

  useEffect(() => {
    if (profile && saved === null) {
      const initial = draftFromProfile(profile);
      // oxlint-disable-next-line react/set-state-in-effect
      setSaved(initial);
      // oxlint-disable-next-line react/set-state-in-effect
      setDraft(initial);
    }
  }, [profile, saved]);

  const isDirty = draft !== null && saved !== null && isDraftDirty(draft, saved);

  useBlocker({
    // An ended session cannot save, and its redirect to login runs only once.
    shouldBlockFn: () =>
      isDirty &&
      useSessionStore.getState().state !== "signed_out" &&
      !window.confirm("Bỏ các thay đổi chưa lưu?"),
    enableBeforeUnload: isDirty,
  });

  const onChange = useCallback((patch: Partial<StoreDraft>) => {
    requestId.reset();
    setDraft((prev) => (prev ? { ...prev, ...patch } : prev));
    setFieldErrors((prev) => {
      const next = { ...prev };
      for (const key of Object.keys(patch)) delete next[key as StoreField];
      return next;
    });
  }, [requestId]);

  const onSave = async () => {
    if (!draft || isSaving) return;
    setIsSaving(true);
    try {
      const result = await save(toUpdateCommand(draft, requestId.idFor(draft)));
      const next = draftFromProfile(result);
      setSaved(next);
      setDraft(next);
      setFieldErrors({});
      requestId.reset();
      setToast({ text: "Đã lưu thông tin quán", tone: "success" });
    } catch (err) {
      const message = messageForError(err);
      const field = err instanceof ApiError ? fieldForErrorCode(err.code) : null;
      if (field) setFieldErrors({ [field]: message });
      else setToast({ text: message, tone: "error" });
    } finally {
      setIsSaving(false);
    }
  };

  if (isPending || !draft) {
    return <p className="text-sm text-muted-foreground">{error ? messageForError(error) : "Đang tải thông tin quán..."}</p>;
  }

  return (
    <div className="mx-auto w-full max-w-7xl space-y-4">
      <StoreProfileForm
        draft={draft}
        banks={banks}
        fieldErrors={fieldErrors}
        isSaving={isSaving}
        isDirty={isDirty}
        onChange={onChange}
        onSave={() => void onSave()}
      />
      <StockToast toast={toast} onDismiss={() => setToast(null)} />
    </div>
  );
}
