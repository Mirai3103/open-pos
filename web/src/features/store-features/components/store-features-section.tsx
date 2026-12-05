import { useState, type ReactElement } from "react";
import { Switch } from "@/components/ui/switch";
import { BTN_DANGER, BTN_SECONDARY, FormAlert, ModalShell } from "@/features/staff/components/toggle-enabled-dialog";
import { useSetStoreFeature, useStoreFeatures } from "../api/use-store-features";
import { FeaturesLoadError } from "./store-feature-gate";
import { STORE_FEATURES, isFeatureOn, type FeatureMap, type StoreFeatureDef } from "../lib/store-features";

export interface StoreFeaturesPanelProps {
  features: FeatureMap | undefined;
  busyKey: string | null;
  error: string | null;
  onToggle: (def: StoreFeatureDef, enabled: boolean) => void;
  /** GET /features failed with nothing cached: the switches cannot show a state. */
  loadFailed?: boolean;
  onRetry?: () => void;
}

/** One row per Store Feature, in the Settings Row layout. */
export function StoreFeaturesPanel({ features, busyKey, error, onToggle, loadFailed = false, onRetry }: StoreFeaturesPanelProps): ReactElement {
  if (loadFailed && features === undefined) return <FeaturesLoadError onRetry={onRetry ?? (() => {})} />;
  return (
    <div className="divide-y divide-border">
      {STORE_FEATURES.map((def) => (
        <div
          key={def.key}
          className="flex flex-col gap-3 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between"
        >
          <div>
            <div className="text-sm font-semibold text-foreground">{def.label}</div>
            <div className="text-xs text-muted-foreground">{def.hint}</div>
          </div>
          <Switch
            className="data-unchecked:bg-muted-foreground/75 dark:data-unchecked:bg-muted-foreground/75"
            checked={isFeatureOn(features, def.key)}
            disabled={features === undefined || busyKey !== null}
            onCheckedChange={(on) => onToggle(def, on)}
            aria-label={def.label}
          />
        </div>
      ))}
      {error && (
        <div className="pt-3">
          <FormAlert message={error} />
        </div>
      )}
    </div>
  );
}

export interface TurnOffPanelProps {
  def: StoreFeatureDef;
  busy: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

/** Turning a feature off is store-wide, so it is confirmed first (spec §8.1). */
export function TurnOffPanel({ def, busy, onConfirm, onClose }: TurnOffPanelProps): ReactElement {
  return (
    <ModalShell labelledBy="feature-off-title">
      <div>
        <h2 id="feature-off-title" className="text-base font-bold text-foreground">
          {`Tắt “${def.label}”?`}
        </h2>
        <p className="mt-1 text-xs text-muted-foreground">{def.offWarning}</p>
      </div>
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
          Hủy bỏ
        </button>
        <button type="button" onClick={onConfirm} disabled={busy} className={BTN_DANGER}>
          {busy ? "Đang tắt…" : "Tắt cho toàn cửa hàng"}
        </button>
      </div>
    </ModalShell>
  );
}

export function StoreFeaturesSection(): ReactElement {
  const { map, loadFailed, refetch } = useStoreFeatures();
  const setFeature = useSetStoreFeature();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState<StoreFeatureDef | null>(null);

  const apply = async (def: StoreFeatureDef, enabled: boolean) => {
    setBusyKey(def.key);
    setError(null);
    const result = await setFeature(def.key, enabled);
    setBusyKey(null);
    setConfirming(null);
    if (!result.ok) setError(result.message);
  };

  return (
    <>
      <StoreFeaturesPanel
        features={map}
        busyKey={busyKey}
        error={error}
        onToggle={(def, on) => (on ? void apply(def, true) : setConfirming(def))}
        loadFailed={loadFailed}
        onRetry={refetch}
      />
      {confirming && (
        <TurnOffPanel
          def={confirming}
          busy={busyKey !== null}
          onConfirm={() => void apply(confirming, false)}
          onClose={() => setConfirming(null)}
        />
      )}
    </>
  );
}
