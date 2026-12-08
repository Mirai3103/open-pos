import { useCallback, useMemo } from "react";
import { keepPreviousData, useQueryClient, type Query, type QueryClient } from "@tanstack/react-query";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import {
  getGetInventoryRecipesOwnerKindOwnerIdQueryOptions,
  patchInventoryIngredientsIngredientIdName,
  postInventoryBatchProductions,
  postInventoryBatchProductionsProductionIdVoid,
  postInventoryIngredients,
  postInventoryIngredientsIngredientIdAdjustments,
  postInventoryIngredientsIngredientIdCosts,
  postInventoryIngredientsIngredientIdRetirement,
  postInventoryReceipts,
  postInventoryReceiptsReceiptIdVoid,
  putInventoryIngredientsIngredientIdBatchRecipe,
  putInventoryIngredientsIngredientIdUnits,
  putInventoryRecipesOwnerKindOwnerId,
  useGetInventoryBatchOptions,
  useGetInventoryBatchProductions,
  useGetInventoryCostingMenu,
  useGetInventoryIngredients,
  useGetInventoryIngredientsIngredientId,
  useGetInventoryIngredientsIngredientIdStockCard,
  useGetInventoryReceipts,
  useGetInventoryRecipesOwnerKindOwnerId,
  useGetInventoryReportsGrossProfit,
  useGetInventoryStock,
} from "@/api/generated/endpoints/inventory/inventory";
import type {
  GetInventoryBatchOptions200,
  GetInventoryBatchProductions200,
  GetInventoryCostingMenu200,
  GetInventoryIngredients200,
  GetInventoryIngredientsIngredientId200,
  GetInventoryIngredientsIngredientIdStockCard200,
  GetInventoryReceipts200,
  GetInventoryRecipesOwnerKindOwnerId200,
  GetInventoryReportsGrossProfit200,
  GetInventoryStock200,
  InventoryIngredientDetailResponse,
  InventoryProductionResponse,
  InventoryReceiptResponse,
  InventoryGrossProfitResponse,
  InventoryIngredientUnitInput,
  InventoryMenuCostingResponse,
  InventoryRecipeLineInput,
  InventoryRecipeResponse,
  InventoryUnitRef,
} from "@/api/generated/models";
import { FEATURE_DISABLED_NOTICE_MS, isFeatureDisabledError } from "@/lib/feature-disabled";
import { newRequestId } from "@/lib/command";
import { queryClient } from "@/lib/query-client";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import { unwrap, unwrapNullable, type ApiError } from "@/lib/unwrap";
import { inventoryErrorMessage } from "../lib/errors";
import { reportParams, type ReportRange } from "../lib/report-range";
import { toIngredientRow, toIngredientRows, type CreateIngredientForm, type IngredientRow } from "../lib/ingredients";
import type { RecipeOwnerKind } from "../lib/recipe-draft";
import type { AdjustmentCommand } from "../lib/adjustment-draft";
import { toBatchOptions, type BatchOptionItem } from "../lib/batch-production";
import type { ReceiptCommand } from "../lib/receipt-draft";
import { toStockSnapshot, type StockSnapshot } from "../lib/stock";
import { cardParams, listParams, toStockCard, type StockCardModel } from "../lib/stock-card";

/** Every inventory read's query key starts with its path. */
const isInventoryQuery = (query: Query): boolean => {
  const head = query.queryKey[0];
  return typeof head === "string" && head.startsWith("/inventory");
};

const selectRows = (res: GetInventoryIngredients200): IngredientRow[] => toIngredientRows(unwrapNullable(res));

export function useIngredients() {
  const query = useGetInventoryIngredients<IngredientRow[], ApiError>({ query: { select: selectRows } });
  return {
    rows: query.data ?? [],
    isPending: query.isPending,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectDetail = (res: GetInventoryIngredientsIngredientId200): InventoryIngredientDetailResponse => unwrap(res);

export function useIngredientDetail(id: string | null) {
  const query = useGetInventoryIngredientsIngredientId<InventoryIngredientDetailResponse, ApiError>(id ?? "", {
    query: { enabled: id !== null, select: selectDetail },
  });
  return { detail: query.data ?? null, isPending: query.isPending, error: query.data ? null : query.error };
}

const selectCosting = (res: GetInventoryCostingMenu200): InventoryMenuCostingResponse => unwrap(res);

/** GET /inventory/costing/menu (spec §7.1). Needs inventory.view_costs. */
export function useMenuCosting() {
  const query = useGetInventoryCostingMenu<InventoryMenuCostingResponse, ApiError>({ query: { select: selectCosting, staleTime: 0 } });
  return {
    costing: query.data ?? null,
    isPending: query.isPending,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectRecipe = (res: GetInventoryRecipesOwnerKindOwnerId200): InventoryRecipeResponse => unwrap(res);

/**
 * GET /inventory/recipes/:owner_kind/:owner_id. A missing Recipe reads as no
 * lines. The result is not kept once the editor closes (gcTime 0), so the next
 * open never starts from a Recipe that was saved or cleared in the meantime.
 */
export function useRecipe(target: { ownerKind: RecipeOwnerKind; ownerId: string } | null) {
  const query = useGetInventoryRecipesOwnerKindOwnerId<InventoryRecipeResponse, ApiError>(
    target?.ownerKind ?? "menu-item",
    target?.ownerId ?? "",
    { query: { enabled: target !== null, select: selectRecipe, gcTime: 0 } },
  );
  return { recipe: query.data ?? null, isPending: query.isPending, error: query.data ? null : query.error };
}

/** One Recipe on demand, for "Sao chép từ size …". */
export async function fetchRecipe(ownerKind: RecipeOwnerKind, ownerId: string): Promise<InventoryRecipeResponse> {
  return unwrap(await queryClient.fetchQuery(getGetInventoryRecipesOwnerKindOwnerIdQueryOptions(ownerKind, ownerId, { query: { staleTime: 0, gcTime: 0 } })));
}

const selectReport = (res: GetInventoryReportsGrossProfit200): InventoryGrossProfitResponse => unwrap(res);

/** GET /inventory/reports/gross-profit (spec §7.2). The previous period stays on screen while the next loads. */
export function useGrossProfit(range: ReportRange | null) {
  const query = useGetInventoryReportsGrossProfit<InventoryGrossProfitResponse, ApiError>(
    range ? reportParams(range) : { from: "", to: "" },
    { query: { enabled: range !== null, select: selectReport, placeholderData: keepPreviousData } },
  );
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectStock = (res: GetInventoryStock200): StockSnapshot => toStockSnapshot(unwrapNullable(res));

/** GET /inventory/stock (spec §6.2). Refetched on every mount: every sale moves it. */
export function useStock() {
  const query = useGetInventoryStock<StockSnapshot, ApiError>({ query: { select: selectStock, staleTime: 0 } });
  return {
    snapshot: query.data ?? null,
    isPending: query.isPending,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectCard = (res: GetInventoryIngredientsIngredientIdStockCard200): StockCardModel => toStockCard(unwrap(res));

/**
 * GET /inventory/ingredients/:id/stock-card. The previous period stays on
 * screen while the next loads; callers key the component by Ingredient so one
 * Ingredient's card never stands in for another's.
 */
export function useStockCard(id: string | null, range: ReportRange | null) {
  const query = useGetInventoryIngredientsIngredientIdStockCard<StockCardModel, ApiError>(
    id ?? "",
    range ? cardParams(range) : { from: "", to: "" },
    { query: { enabled: id !== null && range !== null, select: selectCard, staleTime: 0, placeholderData: keepPreviousData } },
  );
  return {
    card: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectReceipts = (res: GetInventoryReceipts200): InventoryReceiptResponse[] => unwrapNullable(res) ?? [];

/** GET /inventory/receipts. Amounts are null without inventory.view_costs. */
export function useReceipts(range: ReportRange | null) {
  const query = useGetInventoryReceipts<InventoryReceiptResponse[], ApiError>(range ? listParams(range) : { from: "", to: "" }, {
    query: { enabled: range !== null, select: selectReceipts, staleTime: 0, placeholderData: keepPreviousData },
  });
  return {
    receipts: query.data ?? [],
    isPending: query.isPending,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectProductions = (res: GetInventoryBatchProductions200): InventoryProductionResponse[] => unwrapNullable(res) ?? [];

/** GET /inventory/batch-productions. */
export function useProductions(range: ReportRange | null) {
  const query = useGetInventoryBatchProductions<InventoryProductionResponse[], ApiError>(range ? listParams(range) : { from: "", to: "" }, {
    query: { enabled: range !== null, select: selectProductions, staleTime: 0, placeholderData: keepPreviousData },
  });
  return {
    productions: query.data ?? [],
    isPending: query.isPending,
    error: query.data ? null : query.error,
    refetch: () => void query.refetch(),
  };
}

const selectBatchOptions = (res: GetInventoryBatchOptions200): BatchOptionItem[] => toBatchOptions(unwrapNullable(res));

/** GET /inventory/batch-options: inventory.record_batches, no costs (spec §5). */
export function useBatchOptions(enabled: boolean) {
  const query = useGetInventoryBatchOptions<BatchOptionItem[], ApiError>({ query: { enabled, select: selectBatchOptions, staleTime: 0 } });
  return { options: query.data ?? [], isPending: query.isPending, error: query.data ? null : query.error };
}

export type InventoryResult<T> = { ok: true; value: T } | { ok: false; message: string };

export interface RecordCostInput {
  amountVnd: number;
  quantity: number;
  unit: InventoryUnitRef;
}

export type Schedule = (fn: () => void, ms: number) => void;

const scheduleTimeout: Schedule = (fn, ms) => {
  setTimeout(fn, ms);
};

/**
 * One inventory mutation, then a refetch of every inventory read whether it
 * worked or not. A FEATURE_DISABLED refusal is returned at once instead: every
 * inventory read would be refused too, and waiting for those refusals (and
 * their retry) would hold back the message on screen. The Store Feature
 * switch is refreshed one notice window later, so the screen closes itself
 * once the refusal has been read (spec §8.1).
 */
export async function runInventoryCommand<T>(
  client: QueryClient,
  send: () => Promise<T>,
  schedule: Schedule = scheduleTimeout,
): Promise<InventoryResult<T>> {
  let result: InventoryResult<T>;
  let refreshReads = true;
  try {
    const value = await send();
    playSuccessChirp();
    result = { ok: true, value };
  } catch (error) {
    playErrorBuzz();
    if (isFeatureDisabledError(error)) {
      refreshReads = false;
      schedule(() => void client.invalidateQueries({ queryKey: getGetFeaturesQueryKey() }), FEATURE_DISABLED_NOTICE_MS);
    }
    result = { ok: false, message: inventoryErrorMessage(error) };
  }
  if (refreshReads) await client.invalidateQueries({ predicate: isInventoryQuery });
  return result;
}

/**
 * Every inventory mutation: no Manager PIN (spec §6.1), sent through runInventoryCommand.
 * The request_id is fresh unless the caller passes a retry-stable one, so a retry
 * after a lost response replays on the server instead of recording twice.
 */
export function useInventoryCommands() {
  const client = useQueryClient();

  const run = useCallback(<T>(send: () => Promise<T>): Promise<InventoryResult<T>> => runInventoryCommand(client, send), [client]);

  return useMemo(
    () => ({
      createIngredient: (form: CreateIngredientForm) =>
        run(async () =>
          toIngredientRow(
            unwrap(
              await postInventoryIngredients({
                request_id: newRequestId(),
                name: form.name,
                kind: form.kind,
                stock_unit: form.stockUnit,
              }),
            ),
          ),
        ),

      rename: (id: string, name: string) =>
        run(async () => {
          unwrapNullable(await patchInventoryIngredientsIngredientIdName(id, { request_id: newRequestId(), name }));
        }),

      retire: (id: string) =>
        run(async () => {
          unwrapNullable(await postInventoryIngredientsIngredientIdRetirement(id, { request_id: newRequestId() }));
        }),

      setUnits: (id: string, units: InventoryIngredientUnitInput[]) =>
        run(async () => {
          unwrapNullable(await putInventoryIngredientsIngredientIdUnits(id, { request_id: newRequestId(), units }));
        }),

      recordCost: (id: string, input: RecordCostInput) =>
        run(async () => {
          unwrapNullable(
            await postInventoryIngredientsIngredientIdCosts(id, {
              request_id: newRequestId(),
              amount_vnd: input.amountVnd,
              quantity: input.quantity,
              unit: input.unit,
            }),
          );
        }),

      setBatchRecipe: (id: string, yieldQuantity: number, lines: InventoryRecipeLineInput[]) =>
        run(async () => {
          unwrapNullable(
            await putInventoryIngredientsIngredientIdBatchRecipe(id, {
              request_id: newRequestId(),
              yield_quantity: yieldQuantity,
              lines,
            }),
          );
        }),

      /** An empty list deletes the Recipe (spec §6.2). */
      setRecipe: (ownerKind: RecipeOwnerKind, ownerId: string, lines: InventoryRecipeLineInput[]) =>
        run(async () => {
          unwrapNullable(await putInventoryRecipesOwnerKindOwnerId(ownerKind, ownerId, { request_id: newRequestId(), lines }));
        }),

      /** A Stock Receipt; each line also becomes the Ingredient's newest cost (spec §3.2). */
      recordReceipt: (command: ReceiptCommand, requestId?: string) =>
        run(async () => unwrap(await postInventoryReceipts({ request_id: requestId ?? newRequestId(), ...command }))),

      voidReceipt: (id: string, reason: string, requestId?: string) =>
        run(async () => {
          unwrapNullable(await postInventoryReceiptsReceiptIdVoid(id, { request_id: requestId ?? newRequestId(), reason }));
        }),

      /** Allowed for a Barista (inventory.record_batches). */
      recordProduction: (ingredientId: string, batches: number, requestId?: string) =>
        run(async () => {
          unwrapNullable(await postInventoryBatchProductions({ request_id: requestId ?? newRequestId(), ingredient_id: ingredientId, batches }));
        }),

      voidProduction: (id: string, reason: string, requestId?: string) =>
        run(async () => {
          unwrapNullable(await postInventoryBatchProductionsProductionIdVoid(id, { request_id: requestId ?? newRequestId(), reason }));
        }),

      recordAdjustment: (ingredientId: string, command: AdjustmentCommand, requestId?: string) =>
        run(async () => {
          unwrapNullable(await postInventoryIngredientsIngredientIdAdjustments(ingredientId, { request_id: requestId ?? newRequestId(), ...command }));
        }),
    }),
    [run],
  );
}
