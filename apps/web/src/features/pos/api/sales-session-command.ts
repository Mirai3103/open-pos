import type { QueryClient } from "@tanstack/react-query";
import { getGetPreparationQueueQueryKey } from "@/api/generated/endpoints/preparation/preparation";
import {
  deleteSalesServiceSessionsIdDraftItemsItemId,
  getGetSalesCompletedSalesQueryKey,
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
  patchSalesServiceSessionsIdDraftItemsItemIdModifiers,
  patchSalesServiceSessionsIdDraftItemsItemIdPreparationNote,
  patchSalesServiceSessionsIdDraftItemsItemIdQuantity,
  patchSalesServiceSessionsIdDraftItemsItemIdSize,
  postSalesServiceSessionsIdDraftItems,
} from "@/api/generated/endpoints/sales/sales";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import type {
  CatalogSellableItemResponse,
  SalesAddDraftItemCommand,
  SalesCloseServiceSessionCommand,
  SalesCompletedSaleResponse,
  SalesDraftItemResponse,
  SalesRemoveDraftItemCommand,
  SalesServiceSessionResponse,
  SalesSetDraftItemModifiersCommand,
  SalesSetDraftItemNoteCommand,
  SalesSetDraftItemQuantityCommand,
  SalesSetDraftItemSizeCommand,
} from "@/api/generated/models";
import {
  createRetryableRequestId,
  runCommand,
  type CommandFeedback,
  type CommandResult,
  type RetryableRequestId,
} from "@/lib/command";
import { type ApiEnvelope, isConflictError, unwrap } from "@/lib/unwrap";
import { diffDraftItemEdits, matchesDraftItemConfig } from "../lib/selection";

export type SessionRelatedCache =
  | "sessionList"
  | "tablesOverview"
  | "preparationQueue"
  | "completedSales";

export interface SessionProjectionInvalidator {
  invalidateQueries(filters: { queryKey: readonly unknown[] }): Promise<unknown>;
}

export type SessionProjectionClient = SessionProjectionInvalidator &
  Pick<QueryClient, "setQueryData">;

export interface SessionProjectionWrite {
  /** Target Session; defaults to the returned projection's id. */
  sessionId?: string | null;
  /** Raw API response envelope carrying the Service Session projection. */
  response: unknown;
}

export interface SessionProjectionEffect {
  write?: SessionProjectionWrite;
  /** Other Session detail queries to mark stale (e.g. an absorbed merge source). */
  invalidateSessionIds?: readonly string[];
  /** Related queries to mark stale after the command. */
  invalidate?: readonly SessionRelatedCache[];
}

const RELATED_QUERY_KEYS: Record<SessionRelatedCache, () => readonly unknown[]> = {
  sessionList: getGetSalesServiceSessionsQueryKey,
  tablesOverview: getGetTablesOverviewQueryKey,
  preparationQueue: () => getGetPreparationQueueQueryKey(),
  completedSales: getGetSalesCompletedSalesQueryKey,
};

/**
 * Reconciles one Sales Session command result with the React Query cache:
 * stores the returned projection under its Session detail key and invalidates
 * the related reads the command may have changed. ADR-053: the cache remains
 * the only home of authoritative Session state.
 */
export function applySessionProjection(
  client: SessionProjectionClient,
  effect: SessionProjectionEffect & { write: SessionProjectionWrite },
): SalesServiceSessionResponse;
export function applySessionProjection(
  client: SessionProjectionInvalidator,
  effect: SessionProjectionEffect,
): SalesServiceSessionResponse | null;
export function applySessionProjection(
  client: SessionProjectionInvalidator & Partial<Pick<QueryClient, "setQueryData">>,
  effect: SessionProjectionEffect,
): SalesServiceSessionResponse | null {
  let projection: SalesServiceSessionResponse | null = null;

  if (effect.write) {
    projection = unwrap<SalesServiceSessionResponse>(
      effect.write.response as ApiEnvelope<SalesServiceSessionResponse>,
    );
    const sessionId = effect.write.sessionId ?? projection.id ?? null;
    if (sessionId) {
      (client as SessionProjectionClient).setQueryData(
        getGetSalesServiceSessionsIdQueryKey(sessionId),
        effect.write.response,
      );
    }
  }

  for (const cache of effect.invalidate ?? []) {
    void client.invalidateQueries({ queryKey: RELATED_QUERY_KEYS[cache]() });
  }
  for (const sessionId of new Set(effect.invalidateSessionIds ?? [])) {
    if (sessionId) {
      void client.invalidateQueries({
        queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
      });
    }
  }

  return projection;
}

export interface ServiceSessionClosureDeps {
  client: SessionProjectionInvalidator;
  /** Sends the close command and resolves with its raw API envelope. */
  send: (
    sessionId: string,
    command: SalesCloseServiceSessionCommand,
  ) => Promise<unknown>;
  feedback?: CommandFeedback;
  requestIds?: RetryableRequestId;
}

export type ServiceSessionClosure = (
  sessionId: string,
) => Promise<CommandResult<SalesCompletedSaleResponse>>;

/**
 * The one Service Session closure used by POS and Pending Orders. Retains the
 * request id across retries of the same Session, resets it after success, and
 * invalidates the closed Session detail, Session list, and Completed Sale
 * history list on success.
 */
export function createServiceSessionClosure(
  deps: ServiceSessionClosureDeps,
): ServiceSessionClosure {
  const requestIds = deps.requestIds ?? createRetryableRequestId();

  return async (sessionId) => {
    const result = await runCommand(
      async () => {
        const response = await deps.send(sessionId, {
          request_id: requestIds.idFor(sessionId),
        });
        const sale = unwrap<SalesCompletedSaleResponse>(
          response as ApiEnvelope<SalesCompletedSaleResponse>,
        );
        applySessionProjection(deps.client, {
          invalidateSessionIds: [sessionId],
          invalidate: ["sessionList", "completedSales"],
        });
        return sale;
      },
      { feedback: deps.feedback },
    );
    if (result.ok) requestIds.reset();
    return result;
  };
}

export interface DraftItemConfig {
  sizeId?: string;
  selectedOptionIds: string[];
  preparationNote: string;
  quantity: number;
}

export interface DroppedSelection {
  /** The line's Size is not offered, so the picker opens with none chosen. */
  size: boolean;
  /** Stored names of dropped choices that are no longer sold for this item. */
  gone: string[];
  /** Stored names of dropped choices that are only out of stock. */
  temporary: string[];
}

export interface DraftLineEdit {
  /** What the line holds now; edits are diffed against it. */
  stored: DraftItemConfig;
  /** What the picker opens with: the stored choices the menu still offers. */
  prefill: DraftItemConfig;
  dropped: DroppedSelection;
}

export interface DraftCommandAdapter {
  addItem(sessionId: string, command: SalesAddDraftItemCommand): Promise<unknown>;
  setQuantity(
    sessionId: string,
    itemId: string,
    command: SalesSetDraftItemQuantityCommand,
  ): Promise<unknown>;
  setSize(
    sessionId: string,
    itemId: string,
    command: SalesSetDraftItemSizeCommand,
  ): Promise<unknown>;
  setModifiers(
    sessionId: string,
    itemId: string,
    command: SalesSetDraftItemModifiersCommand,
  ): Promise<unknown>;
  setNote(
    sessionId: string,
    itemId: string,
    command: SalesSetDraftItemNoteCommand,
  ): Promise<unknown>;
  removeItem(
    sessionId: string,
    itemId: string,
    command: SalesRemoveDraftItemCommand,
  ): Promise<unknown>;
}

export interface DraftSessionOrchestration {
  ensureSessionId: () => Promise<string>;
  ensureDraft: (sessionId: string) => Promise<void>;
  followIfMerged: (sessionId: string) => Promise<string | null>;
}

export interface DraftEditorControllerDeps {
  client: SessionProjectionClient;
  commands?: DraftCommandAdapter;
  mint?: () => string;
}

export interface DraftEditorController {
  /** Prepares a stored line for the picker, naming choices the menu no longer offers. */
  openLine(item: CatalogSellableItemResponse, line: SalesDraftItemResponse): DraftLineEdit;
  /** Without config: one-tap add using menu defaults. With config: explicit selection. */
  addItem(
    menuItemId: string,
    session: DraftSessionOrchestration,
    config?: DraftItemConfig,
  ): Promise<SalesServiceSessionResponse>;
  /** Applies only changed attributes in the order quantity, modifiers, note, size last. */
  editItem(
    sessionId: string,
    draftItemId: string,
    stored: DraftItemConfig,
    config: DraftItemConfig,
  ): Promise<void>;
  changeQuantity(
    sessionId: string,
    itemId: string,
    quantity: number,
  ): Promise<SalesServiceSessionResponse>;
  removeItem(sessionId: string, itemId: string): Promise<SalesServiceSessionResponse>;
}

const generatedDraftCommands: DraftCommandAdapter = {
  addItem: (sessionId, command) => postSalesServiceSessionsIdDraftItems(sessionId, command),
  setQuantity: (sessionId, itemId, command) =>
    patchSalesServiceSessionsIdDraftItemsItemIdQuantity(sessionId, itemId, command),
  setSize: (sessionId, itemId, command) =>
    patchSalesServiceSessionsIdDraftItemsItemIdSize(sessionId, itemId, command),
  setModifiers: (sessionId, itemId, command) =>
    patchSalesServiceSessionsIdDraftItemsItemIdModifiers(sessionId, itemId, command),
  setNote: (sessionId, itemId, command) =>
    patchSalesServiceSessionsIdDraftItemsItemIdPreparationNote(sessionId, itemId, command),
  removeItem: (sessionId, itemId, command) =>
    deleteSalesServiceSessionsIdDraftItemsItemId(sessionId, itemId, command, {
      request_id: command.request_id,
    }),
};

interface DraftRequestIds {
  add: RetryableRequestId;
  quantity: RetryableRequestId;
  size: RetryableRequestId;
  modifiers: RetryableRequestId;
  note: RetryableRequestId;
  remove: RetryableRequestId;
}

type DraftCommandKind = keyof DraftRequestIds;

function createDraftRequestIds(mint?: () => string): DraftRequestIds {
  return {
    add: createRetryableRequestId(mint),
    quantity: createRetryableRequestId(mint),
    size: createRetryableRequestId(mint),
    modifiers: createRetryableRequestId(mint),
    note: createRetryableRequestId(mint),
    remove: createRetryableRequestId(mint),
  };
}

function openDraftLine(
  item: CatalogSellableItemResponse,
  line: SalesDraftItemResponse,
): DraftLineEdit {
  const options = line.selected_modifier_options ?? [];
  const stored: DraftItemConfig = {
    sizeId: line.size_id,
    selectedOptionIds: options.map((o) => o.id).filter(Boolean) as string[],
    preparationNote: line.preparation_note ?? "",
    quantity: line.quantity ?? 1,
  };

  const dropped: DroppedSelection = { size: false, gone: [], temporary: [] };
  const drop = (name: string | undefined, temporary: boolean | undefined) =>
    (temporary ? dropped.temporary : dropped.gone).push(name ?? "");

  if (line.size_id && !item.sizes?.some((s) => s.id === line.size_id)) {
    dropped.size = true;
    drop(line.size_name, line.size_temporarily_unavailable);
  }

  const offered = new Set(
    (item.modifier_groups ?? []).flatMap((g) => (g.options ?? []).map((o) => o.id)),
  );
  for (const option of options) {
    if (option.id && !offered.has(option.id)) drop(option.name, option.temporarily_unavailable);
  }

  const prefill: DraftItemConfig = {
    ...stored,
    sizeId: dropped.size ? undefined : stored.sizeId,
    selectedOptionIds: stored.selectedOptionIds.filter((id) => offered.has(id)),
  };

  return { stored, prefill, dropped };
}

interface DraftEditActions {
  updateQuantity: (quantity: number) => Promise<unknown>;
  updateModifiers: (optionIds: string[]) => Promise<unknown>;
  updateNote: (note: string) => Promise<unknown>;
  /** undefined clears the Size. */
  updateSize: (sizeId: string | undefined) => Promise<unknown>;
}

async function applyDraftEdits(
  actions: DraftEditActions,
  stored: DraftItemConfig,
  config: DraftItemConfig,
): Promise<void> {
  const diff = diffDraftItemEdits(stored, config);

  if (diff.quantityChanged) {
    await actions.updateQuantity(config.quantity);
  }
  if (diff.modifiersChanged) {
    await actions.updateModifiers(config.selectedOptionIds);
  }
  if (diff.noteChanged) {
    await actions.updateNote(config.preparationNote);
  }
  // Size goes last to avoid the backend merge-deletion race. A stored Size with
  // none chosen means the item is no longer sold by Size, so it is cleared.
  if (diff.sizeChanged || (stored.sizeId && !config.sizeId)) {
    await actions.updateSize(config.sizeId);
  }
}

async function runWithSurvivorRetry<T>(
  sessionId: string,
  run: (sessionId: string) => Promise<T>,
  followIfMerged: (sessionId: string) => Promise<string | null>,
): Promise<{ sessionId: string; value: T }> {
  try {
    return { sessionId, value: await run(sessionId) };
  } catch (error) {
    if (!isConflictError(error)) throw error;
    const survivor = await followIfMerged(sessionId);
    if (!survivor) throw error;
    return { sessionId: survivor, value: await run(survivor) };
  }
}

/**
 * Owns Order Draft command intents: retry-stable request ids, merge-survivor
 * retry for adds, post-add quantity patching, edit diffing, and projection
 * cache reconciliation. React hooks hold only picker/UI state around it.
 */
export function createDraftEditorController(
  deps: DraftEditorControllerDeps,
): DraftEditorController {
  const commands = deps.commands ?? generatedDraftCommands;
  const requestIds = createDraftRequestIds(deps.mint);

  const store = async (
    sessionId: string,
    send: () => Promise<unknown>,
  ): Promise<SalesServiceSessionResponse> => {
    try {
      const response = await send();
      return applySessionProjection(deps.client, { write: { sessionId, response } });
    } catch (error) {
      if (isConflictError(error)) {
        applySessionProjection(deps.client, {
          invalidateSessionIds: [sessionId],
          invalidate: ["sessionList"],
        });
      }
      throw error;
    }
  };

  const sendAdd = (sessionId: string, command: SalesAddDraftItemCommand) =>
    store(sessionId, () =>
      commands.addItem(sessionId, {
        ...command,
        request_id: requestIds.add.idFor({ sessionId, command }),
      }),
    );

  const sendQuantity = (sessionId: string, itemId: string, quantity: number) =>
    store(sessionId, () =>
      commands.setQuantity(sessionId, itemId, {
        quantity,
        request_id: requestIds.quantity.idFor({ sessionId, itemId, quantity }),
      }),
    );

  const sendSize = (sessionId: string, itemId: string, sizeId: string | undefined) =>
    store(sessionId, () =>
      commands.setSize(sessionId, itemId, {
        size_id: sizeId,
        request_id: requestIds.size.idFor({ sessionId, itemId, sizeId }),
      }),
    );

  const sendModifiers = (sessionId: string, itemId: string, optionIds: string[]) =>
    store(sessionId, () =>
      commands.setModifiers(sessionId, itemId, {
        modifier_option_ids: optionIds,
        request_id: requestIds.modifiers.idFor({ sessionId, itemId, optionIds }),
      }),
    );

  const sendNote = (sessionId: string, itemId: string, note: string) =>
    store(sessionId, () =>
      commands.setNote(sessionId, itemId, {
        preparation_note: note,
        request_id: requestIds.note.idFor({ sessionId, itemId, note }),
      }),
    );

  const sendRemove = (sessionId: string, itemId: string) =>
    store(sessionId, () =>
      commands.removeItem(sessionId, itemId, {
        request_id: requestIds.remove.idFor({ sessionId, itemId }),
      }),
    );

  return {
    openLine: openDraftLine,

    async addItem(menuItemId, session, config) {
      const firstSessionId = await session.ensureSessionId();
      const command: SalesAddDraftItemCommand = config
        ? {
            menu_item_id: menuItemId,
            size_id: config.sizeId,
            modifier_option_ids: config.selectedOptionIds,
            preparation_note: config.preparationNote || undefined,
          }
        : { menu_item_id: menuItemId };

      const added = await runWithSurvivorRetry(
        firstSessionId,
        async (sessionId) => {
          await session.ensureDraft(sessionId);
          return await sendAdd(sessionId, command);
        },
        session.followIfMerged,
      );

      let projection = added.value;
      let patchedQuantity = false;
      if (config && config.quantity > 1 && projection.draft?.items?.length) {
        const items = projection.draft.items;
        const matching = items
          .slice()
          .reverse()
          .find((item) => matchesDraftItemConfig(item, menuItemId, config));
        const target = matching ?? items[items.length - 1];
        if (target?.id) {
          const previousQuantity = matching ? Math.max(0, (target.quantity ?? 1) - 1) : 0;
          projection = await sendQuantity(
            added.sessionId,
            target.id,
            previousQuantity + config.quantity,
          );
          patchedQuantity = true;
        }
      }

      requestIds.add.reset();
      if (patchedQuantity) requestIds.quantity.reset();
      return projection;
    },

    async editItem(sessionId, draftItemId, stored, config) {
      const used = new Set<DraftCommandKind>();
      await applyDraftEdits(
        {
          updateQuantity: async (quantity) => {
            used.add("quantity");
            await sendQuantity(sessionId, draftItemId, quantity);
          },
          updateModifiers: async (optionIds) => {
            used.add("modifiers");
            await sendModifiers(sessionId, draftItemId, optionIds);
          },
          updateNote: async (note) => {
            used.add("note");
            await sendNote(sessionId, draftItemId, note);
          },
          updateSize: async (sizeId) => {
            used.add("size");
            await sendSize(sessionId, draftItemId, sizeId);
          },
        },
        stored,
        config,
      );
      for (const kind of used) requestIds[kind].reset();
    },

    async changeQuantity(sessionId, itemId, quantity) {
      const projection = await sendQuantity(sessionId, itemId, quantity);
      requestIds.quantity.reset();
      return projection;
    },

    async removeItem(sessionId, itemId) {
      const projection = await sendRemove(sessionId, itemId);
      requestIds.remove.reset();
      return projection;
    },
  };
}
