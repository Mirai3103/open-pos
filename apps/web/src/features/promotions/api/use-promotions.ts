import { useCallback, useMemo } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  getGetPromotionsCampaignsQueryKey,
  postPromotionsCampaigns,
  postPromotionsCampaignsCampaignIdArchive,
  postPromotionsCampaignsCampaignIdPromotions,
  postPromotionsCampaignsCampaignIdSetEnabled,
  postPromotionsPromotionIdArchive,
  postPromotionsPromotionIdSetEnabled,
  putPromotionsCampaignsCampaignId,
  putPromotionsPromotionId,
  useGetPromotionsCampaigns,
} from "@/api/generated/endpoints/promotions/promotions";
import type { GetPromotionsCampaigns200, PromotionsCampaignResponse } from "@/api/generated/models";
import { runCommand, type CommandResult } from "@/lib/command";
import { ApiError, unwrap, unwrapNullable } from "@/lib/unwrap";
import { PROMOTION_ERROR_MESSAGES } from "../lib/errors";
import type { CampaignBody, PromotionBody } from "../lib/promotion-form";

/**
 * Command responses from the promotions API include archived Promotions; strip
 * them when displaying the default (non-archived) view.
 */
export function stripArchivedPromotions(campaign: PromotionsCampaignResponse): PromotionsCampaignResponse {
  return {
    ...campaign,
    promotions: (campaign.promotions ?? []).filter((p) => !p.archived_at),
  };
}

function selectActive(res: GetPromotionsCampaigns200): PromotionsCampaignResponse[] {
  return (unwrapNullable(res) ?? [])
    .filter((c) => !c.archived_at)
    .map(stripArchivedPromotions);
}

function selectAll(res: GetPromotionsCampaigns200): PromotionsCampaignResponse[] {
  return unwrapNullable(res) ?? [];
}

/**
 * The on/off switches send only `enabled`, so a stale list cannot write back an
 * older definition over someone else's edit.
 */
export async function sendCampaignEnabled(campaignId: string, enabled: boolean, requestId: string) {
  return unwrap(await postPromotionsCampaignsCampaignIdSetEnabled(campaignId, { request_id: requestId, enabled }));
}

export async function sendPromotionEnabled(promotionId: string, enabled: boolean, requestId: string) {
  return unwrap(await postPromotionsPromotionIdSetEnabled(promotionId, { request_id: requestId, enabled }));
}

export function useCampaigns(includeArchived: boolean) {
  const query = useGetPromotionsCampaigns<PromotionsCampaignResponse[], ApiError>(
    includeArchived ? { include_archived: true } : undefined,
    { query: { select: includeArchived ? selectAll : selectActive } },
  );
  return {
    campaigns: query.data ?? [],
    isPending: query.isPending,
    error: query.data ? null : (query.error ?? null),
    refetch: () => void query.refetch(),
  };
}

export function usePromotionCommands() {
  const queryClient = useQueryClient();

  const invalidate = useCallback(
    () => queryClient.invalidateQueries({ queryKey: getGetPromotionsCampaignsQueryKey() }),
    [queryClient],
  );

  const exec = useCallback(
    (send: () => Promise<PromotionsCampaignResponse>): Promise<CommandResult<PromotionsCampaignResponse>> =>
      runCommand(send, { invalidate, messages: PROMOTION_ERROR_MESSAGES }),
    [invalidate],
  );

  return useMemo(
    () => ({
      createCampaign: (body: CampaignBody, requestId: string) =>
        exec(async () => unwrap(await postPromotionsCampaigns({ ...body, request_id: requestId }))),

      updateCampaign: (campaignId: string, body: CampaignBody, requestId: string) =>
        exec(async () => unwrap(await putPromotionsCampaignsCampaignId(campaignId, { ...body, request_id: requestId }))),

      archiveCampaign: (campaignId: string, requestId: string) =>
        exec(async () => unwrap(await postPromotionsCampaignsCampaignIdArchive(campaignId, { request_id: requestId }))),

      setCampaignEnabled: (campaignId: string, enabled: boolean, requestId: string) =>
        exec(() => sendCampaignEnabled(campaignId, enabled, requestId)),

      setPromotionEnabled: (promotionId: string, enabled: boolean, requestId: string) =>
        exec(() => sendPromotionEnabled(promotionId, enabled, requestId)),

      createPromotion: (campaignId: string, body: PromotionBody, requestId: string) =>
        exec(async () =>
          unwrap(await postPromotionsCampaignsCampaignIdPromotions(campaignId, { ...body, request_id: requestId })),
        ),

      updatePromotion: (promotionId: string, body: PromotionBody, requestId: string) =>
        exec(async () => unwrap(await putPromotionsPromotionId(promotionId, { ...body, request_id: requestId }))),

      archivePromotion: (promotionId: string, requestId: string) =>
        exec(async () => unwrap(await postPromotionsPromotionIdArchive(promotionId, { request_id: requestId }))),
    }),
    [exec],
  );
}
