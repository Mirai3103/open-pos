# Web Transport Error & Staff Access Session Recovery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put all web HTTP error recovery (401, deduped 403 session probe, health probe, 1600 ms FEATURE_DISABLED refresh) and cache staleness invalidation behind one recovery module wired at axios and `createAppQueryClient`, deleting the shallow predicate modules and manual call-site recovery.

**Architecture:** `lib/recovery.ts` creates a recovery object from an injected `probeSession` adapter and fakeable `schedule`. `api-client.ts` forwards every normalized transport failure to the registered handler; the handler updates `useSessionStore` / health probe / delayed features invalidation. `createAppQueryClient` wires `MutationCache.onError` to the recovery's 409 Session/menu invalidation. `app-recovery.ts` is the production adapter using `fetchSessionState`.

**Tech Stack:** TypeScript, axios, TanStack Query v5, zustand, `bun test`.

**Spec:** `docs/superpowers/specs/2026-12-30-web-error-session-recovery-design.md`

## Global Constraints

- `apps/web` only; no server/android/guest changes, no new dependencies, no generated file edits.
- ADR-053: no domain state in stores; recovery only invalidates React Query keys.
- 1600 ms `FEATURE_DISABLED` notice window preserved.
- `/auth/*` paths exclude the 403 session probe; 401 clear still applies.
- 409 Service Session invalidation stays in `MutationCache`; `meta.sessionId` covers mutations whose variables lack the Session id.
- Delete obsolete files/symbols completely; no shims, aliases, or re-exports.

## Review Focus

1. Concurrent `403`s share one in-flight `/auth/session` probe; a later failure probes again.
2. A locked-session `403` from an imperative module (no `useMutation`) still locks the terminal.
3. `403 FEATURE_DISABLED` never probes the session and invalidates `/features` exactly once after 1600 ms; KDS/Inventory screens do not close early.
4. Auth endpoint `403` (session/unlock/sign-in) never recurses into the probe.
5. Check-scoped 409s (payments, check discount) and prep-cancel 409 invalidate the right Session query; menu-stale 409 still refreshes the sellable menu.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/lib/recovery.ts` | Create | Predicates, `createRecovery`, `createAppQueryClient` |
| `apps/web/src/lib/app-recovery.ts` | Create | Production probe/timer adapter + transport hook registration |
| `apps/web/src/lib/api-client.ts` | Modify | Forward normalized failures to registered handler; drop old 401/health logic |
| `apps/web/src/lib/query-client.ts` | Modify | `queryClient = createAppQueryClient(appRecovery)` |
| `apps/web/src/lib/command.ts` | Modify | Drop `onFeatureDisabled`/`schedule`/`Schedule`; import predicate from recovery |
| `apps/web/src/lib/{feature-disabled,menu-staleness,session-staleness}.ts` | Delete | Folded into recovery |
| `apps/web/src/lib/recovery.test.ts` | Create | Interface + migrated predicate tests |
| `apps/web/src/lib/api-client.test.ts` | Modify | Handler hook/cancel tests; remove probe block |
| Feature call sites/tests listed in spec §6.3 | Modify | Remove manual recovery/invalidators and pass `meta.sessionId` |
| Deleted `menu-staleness.test.ts`, `session-staleness.test.ts` | Delete | Coverage moves to recovery.test.ts |

---

### Task 1: Recovery module, transport hook, QueryClient factory

**Files:**
- Create: `apps/web/src/lib/recovery.ts`, `apps/web/src/lib/app-recovery.ts`, `apps/web/src/lib/recovery.test.ts`
- Modify: `apps/web/src/lib/api-client.ts`, `apps/web/src/lib/query-client.ts`, `apps/web/src/lib/api-client.test.ts`
- Delete: `apps/web/src/lib/menu-staleness.ts`, `apps/web/src/lib/session-staleness.ts`, `apps/web/src/lib/menu-staleness.test.ts`, `apps/web/src/lib/session-staleness.test.ts`

**Interfaces:**
- Produces `FEATURE_DISABLED_NOTICE_MS`, `MENU_STALE_CODES`, `isFeatureDisabledError`, `isMenuStaleError`, `staleSessionId`, `createRecovery`, `createAppQueryClient`, `Recovery`, `RecoveryDeps`.
- Produces `setTransportFailureHandler(handler)` in `api-client.ts` returning a restore function.
- `app-recovery.ts` exports `appRecovery`.

- [ ] **Step 1: Write failing recovery interface tests**

Create `recovery.test.ts` with real `createAppQueryClient(createRecovery(...))`, real `useSessionStore`, a fake `schedule`, and a probe mock:
- `401` clears the store.
- Two concurrent `403`s call `probeSession` once; resolving `{state:"locked"}` locks the store while keeping the token.
- `403` with probe `{state:"signed_out"}` clears; `{state:"authenticated"}` keeps state; rejected probe keeps state.
- `403` on `/auth/session` and `/auth/unlock` does not probe.
- `403 FEATURE_DISABLED` does not probe; captures one scheduled task at `FEATURE_DISABLED_NOTICE_MS`; features query is not invalidated before running it and is invalidated after.
- Seed sellable menu query + run a mutation through the real QueryClient `MutationCache` failing `409 MENU_ITEM_UNAVAILABLE`: menu query becomes invalidated.
- Seed Session detail `s-4` + list; run a Session-scoped mutation (`mutationKey: ["postSalesServiceSessionsIdDraftItems"]`, variables `{id:"s-4", data:{}}`) failing `409`: detail + list invalidated. Run a check-scoped mutation (`meta: {sessionId:"s-4"}`, variables `{checkId:"c-1", data:{}}`) failing `409`: detail invalidated. Non-409/other mutations do nothing.
- Health probe (`0`, `502`, `503`) calls `probeHealth`.
- Migrate `MENU_STALE_CODES` 15-code test, `isMenuStaleError`, `isFeatureDisabledError`, and `staleSessionId` cases (including meta sessionId).

- [ ] **Step 2: Run the new test file and confirm RED**

Run: `bun test apps/web/src/lib/recovery.test.ts`
Expected: FAIL — module `./recovery` not found.

- [ ] **Step 3: Implement `recovery.ts` and `app-recovery.ts`; update `api-client.ts` and `query-client.ts`**

Implement the interfaces from spec §5–§6.1–§6.2. In `api-client.ts` remove the 401/connection-store logic and call the registered handler inside try/catch before rejecting `ApiError`; `setTransportFailureHandler` returns a restore closure. In `query-client.ts` export only `queryClient = createAppQueryClient(appRecovery)`. Delete the old menu/session staleness files.

- [ ] **Step 4: Update `api-client.test.ts` and run targeted tests**

Replace the connection-probe block with:
- Handler receives `{ error: ApiError, url }` after normalization and its promise is awaited.
- Canceled request does not call the handler.
- Handler throwing does not mask the `ApiError`.

Run: `bun test apps/web/src/lib/recovery.test.ts apps/web/src/lib/api-client.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/lib/recovery.ts apps/web/src/lib/recovery.test.ts apps/web/src/lib/app-recovery.ts apps/web/src/lib/api-client.ts apps/web/src/lib/api-client.test.ts apps/web/src/lib/query-client.ts
git add -u apps/web/src/lib/menu-staleness.ts apps/web/src/lib/session-staleness.ts apps/web/src/lib/menu-staleness.test.ts apps/web/src/lib/session-staleness.test.ts
git commit -m "refactor(web): add transport and query recovery seam"
```

---

### Task 2: One FEATURE_DISABLED delayed invalidator

**Files:**
- Modify: `apps/web/src/lib/command.ts`, `apps/web/src/lib/command.test.ts`, `apps/web/src/features/inventory/api/use-inventory.ts`, `apps/web/src/features/inventory/api/use-inventory.test.ts`, `apps/web/src/features/kds/api/use-preparation-actions.ts`, `apps/web/src/features/kds/api/use-preparation-actions.test.ts`, `apps/web/src/features/kds/api/use-preparation-queue.ts`, `apps/web/src/features/store-features/lib/store-features.ts`, `apps/web/src/features/store-features/lib/store-features.test.ts`
- Delete: `apps/web/src/lib/feature-disabled.ts`

**Interfaces:**
- Consumes `isFeatureDisabledError` from `@/lib/recovery`.
- `RunCommandOptions` drops `onFeatureDisabled` and `schedule`; `Schedule` is removed.
- `runInventoryCommand(client: QueryClient, send: () => Promise<T>)` drops `schedule`.

- [ ] **Step 1: Update tests to the new contract (RED)**

- `command.test.ts`: replace the schedule/onFeatureDisabled test with "skips invalidate on FEATURE_DISABLED".
- `use-inventory.test.ts`: remove `FEATURE_DISABLED_NOTICE_MS`/schedule; first test asserts FEATURE_DISABLED returns at once without refetching inventory reads; second asserts other outcomes refetch reads.
- `use-preparation-actions.test.ts`: FEATURE_DISABLED assertion expects no features/queue invalidation and a rethrow.
- `store-features.test.ts`: import `isFeatureDisabledError` from `@/lib/recovery`.

Run the four test files and confirm failures against current code.

- [ ] **Step 2: Implement removals**

Update `command.ts` to pass `refresh = false` on `isFeatureDisabledError(error)` and drop timer/schedule options. Remove inventory's `onFeatureDisabled`/`schedule`/unused key import. Remove KDS 0 ms feature invalidations (both files), keeping queue retry skip. Remove `isFeatureDisabledError` re-export from `store-features.ts`; delete `feature-disabled.ts`.

- [ ] **Step 3: Run affected tests and confirm GREEN**

Run: `bun test apps/web/src/lib/command.test.ts apps/web/src/features/inventory/api/use-inventory.test.ts apps/web/src/features/kds/api/use-preparation-actions.test.ts apps/web/src/features/kds/api/use-preparation-queue.test.ts apps/web/src/features/store-features/lib/store-features.test.ts`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/lib/command.ts apps/web/src/lib/command.test.ts apps/web/src/features/inventory/api/use-inventory.ts apps/web/src/features/inventory/api/use-inventory.test.ts apps/web/src/features/kds/api/use-preparation-actions.ts apps/web/src/features/kds/api/use-preparation-actions.test.ts apps/web/src/features/kds/api/use-preparation-queue.ts apps/web/src/features/store-features/lib/store-features.ts apps/web/src/features/store-features/lib/store-features.test.ts
git rm apps/web/src/lib/feature-disabled.ts
git commit -m "refactor(web): keep one delayed FEATURE_DISABLED invalidator"
```

---

### Task 3: Remove manual resolveForbidden/409 call-site recovery

**Files:**
- Modify:
  - `apps/web/src/features/realtime/hooks/use-change-signals.ts`
  - `apps/web/src/features/reports/api/use-reports.ts`
  - `apps/web/src/features/inventory-reports/api/use-inventory-reports.ts`
  - `apps/web/src/features/reports/components/print-handover-button.tsx`
  - `apps/web/src/features/pos/api/use-session-actions.ts`
  - `apps/web/src/features/pos/api/use-checkout.ts`
  - `apps/web/src/features/pos/api/use-dine-in.ts`
  - `apps/web/src/features/pos/api/use-close-session.ts`
  - `apps/web/src/features/pos/components/pos-view.tsx`
  - `apps/web/src/features/pos/api/use-manual-discount.ts`
  - `apps/web/src/features/pos/api/use-pos-session.ts` (comment only)

- [ ] **Step 1: Remove resolveForbidden call sites**

- `use-change-signals.ts`: drop import; `isSessionUnusable()` returns `useSessionStore.getState().state !== "authenticated"` (transport awaited the probe).
- `use-reports.ts`, `use-inventory-reports.ts`, `print-handover-button.tsx`: drop import and `void resolveForbidden(error)` calls.

- [ ] **Step 2: Remove manual 409 refetches and pass meta**

- `use-session-actions.ts`: delete `refetchOnConflict` wrapper and `isConflictError` import; pass `{ mutation: { meta: { sessionId } } }` to `usePostPreparationUnitsCancel`.
- `use-checkout.ts`: delete the conflict refetch in `runSubmit`; pass `meta: { sessionId }` to `usePostSalesChecksCheckIdPaymentsCash` and `...ManualQr`; drop `isConflictError` import.
- `use-dine-in.ts`: delete both conflict refetch lines and `isConflictError` import; keep the `NOTHING_TO_SUBMIT` refetch.
- `use-close-session.ts`: delete the conflict refetch block and `isConflictError` import.
- `pos-view.tsx`: delete both conflict refetch lines and `isConflictError` import.
- `use-manual-discount.ts`: pass `meta: { sessionId }` to check discount hooks; delete `refetchSession` helper/returned property; update `use-pos-session.ts` comment to `lib/recovery`.

- [ ] **Step 3: Verify no stale references and run affected tests**

Run `rg -n "resolveForbidden|isConflictError|feature-disabled|menu-staleness|session-staleness|onFeatureDisabled" apps/web/src` and inspect only unrelated allowed handlers remain.
Run the affected feature tests: `bun test apps/web/src/features/realtime apps/web/src/features/reports apps/web/src/features/inventory-reports apps/web/src/features/pos/api apps/web/src/features/pos/components/pos-view.test.tsx`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/features/realtime/hooks/use-change-signals.ts apps/web/src/features/reports/api/use-reports.ts apps/web/src/features/inventory-reports/api/use-inventory-reports.ts apps/web/src/features/reports/components/print-handover-button.tsx apps/web/src/features/pos/api/use-session-actions.ts apps/web/src/features/pos/api/use-checkout.ts apps/web/src/features/pos/api/use-dine-in.ts apps/web/src/features/pos/api/use-close-session.ts apps/web/src/features/pos/components/pos-view.tsx apps/web/src/features/pos/api/use-manual-discount.ts apps/web/src/features/pos/api/use-pos-session.ts
git commit -m "refactor(web): drop manual recovery and 409 session refetches"
```

---

### Task 4: Full verification and issue checklist

- [ ] **Step 1: Run web lint, full tests, build**

Run:
```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```
Expected: all pass (0 lint errors, all tests pass, build exit 0).

- [ ] **Step 2: Verify #95 Done-when checklist**

- Every HTTP call enforces deduped 403 locked-session recovery (transport test + imperative modules rely on axios).
- One FEATURE_DISABLED delayed invalidator exists; KDS 0 ms and runCommand timer removed.
- Four manual `resolveForbidden` sites and three shallow modules deleted.
- Interface tests cover 401, 403, FEATURE_DISABLED, stale menu, 409 conflict with real QueryClient/store/injected probe/fake clock.
- `git status` clean after commits.
