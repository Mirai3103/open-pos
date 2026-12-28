import type { ReactElement, ReactNode } from "react";
import { Navigate } from "@tanstack/react-router";
import { useStoreFeatures } from "../api/use-store-features";
import { gateDecision } from "../lib/store-features";

export const FEATURES_LOAD_ERROR = "Không tải được trạng thái tính năng cửa hàng.";

export function FeaturesLoadError({ onRetry }: { onRetry: () => void }): ReactElement {
  return (
    <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive">
      {FEATURES_LOAD_ERROR}
      <button type="button" onClick={onRetry} className="min-h-[48px] font-bold underline">
        Thử lại
      </button>
    </div>
  );
}

/**
 * Renders a gated screen only while its Store Feature is on. The route guard
 * covers navigation; this covers a switch-off noticed mid-session, when a
 * FEATURE_DISABLED response invalidates GET /features.
 */
export function StoreFeatureGate({
  featureKey,
  defaultEnabled = false,
  redirectTo = "/manage",
  children,
}: {
  featureKey: string;
  defaultEnabled?: boolean;
  redirectTo?: string;
  children: ReactNode;
}): ReactElement | null {
  const { map, loadFailed, refetch } = useStoreFeatures();
  const decision = gateDecision(map, featureKey, defaultEnabled);
  if (decision === "redirect") return <Navigate to={redirectTo} />;
  if (decision === "wait") return loadFailed ? <FeaturesLoadError onRetry={refetch} /> : null;
  return <>{children}</>;
}
