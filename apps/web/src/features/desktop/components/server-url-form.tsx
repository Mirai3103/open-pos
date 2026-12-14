import { useState, type FormEvent, type ReactElement } from "react";
import { CheckCircle2, Loader2, Server, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  normalizeServerUrlInput,
  saveDesktopServerUrl,
  testDesktopServerUrl,
  type DesktopConfig,
  type DesktopTestResult,
} from "@/lib/desktop-config";

interface ServerUrlFormProps {
  initialUrl?: string | null;
  submitLabel: string;
  onSaved: (cfg: DesktopConfig) => void;
  onCancel?: () => void;
}

export function ServerUrlForm({ initialUrl, submitLabel, onSaved, onCancel }: ServerUrlFormProps): ReactElement {
  const [rawUrl, setRawUrl] = useState(initialUrl ?? "");
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testResult, setTestResult] = useState<DesktopTestResult | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);

  const normalized = normalizeServerUrlInput(rawUrl);

  async function handleTest(): Promise<DesktopTestResult | null> {
    if (!normalized) return null;
    setTesting(true);
    setSaveError(null);
    try {
      const res = await testDesktopServerUrl(normalized);
      setTestResult(res);
      return res;
    } catch {
      const fallback: DesktopTestResult = { ok: false, error: "Không thể thực hiện kiểm tra kết nối." };
      setTestResult(fallback);
      return fallback;
    } finally {
      setTesting(false);
    }
  }

  async function persistNormalized(): Promise<void> {
    if (!normalized) return;
    setSaving(true);
    setSaveError(null);
    try {
      const cfg = await saveDesktopServerUrl(normalized);
      onSaved(cfg);
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : "Không thể lưu địa chỉ máy chủ.");
    } finally {
      setSaving(false);
    }
  }

  async function handleSubmit(e: FormEvent): Promise<void> {
    e.preventDefault();
    if (!normalized) return;
    const result = await handleTest();
    if (result?.ok) {
      await persistNormalized();
    }
  }

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
      <div className="space-y-2">
        <label htmlFor="desktop-server-url" className="text-sm font-semibold text-foreground">
          Địa chỉ máy chủ Open POS
        </label>
        <div className="relative">
          <Server className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            id="desktop-server-url"
            type="text"
            inputMode="url"
            autoComplete="off"
            placeholder="http://192.168.1.50:8080"
            value={rawUrl}
            onChange={(e) => {
              setRawUrl(e.target.value);
              setTestResult(null);
              setSaveError(null);
            }}
            className="h-12 pl-9 font-mono text-sm"
          />
        </div>
        {normalized && normalized !== rawUrl.trim() && (
          <p className="text-xs text-muted-foreground">
            Sẽ lưu dưới dạng: <span className="font-mono text-foreground">{normalized}</span>
          </p>
        )}
      </div>

      {testResult && (
        <div
          className={`flex items-start gap-2 rounded-lg border p-3 text-sm ${
            testResult.ok
              ? "border-success/30 bg-success-soft text-success"
              : "border-destructive/30 bg-destructive-soft text-destructive"
          }`}
        >
          {testResult.ok ? (
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" />
          ) : (
            <XCircle className="mt-0.5 h-4 w-4 shrink-0" />
          )}
          <div className="space-y-1">
            {testResult.ok ? (
              <p className="font-medium">
                Kết nối thành công{testResult.version ? ` (máy chủ ${testResult.version})` : ""}.
              </p>
            ) : (
              <>
                <p className="font-medium">{testResult.error ?? "Không thể kết nối tới máy chủ."}</p>
                <button
                  type="button"
                  disabled={saving}
                  onClick={() => void persistNormalized()}
                  className="text-xs font-semibold underline underline-offset-2"
                >
                  Vẫn lưu địa chỉ này để kết nối sau
                </button>
              </>
            )}
          </div>
        </div>
      )}

      {saveError && (
        <p className="rounded-lg border border-destructive/30 bg-destructive-soft p-3 text-sm text-destructive">
          {saveError}
        </p>
      )}

      <div className="flex flex-wrap items-center justify-end gap-2 pt-2">
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel} disabled={testing || saving}>
            Hủy
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          disabled={!normalized || testing || saving}
          onClick={() => void handleTest()}
        >
          {testing && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          Kiểm tra kết nối
        </Button>
        <Button type="submit" disabled={!normalized || testing || saving}>
          {(testing || saving) && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}
