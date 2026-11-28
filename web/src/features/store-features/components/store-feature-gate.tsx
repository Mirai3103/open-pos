import type { ReactElement, ReactNode } from "react";
import { Navigate } from "@tanstack/react-router";
import { useStoreFeatures } from "../api/use-store-features";
import { gateDecision } from "../lib/store-features";

/**
 * Renders a gated screen only while its Store Feature is on. The route guard
 * covers navigation; this covers a switch-off noticed mid-session, when a
 * FEATURE_DISABLED response invalidates GET /features.
 */
export function StoreFeatureGate({ featureKey, children }: { featureKey: string; children: ReactNode }): ReactElement | null {
  const { map } = useStoreFeatures();
  const decision = gateDecision(map, featureKey);
  if (decision === "redirect") return <Navigate to="/manage" />;
  if (decision === "wait") return null;
  return <>{children}</>;
}
