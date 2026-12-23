# Design Specification: Realtime Change Signals (long polling)

- **Date:** 2026-12-23
- **Status:** Draft, pending user review
- **Scope:** `apps/server` (new `internal/platform/changes`, `platform/command`, `guestorder`, wiring), `apps/web`
- **Proposed ADR:** ADR-079 in `spec/decisions.md`, superseding ADR-035 (queue freshness uses polling)

## 1. Intent

A change made on one terminal should show on the others almost at once, instead of after a 5-15 s poll or, for the current Shift and an idle open order, not at all.

**Goals**
1. KDS, open orders, the guest QR inbox, the table map and the current Shift refresh within about 1 s of a commit on a healthy LAN.
2. Browsers, tablets and the Windows desktop app use the same mechanism.
3. A missed signal, dropped connection or server restart heals itself.

**Non-goals:** the guest phone app (keeps its 6 s poll), menu and availability, store features, inventory, history, staff; more than one server process; carrying business data in signals; new Go or npm dependencies.

**Anti-goals:** a signal failure must never fail or delay a sale. A slow tablet must never hold up another client.

## 2. Approaches

| Approach | Trade-off |
|---|---|
| **A. Long polling, hand-written hub (chosen)** | One mechanism for every client. Costs one light request per 10 s per idle terminal. |
| B. SSE, desktop keeps polling | The desktop app stays 5-15 s behind: Wails v3.1.0 buffers whole responses on Windows, so a stream never reaches the page. |
| C. SSE plus a Go bridge in the desktop app | Fast everywhere, but adds a second client and token hand-over to the desktop shell. |

WebSocket was rejected because traffic is one-way. Third-party SSE and event-bus libraries were rejected because the hub needs only a few lines. `pg_notify` is unnecessary while there is one server process.

## 3. Server

### 3.1 Hub (`internal/platform/changes`)

The hub holds a random `bootID`, a global increasing `seq`, the last `seq` of each topic, and one broadcast channel that `Publish` closes and replaces under a mutex.

- `Publish(topics...)` never blocks and does no I/O. A nil hub does nothing.
- `Wait(ctx, cursor, hold)` returns at once if any topic moved past the cursor. Otherwise it waits for a publish, `hold`, `ctx` or `Close`. State check and channel capture happen under one lock, so no publish can fall between them.
- `Close()` releases every waiter.

There are no per-client queues, so a slow client has nothing to block. Bursts merge naturally because a cursor covers any number of publishes.

### 3.2 Topics

| Published by | Topics |
|---|---|
| Sales runner | `sales`, `preparation` |
| Preparation runner | `preparation`, `sales` |
| Shift runner | `shift` |
| Tables runner | `tables` |
| Guest order runner (confirm, reject, acknowledge bill, rotate QR) | `guest_orders`, `sales`, `preparation` |
| Guest submits an order or requests the bill | `guest_orders` |

Topics are per runner, not per operation. Some refetches are unnecessary; that is accepted for simplicity.

### 3.3 Publish points

- `command.Runner` gains `SetChanges(hub, topics...)`. `ExecuteMutation` publishes only after its final `tx.Commit()` succeeds. Replays, denials and failures publish nothing.
- `SubmitGuestOrder` and `RequestGuestBill` own their transactions, so they publish after their own commits.
- The existing `hooks.Bus` is not used: its subscribers run inside the transaction, before the data is visible.

### 3.4 Endpoint

`GET /api/v1/changes?since=<cursor>`, for any signed-in staff member (`RequireAuth()`), using the usual response envelope:

```json
{ "cursor": "9f2c.42", "topics": ["sales", "preparation"], "reset": false }
```

- The cursor is opaque: `<bootID>.<seq>`.
- A missing, malformed, other-boot or future cursor returns at once with the current cursor, no topics and `reset: true`.
- When the hold expires it returns `200` with no topics.
- Hold is 10 s, reduced to stay at least 5 s below `HTTP_WRITE_TIMEOUT` (default 15 s), with a 1 s floor.
- It sends `Cache-Control: no-store`, and successful calls are left out of the request log.
- No database transaction or connection is held while waiting.
- Waiting does not count as human activity, so inactivity locking is unchanged.
- Shutdown calls `hub.Close()` before `e.Shutdown`, so waiters do not use up the 10 s grace period.

## 4. Web client

One hook, `useChangeSignals()`, is mounted in the authenticated layout (`routes/_app.tsx`) and runs one loop per tab.

1. Run only while the session is `authenticated` and the tab is visible. Existing polls also pause in hidden tabs.
2. Call `/changes` with the last cursor, invalidate the mapped queries, then ask again after 200 ms.
3. On `reset`, invalidate every query in the table below.
4. If a mutation is running in this tab, hold the invalidation until none is, so a refetch does not overwrite a fresh command result.
5. Abort on unmount, lock, sign-out, hidden tab or desktop server change. A deliberate abort must not trigger the connection health probe.

| Topic | Queries refreshed |
|---|---|
| `sales` | session list, session detail, table map, guest inbox |
| `preparation` | KDS queue, session list, session detail, table map |
| `guest_orders` | guest inbox, table map |
| `tables` | table map, session list, session detail, KDS queue, guest inbox |
| `shift` | current Shift |

Completed Sales are immutable and never refreshed; session detail keys must be matched without matching `/completed-sale`. Only queries on screen refetch immediately.

**Errors**

| Outcome | Behaviour |
|---|---|
| 401 | Existing interceptor signs out; the loop stops |
| 403 | Use the existing locked-or-forbidden check; the loop stops if locked |
| 404 (older server) | Mark unhealthy, retry every 60 s |
| Network, 5xx | Mark unhealthy, retry after 1, 2, 5, then 10 s |

**Fallback polling.** While signals are healthy, the KDS queue, session list, open session, guest inbox and table map poll every 30 s. When signals are unhealthy, today's intervals return immediately. An open session with nothing in preparation, and the current Shift, gain a 30 s poll in both cases. Menu and availability polling are unchanged. Signals start unhealthy and become healthy on the first successful response.

## 5. Testing

- **Hub:** wake-up, immediate return, timeout, cancel, close, bad and other-boot cursors, burst merging, many concurrent waiters under `-race`.
- **Command pipeline (integration):** publish after success; none on replay, denial or rollback; a woken client reads the committed row.
- **Guest writes (integration):** both publish `guest_orders`; an idempotent order replay does not.
- **Endpoint:** 401 when signed out, 403 when locked, envelope, hold calculation, prompt shutdown.
- **Web:** topic mapping, completed-sale exclusion, loop, backoff, reset, mutation hold, and interval switching.
- **Manual UAT:** two browsers and the real Windows desktop app. Submit an order, advance it on the KDS, close the Shift, then restart the server. The desktop check is required because its behaviour is known so far only from reading Wails source.

## 6. Left to the builder

File layout inside the packages, type names, and how the 30 s/fast interval choice is shared between hooks. Run the repository's code generation after adding the endpoint. Update comments that say "there is no push channel" and the realtime row in `docs/backlog/backend-alignment.md`.
