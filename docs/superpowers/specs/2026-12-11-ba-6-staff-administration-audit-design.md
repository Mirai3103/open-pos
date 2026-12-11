# Design Specification: Staff administration on the command pipeline (`internal/staff`, BA-6)

**Status:** approved (2026-12-11); implemented; UAT passed (2026-12-11)
**Ticket:** [Backend alignment, BA-6](../../backlog/backend-alignment.md)
**Packages:** `internal/staff` (new slice), `internal/auth` (loses the staff commands),
`cmd/api`, `web/src/features/staff` (regenerated types only)

---

## 1. Purpose

The five staff commands (create, update, enable/disable, replace roles, reset PIN) are
the most sensitive writes in the system: they decide who can sign in and with what
authority. Today none of them leaves an audit trail, and they break ADR-048 in three
more ways:

1. **No Audit Event.** A Manager can reset another person's PIN or disable their
   account and nothing records who did it.
2. **The Manager PIN is checked before the transaction**, and a wrong PIN leaves no
   evidence. Every other slice records a wrong PIN as a committed denial.
3. **The actor's authority comes from the HTTP middleware**, not from a reload
   inside the transaction. A Manager demoted or disabled between the middleware and
   the write still writes.
4. **The idempotency fingerprint contains the PINs.** `ExecuteWithIdempotency`
   hashes the whole request body, `manager_pin` and the new `pin` included, into
   `idempotency_keys.request_hash`. ADR-048 excludes PIN values from fingerprints.

Every other slice (catalog, tables, shift, sales, preparation, inventory, store) gets
all of this from the shared pipeline in `internal/platform/command`. The staff
commands never moved onto it because they live in `internal/auth`, and `command`
imports `auth`.

BA-6 moves staff administration into its own slice, `internal/staff`, on that
pipeline. The operator chose full ADR-048 conformance (option B) over adding only a
success audit, and a new slice (approach 1) over re-implementing the pipeline's steps
inside `auth`.

### Goals

1. `internal/staff` owns the five staff commands and the two staff reads, on a
   `command.Runner` with its own policy.
2. Every successful staff command that changes something writes exactly one Audit
   Event in its own transaction.
3. A wrong Manager PIN, a missing capability, and a stale or revoked session are
   committed `staff.authorization_denied` events.
4. The actor's session, enabled state, roles, and PIN are verified inside the
   transaction, before the idempotency replay.
5. No PIN, PIN hash, or derivative of either reaches an audit row, a fingerprint, a
   log line, or a stored result.
6. The HTTP contract stays the same: paths, request bodies, response bodies, status
   codes, and error codes. The web changes only where generated type names change.

### Non-goals

- **Auditing sign-in, sign-out, lock, unlock, and workspace changes.** They are
  `/auth/*`, not `/staff/*`, and they have no Manager actor. A separate decision if
  wanted.
- **Auditing `POST /auth/bootstrap`.** It creates the first Manager when no actor
  exists yet.
- **A screen that lists staff Audit Events.** Audit history is Phase 09.
- **Changing what the commands do.** Validation, the enabled-Manager invariant,
  session revocation, and response shapes stay as they are, except where §5 lists a
  deliberate change.

### Anti-goals

- **A second copy of the pipeline.** If `internal/staff` reimplements authority
  reload, denial commit, or idempotency instead of calling `command.ExecuteMutation`,
  BA-6 has failed even if the tests pass.
- **A PIN in any stored value.** One leak into `audit_events.details` or
  `idempotency_keys` defeats the point of auditing PIN resets.

---

## 2. Approaches considered

| # | Approach | Trade-off | Outcome |
| --- | --- | --- | --- |
| 1 | New slice `internal/staff` on `command.ExecuteMutation` | Large diff (files and tests move), but staff follows the same mechanism as the other slices and inherits future pipeline fixes | **Chosen** |
| 2 | Keep the commands in `auth`; add reload, PIN gate, denial commit, and audit to `ExecuteWithIdempotency` | Smaller diff, but a second implementation of the pipeline that drifts from the first | Rejected: the anti-goal |
| 3 | Invert the import so `auth` can call `command` | `command` uses `auth` for session state, timeouts, capability derivation, and Manager approval; inverting means restructuring `auth` for no gain over 1 | Rejected |

Approach 1 also matches ADR-048's own consequence: business slices call into `auth`
inside their own transaction; `auth` does not run business commands.

---

## 3. Package boundary

**Moves to `internal/staff`:**

- The handlers in `internal/auth/staff_create.go`, `staff_update.go`,
  `staff_set_enabled.go`, `staff_replace_roles.go`, `staff_reset_pin.go`,
  `staff_list.go`, `staff_me.go`.
- `ensureManagerRemains` (`manager_invariant.go`) and
  `EnabledManagerInvariantLockID`.
- The staff request and response DTOs in `internal/auth/dto.go`:
  `CreateStaffRequest`, `UpdateStaffRequest`, `SetStaffEnabledRequest`,
  `ReplaceStaffRolesRequest`, `ResetStaffPinRequest`, `StaffDetailResponse`, and any
  other type used only by those handlers.
- Their tests: `internal/auth/staff_test.go` and
  `internal/auth/staff_update_integration_test.go`.

**Stays in `internal/auth`:** sign-in, sessions, lock and unlock, workspace,
bootstrap, `Middleware`, `RoleManager` and the other role constants,
`DeriveCapabilities`, `HashPin`, `VerifyPin`, `VerifyManagerApproval`.

**Deleted from `internal/auth`:** `idempotency.go` and `idempotency_test.go`
(`ExecuteWithIdempotency`, `idempotencyPayload`, `ComputeRequestHash`,
`ComputeRequestHashWithTarget`, `idempotencyLockID`). Only the staff commands use
them today.

**Wiring:** `staff.NewSlices(db, queries)` and
`(*staff.Slices).RegisterRoutes(v1, authMiddleware)` in `cmd/api/main.go`, the same
shape as `store`. The `/staff` route group keeps `RequireAuth(auth.RoleManager)` as
its transport gate, and adds `RequireCapability("staff.administer")`. The pipeline
re-verifies both inside the transaction.

---

## 4. The pipeline for staff

### 4.1 Policy

```go
var policy = command.Policy{
    DenialEventType:      "staff.authorization_denied",
    LogScope:             "staff",
    Attribution:          command.AttributeActorIfConfirmed,
    OnDenialAuditFailure: command.ReturnAuditError,
    SecurityDenials:      []error{ErrInvalidManagerPIN},
    // Idempotency: nil → command.IdempotencyKeys, the idempotency_keys table the
    // staff commands already use.
}
```

`ReturnAuditError`, as in catalog and store: for the most sensitive commands, a lost
denial record surfaces as a server error instead of disappearing behind a 403.
Read denials are not audited (`AuditReadDenials: false`), as in catalog and store.

### 4.2 Every staff command

| Step | Source |
| --- | --- |
| Reload session, enabled state, roles, capabilities | pipeline (`reloadAuthority`) |
| Require `staff.administer` | `MutationSpec.Required` |
| Manager self-PIN gate | a `command.Gate`, the same rules as `preparation.verifyCurrentManagerPIN`: lock the actor's identity and roles rows, spend the bcrypt comparison first, then require enabled, `MANAGER`, the capability, and the PIN |
| Fingerprint, claim, replay | pipeline; the fingerprint is credential-free (§4.3) |
| Business body | moved handler body, returning an `AuditRecord` |
| Audit insert, complete, commit | pipeline |

The gate runs before the replay, so an exact replay with a PIN that has since changed,
or by a Manager who has since been demoted, is denied. That matches today, where the
PIN check also runs before the replay.

The gate is a small function in `internal/staff`. Whether `preparation` and `staff`
should share one gate in `command` is left to the builder, and only if it needs no
change to preparation's behaviour.

### 4.3 Fingerprints

Each command's fingerprint is its normalized business input plus the target id, never
a PIN:

| Operation | Fingerprint |
| --- | --- |
| `staff.create` | display name, upper-cased login code, sorted roles, enabled |
| `staff.update` | target id, trimmed display name, trimmed login code, sorted roles |
| `staff.set_enabled` | target id, expected enabled, enabled |
| `staff.replace_roles` | target id, sorted roles |
| `staff.reset_pin` | target id only |

Consequence for `staff.reset_pin`: reusing a `request_id` with a different new PIN
replays the first result instead of returning `REQUEST_CONFLICT`. The web generates a
fresh `request_id` for every attempt, so this never happens in practice, and keeping
any derivative of the PIN in the fingerprint is the thing ADR-048 forbids.

Operation names stay as today, so rows already in `idempotency_keys` keep their
`action` values. A request claimed under the old hash scheme and retried after the
deploy returns `REQUEST_CONFLICT`. Accepted: a retry across a deploy of a staff
command is not a real case.

---

## 5. Audit Events

`actor_id` and `session_id` come from the pipeline. `details` never contain `pin`,
`manager_pin`, or `pin_hash`.

| Event type | When | `details` |
| --- | --- | --- |
| `STAFF_CREATED` | create succeeded | `staff_identity_id`, `display_name`, `login_code`, `roles`, `enabled` |
| `STAFF_UPDATED` | update changed at least one field | `staff_identity_id`, `before` and `after`, each `{display_name, login_code, roles}` |
| `STAFF_ROLES_REPLACED` | `PUT /staff/{id}/roles` changed the set | `staff_identity_id`, `before_roles`, `after_roles` |
| `STAFF_ENABLED` | enable succeeded | `staff_identity_id` |
| `STAFF_DISABLED` | disable succeeded; sessions revoked in the same transaction | `staff_identity_id` |
| `STAFF_PIN_RESET` | reset succeeded; sessions revoked in the same transaction | `staff_identity_id` |
| `staff.authorization_denied` | any security denial | `operation`, `reason` (pipeline) |

Roles in `details` are sorted, so `before` and `after` compare by eye.

No migration: `audit_events.event_type` is free `TEXT` with no check constraint. The
existing Manager-only `GET /catalog/audit-events` filters by event-type prefix, so
with an empty prefix it will also return staff events. That is acceptable (it
requires `audit.inspect`) and is the only reader until Phase 09.

**Deliberate behaviour change:** an update or role replacement that changes nothing
returns 200 with the current detail and writes **no** event, the same no-op rule
catalog uses (ADR-059). Today it rewrites the role rows and returns 200. The response
body is unchanged.

`STAFF_PIN_RESET` is written even when the new PIN equals the old one: the server
cannot tell without comparing hashes, and resetting a PIN is an act worth recording
either way.

---

## 6. HTTP contract

Paths, methods, request and response bodies stay as they are. Error mapping in
`internal/staff/http.go` keeps today's status, code, and Vietnamese message for every
case the web shows:

| Case | Status | Code | Message |
| --- | --- | --- | --- |
| Wrong Manager PIN | 403 | `FORBIDDEN` | `PIN Quản lý không đúng` |
| Not a current Manager, missing capability, disabled actor | 403 | `FORBIDDEN` | `Bạn không có quyền thực hiện thao tác này` |
| Session missing, revoked, expired, locked, inactive | 401 | `UNAUTHORIZED` | the middleware's message when it catches it first; `Phiên đăng nhập đã hết hạn hoặc bị thu hồi` when only the in-transaction reload does |
| Target not found | 404 | `NOT_FOUND` | `không tìm thấy nhân viên` |
| Login code taken | 409 | `CONFLICT` | `mã đăng nhập đã được sử dụng` |
| `expected_enabled` stale | 409 | `CONFLICT` | `trạng thái nhân viên đã thay đổi, vui lòng tải lại` |
| Last enabled Manager | 409 | `FINAL_ENABLED_MANAGER_REQUIRED` | today's message |
| `request_id` reused for a different body | 409 | `REQUEST_CONFLICT` | new code; today it is `CONFLICT` |
| Validation | 400 | `BAD_REQUEST` | today's messages |

The denial `reason` text the pipeline audits (for example `pin rejected`) is never
returned to the client.

**Web:** moving the DTOs renames the Swagger models (`auth.StaffDetailResponse` →
`staff.StaffDetailResponse`, and so on), so the regenerated Orval types change name.
The builder regenerates Swagger and the web client and updates the imports in
`web/src/features/staff`. No behaviour change on the web; `REQUEST_CONFLICT` falls
through to the server message, which the staff screens already show.

---

## 7. Decision record

Add **ADR-070: Staff administration is a slice on the shared command pipeline**:
context (the four gaps in §1 and the import direction), decision (§3, §4.1, §5), the
rejected approaches (§2), and the consequence that ADR-063's line "Staff commands
still write no Audit Event" no longer holds. `spec/decisions.md` is append-only, so
ADR-063 is not edited.

---

## 8. Tests

Integration tests against the template database, in `internal/staff`, for each of
the five commands:

1. Success writes exactly one event of the expected type, with the expected
   `details`, `actor_id`, and `session_id`.
2. A wrong Manager PIN returns 403, commits one `staff.authorization_denied` event,
   and changes nothing else: no identity, role, session, or idempotency row.
3. An actor demoted (MANAGER removed) after the session was created is denied inside
   the transaction, and the denial is committed.
4. An actor disabled after the session was created is denied.
5. An exact replay returns the stored result and writes no second event.
6. No-op update and no-op role replacement write no event.
7. No PIN reaches storage: after create and reset-PIN with a known PIN string,
   neither `audit_events.details` nor `idempotency_keys` contains it, and the stored
   request hash differs from a hash computed with the PIN included.

The existing unit and integration tests that moved keep passing, adapted to the new
package. `go test ./...`, the web tests, and the Swagger/Orval regeneration must be
clean.

---

## 9. Delivery

One branch, one commit per task, one PR (operator preference). Suggested order:
(1) the slice skeleton with policy, gate, and error mapping; (2) move the reads;
(3) move each command with its audit, one commit each; (4) delete the dead `auth`
code; (5) regenerate Swagger and the web client; (6) ADR-070, backlog, and roadmap.

UAT: from the Nhân viên tab, run each command once, enter a wrong PIN once, then
read `audit_events` and confirm one row per action with the right type and actor
and no PIN anywhere.

## 10. Left to the builder

- Exact file split inside `internal/staff`.
- Whether to share the Manager self-PIN gate with `preparation` through `command`
  (only without behaviour change there).
- `GET /staff/me` has no caller in the web today. It moves with the other reads and
  stays under the Manager group; removing it is out of scope.
