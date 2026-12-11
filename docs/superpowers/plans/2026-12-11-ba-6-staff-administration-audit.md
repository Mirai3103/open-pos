# BA-6 Staff Administration Audit Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the five staff commands and two staff reads out of `internal/auth` into a new `internal/staff` slice on the shared `command` pipeline, so each one reloads authority and checks the Manager PIN inside its transaction, commits denials, writes one Audit Event per change, and keeps PINs out of every stored value.

**Architecture:** `internal/staff` gets its own `command.Runner` (policy, Manager self-PIN gate, error mapper) and its handlers call `command.ExecuteMutation` / `command.ExecuteRead`. The old `auth` handlers keep serving `/staff/*` while the new handlers are built and tested by calling `Handle` directly. Task 7 switches the routes, moves the HTTP-level tests, and deletes the dead `auth` code.

**Tech Stack:** Go 1.x, Echo v4, sqlc on `database/sql` + pgx, testify, `internal/testdb` template-database harness, swag, Orval, Bun.

**Spec:** `docs/superpowers/specs/2026-12-11-ba-6-staff-administration-audit-design.md`

## Global Constraints

- HTTP paths, methods, request bodies, response bodies, status codes and error codes stay as they are today, except `request_id` reuse, which becomes `409 REQUEST_CONFLICT` (spec §6).
- No `pin`, `manager_pin`, `pin_hash`, or any hash of them in `audit_events.details`, in a fingerprint, in a log line, or in a stored result (spec §1 goal 5).
- Operation names stay `staff.create`, `staff.update`, `staff.set_enabled`, `staff.replace_roles`, `staff.reset_pin`.
- Event types: `STAFF_CREATED`, `STAFF_UPDATED`, `STAFF_ROLES_REPLACED`, `STAFF_ENABLED`, `STAFF_DISABLED`, `STAFF_PIN_RESET`, plus `staff.authorization_denied` for denials.
- Required capability for every staff command and read: `staff.administer`.
- Roles in audit `details` and in fingerprints are sorted.
- No migration (`audit_events.event_type` is free `TEXT`).
- One branch (`feat/ba-6-staff-audit`), one commit per task, no `Co-Authored-By` trailer.

## Review Focus

1. **A Manager edits their own account** (rename self, reset own PIN, try to remove own MANAGER role as the last Manager). Expect: rename succeeds and is audited with the actor as both `actor_id` and `staff_identity_id`; reset-own-PIN revokes the actor's own session in the same transaction; last-Manager removal returns `FINAL_ENABLED_MANAGER_REQUIRED` and writes nothing. Test in Task 3 and Task 6.
2. **Wrong PIN on a replay of an earlier success.** Expect 403 and a committed denial, not the stored success. Test in Task 2.
3. **Roles sent unsorted or duplicated** (`["CASHIER","BARISTA","CASHIER"]`). Expect: the stored set and the audit `after` are the sorted, de-duplicated set, and sending the same set in another order is a no-op. Test in Task 4.
4. **Disabling an already-disabled account through a stale screen** (`expected_enabled` wrong). Expect 409 `CONFLICT` and no `STAFF_DISABLED` event. Test in Task 5.
5. **A target id that does not exist.** Expect 404 `NOT_FOUND` and no event. Test in Task 3 (update) and Task 6 (reset PIN).

---

### Task 1: The `internal/staff` slice: policy, gate, DTOs, reads

**Files:**
- Create: `internal/staff/doc.go`, `internal/staff/staff.go`, `internal/staff/gate.go`, `internal/staff/dto.go`, `internal/staff/reads.go`, `internal/staff/slices.go`
- Test: `internal/staff/testmain_integration_test.go`, `internal/staff/helpers_integration_test.go`, `internal/staff/reads_integration_test.go`, `internal/staff/dto_test.go`

**Interfaces:**
- Produces, in `staff.go`:
  - `const CapAdminister = "staff.administer"`
  - `const OpCreate, OpUpdate, OpSetEnabled, OpReplaceRoles, OpResetPin` = the five operation names
  - `const EventCreated = "STAFF_CREATED"`, `EventUpdated = "STAFF_UPDATED"`, `EventRolesReplaced = "STAFF_ROLES_REPLACED"`, `EventEnabled = "STAFF_ENABLED"`, `EventDisabled = "STAFF_DISABLED"`, `EventPinReset = "STAFF_PIN_RESET"`, `EventAuthorizationDenied = "staff.authorization_denied"`
  - `const EnabledManagerInvariantLockID = 1247091103` (same value as `auth`'s, so old and new handlers exclude each other until Task 7)
  - `var ErrInvalidManagerPIN = errors.New("invalid manager pin")`
  - `func NewRunner(db *sql.DB, q *sqlc.Queries) *command.Runner` with the policy of spec §4.1
- Produces, in `gate.go`: `func managerPINGate(pin string) command.Gate`, same rules as `preparation.verifyCurrentManagerPIN`, with `CapAdminister`; wraps `command.ErrForbidden` or `ErrInvalidManagerPIN`
- Produces, in `dto.go`: `CreateStaffRequest`, `UpdateStaffRequest`, `SetStaffEnabledRequest`, `ReplaceStaffRolesRequest`, `ResetStaffPinRequest`, `StaffDetailResponse`, copied field-for-field (with `validate` tags) from `internal/auth/dto.go:61-105`; `func sortedRoles(roles []string) []string` (sorted, de-duplicated copy)
- Produces, in `reads.go`: `type ListHandler`, `func (h *ListHandler) Handle(ctx context.Context, actor command.Actor) ([]StaffDetailResponse, error)`; `type MeHandler`, `func (h *MeHandler) Handle(ctx context.Context, actor command.Actor) (auth.StaffProfileResponse, error)`. Bodies are `internal/auth/staff_list.go` and `staff_me.go` run inside `command.ExecuteRead` with `ReadSpec{Required: []string{CapAdminister}}`
- Produces, in `slices.go`: `type Slices struct { Runner *command.Runner; List *ListHandler; Me *MeHandler; Create *CreateHandler; Update *UpdateHandler; SetEnabled *SetEnabledHandler; ReplaceRoles *ReplaceRolesHandler; ResetPin *ResetPinHandler }` and `func NewSlices(db *sql.DB, q *sqlc.Queries) *Slices`. Fields for later tasks are added by those tasks.
- Produces, in `helpers_integration_test.go` (package `staff_test`), for every later task:
  - `func seedStaff(t *testing.T, q *sqlc.Queries, pin string, roles ...string) (command.Actor, uuid.UUID)`: identity with `auth.HashPin(pin)`, the roles, and an active session; returns the actor and the identity id
  - `func countEvents(t *testing.T, eventType string, actorID uuid.UUID) int`
  - `func lastEventDetails(t *testing.T, eventType string, actorID uuid.UUID) map[string]any`
  - `func assertNoPinStored(t *testing.T, pin string)`: fails if `audit_events.details::text` or `idempotency_keys.request_hash || response_body::text` contains `pin`. Tests that call it use distinctive 8-digit PINs (`"86420357"`, `"97531864"`, `"13572468"`); a 4-digit PIN can appear by chance inside a hex hash and make the test flaky.

- [ ] **Step 1: Write the failing tests**

`reads_integration_test.go`:
- `TestListReturnsStaffForManager`: a Manager seeded with `seedStaff(t, q, "1234", auth.RoleManager)` lists staff; the result contains the Manager's id with roles `["MANAGER"]`.
- `TestReadsDenyNonManager`: a Cashier's `List.Handle` and `Me.Handle` return an error matching `errors.Is(err, command.ErrForbidden)`; `countEvents(t, staff.EventAuthorizationDenied, cashier.StaffID) == 0` (read denials are not audited).
- `TestMeReturnsCallerProfile`: `Me.Handle` for the Manager returns its id, display name and capabilities containing `"staff.administer"`.

`dto_test.go` (package `staff`): move the five staff validation tests from `internal/auth/dto_test.go:86-215`, renamed types only. Add `TestSortedRoles`: `sortedRoles([]string{"CASHIER","BARISTA","CASHIER"})` equals `[]string{"BARISTA","CASHIER"}` and does not modify its input.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/staff/...` and `TEST_DATABASE_URL=... go test -count=1 -tags=integration ./internal/staff/...`
Expected: compile failure, package `staff` has no `NewSlices`.

- [ ] **Step 3: Implement `staff.go`, `gate.go`, `dto.go`, `reads.go`, `slices.go`, `doc.go`**

`doc.go` states the package owns Staff Identity administration on the command pipeline (ADR-070). Do not delete anything in `internal/auth` yet.

- [ ] **Step 4: Run tests to verify they pass**

Run the same two commands. Expected: PASS. Also `go vet ./...`: clean.

- [ ] **Step 5: Commit**

```bash
git add internal/staff
git commit -m "feat(ba-6): staff slice with pipeline policy, Manager PIN gate and reads"
```

---

### Task 2: Create staff on the pipeline

**Files:**
- Create: `internal/staff/create.go`
- Modify: `internal/staff/slices.go` (add `Create`)
- Test: `internal/staff/create_integration_test.go`

**Interfaces:**
- Consumes: Task 1's constants, `NewRunner`, `managerPINGate`, `sortedRoles`, DTOs, test helpers
- Produces: `type CreateHandler`, `func (h *CreateHandler) Handle(ctx context.Context, actor command.Actor, req CreateStaffRequest) (int, StaffDetailResponse, error)` returning `201` on success
- Fingerprint: `{display_name (trimmed), login_code (trimmed, upper-cased), roles (sorted), enabled}`; never `pin` or `manager_pin`
- Audit: `EventCreated`, details `{staff_identity_id, display_name, login_code, roles, enabled}`

- [ ] **Step 1: Write the failing tests**

- `TestCreateWritesOneEvent`: Manager PIN `"97531864"` creates `BA01` with roles `["BARISTA"]` and PIN `"86420357"`; status 201; `countEvents(EventCreated, manager.StaffID) == 1`; details `login_code == "BA01"`, `roles == ["BARISTA"]`, `enabled == true`; details has no key `pin`, `manager_pin` or `pin_hash`; `assertNoPinStored(t, "86420357")` and `assertNoPinStored(t, "97531864")`.
- `TestCreateWrongPinCommitsDenial`: Manager sends `manager_pin: "9999"`; `errors.Is(err, staff.ErrInvalidManagerPIN)`; `countEvents(EventAuthorizationDenied, manager.StaffID) == 1` and its details `operation == "staff.create"`; no identity with login code `BA02` exists; no `idempotency_keys` row for the request id.
- `TestCreateReplayWritesNoSecondEvent`: the same request twice returns the same id; one `EventCreated`.
- `TestCreateReplayWithWrongPinIsDenied` (Review Focus 2): succeed once, then replay the same `request_id` and body with `manager_pin: "9999"`; denied with `ErrInvalidManagerPIN`; one denial event; still one `EventCreated`.
- `TestCreateDeniedAfterDemotion`: delete the Manager's `MANAGER` role row after seeding; create is denied with `command.ErrForbidden`; one denial event committed.
- `TestCreateDeniedWhenActorDisabled`: set the Manager's `enabled = false`; denied with `command.ErrForbidden`.
- `TestCreateDuplicateLoginCode`: second create with code `ba01` fails with `errors.Is(err, response.ErrConflict)`; no second `EventCreated`.

- [ ] **Step 2: Run to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/staff/ -run TestCreate`
Expected: compile failure, no `CreateHandler`.

- [ ] **Step 3: Implement `CreateHandler.Handle` in `create.go`**

Body is `internal/auth/staff_create.go:41-78` inside `command.ExecuteMutation` with `MutationSpec{Required: []string{CapAdminister}, Gate: managerPINGate(req.ManagerPin), ...}`. Map the `23505` unique violation to `response.ErrConflict` with the message `mã đăng nhập đã được sử dụng`. Store roles sorted.

- [ ] **Step 4: Run to verify they pass**

Run: `go test -count=1 -tags=integration ./internal/staff/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/staff
git commit -m "feat(ba-6): create staff through the pipeline with STAFF_CREATED"
```

---

### Task 3: Update staff profile and roles

**Files:**
- Create: `internal/staff/update.go`, `internal/staff/manager_invariant.go`
- Modify: `internal/staff/slices.go` (add `Update`)
- Test: `internal/staff/update_integration_test.go`

**Interfaces:**
- Produces: `type UpdateHandler`, `func (h *UpdateHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req UpdateStaffRequest) (int, StaffDetailResponse, error)`
- Produces: `func ensureManagerRemains(ctx context.Context, q *sqlc.Queries, targetEnabled bool, currentRoles, nextRoles []string) error`, copied from `internal/auth/manager_invariant.go`; the caller holds `EnabledManagerInvariantLockID`
- Fingerprint: `{target_id, display_name (trimmed), login_code (trimmed, upper-cased), roles (sorted)}`
- Audit: `EventUpdated`, details `{staff_identity_id, before: {display_name, login_code, roles}, after: {...}}`; no event when before equals after

- [ ] **Step 1: Write the failing tests**

- `TestUpdateWritesBeforeAndAfter`: rename barista `Pha Chế`/`BA01` to `Minh`/`minh` with roles `["CASHIER","BARISTA"]`; one `EventUpdated`; `before.login_code == "BA01"`, `after.login_code == "MINH"`, `after.roles == ["BARISTA","CASHIER"]`.
- `TestUpdateNoChangeWritesNoEvent`: send the current values under a new request id; status 200; `countEvents(EventUpdated) == 0`.
- `TestUpdateSelf` (Review Focus 1): the Manager renames themselves; one event whose `staff_identity_id` equals the actor id.
- `TestUpdateLastManagerCannotDropRole` (Review Focus 1): the only Manager removes `MANAGER` from themselves; `errors.Is(err, response.ErrManagerInvariant)`; no event.
- `TestUpdateUnknownTarget` (Review Focus 5): random `targetID`; `errors.Is(err, response.ErrNotFound)`; no event.
- `TestUpdateWrongPinCommitsDenial`: denial event with `operation == "staff.update"`; target unchanged.

- [ ] **Step 2: Run to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/staff/ -run TestUpdate`
Expected: compile failure.

- [ ] **Step 3: Implement `update.go` and `manager_invariant.go`**

Body is `internal/auth/staff_update.go:46-100` on `mc.Tx` / `mc.Queries`. Load current roles, compare sorted before/after; when equal, return 200 with the current detail and a zero `AuditRecord` without touching rows.

- [ ] **Step 4: Run to verify they pass**

Run: `go test -count=1 -tags=integration ./internal/staff/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/staff
git commit -m "feat(ba-6): update staff through the pipeline with STAFF_UPDATED"
```

---

### Task 4: Replace staff roles

**Files:**
- Create: `internal/staff/replace_roles.go`
- Modify: `internal/staff/slices.go` (add `ReplaceRoles`)
- Test: `internal/staff/replace_roles_integration_test.go`

**Interfaces:**
- Consumes: `ensureManagerRemains` (Task 3)
- Produces: `type ReplaceRolesHandler`, `func (h *ReplaceRolesHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req ReplaceStaffRolesRequest) (int, StaffDetailResponse, error)`
- Fingerprint: `{target_id, roles (sorted)}`
- Audit: `EventRolesReplaced`, details `{staff_identity_id, before_roles, after_roles}`; no event when equal

- [ ] **Step 1: Write the failing tests**

- `TestReplaceRolesAudits`: barista gets `["CASHIER"]`; one event, `before_roles == ["BARISTA"]`, `after_roles == ["CASHIER"]`.
- `TestReplaceRolesNormalizesAndNoOps` (Review Focus 3): send `["CASHIER","BARISTA","CASHIER"]`; stored roles and `after_roles` are `["BARISTA","CASHIER"]`; then send `["BARISTA","CASHIER"]` under a new request id; still one event.
- `TestReplaceRolesLastManager`: the only Manager replaces their own roles with `["CASHIER"]`; `response.ErrManagerInvariant`; no event.

- [ ] **Step 2: Run to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/staff/ -run TestReplaceRoles`
Expected: compile failure.

- [ ] **Step 3: Implement `replace_roles.go`**

Body is `internal/auth/staff_replace_roles.go:38-81`, with the no-op rule from Task 3.

- [ ] **Step 4: Run to verify they pass**

Run: `go test -count=1 -tags=integration ./internal/staff/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/staff
git commit -m "feat(ba-6): replace staff roles through the pipeline with STAFF_ROLES_REPLACED"
```

---

### Task 5: Enable and disable staff

**Files:**
- Create: `internal/staff/set_enabled.go`
- Modify: `internal/staff/slices.go` (add `SetEnabled`)
- Test: `internal/staff/set_enabled_integration_test.go`

**Interfaces:**
- Produces: `type SetEnabledHandler`, `func (h *SetEnabledHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req SetStaffEnabledRequest) (int, StaffDetailResponse, error)`
- Fingerprint: `{target_id, expected_enabled, enabled}`
- Audit: `EventDisabled` or `EventEnabled`, details `{staff_identity_id}`

- [ ] **Step 1: Write the failing tests**

- `TestDisableRevokesSessionsAndAudits`: the barista has an active session (seed one); disable; one `EventDisabled`; the barista's session has `revoked_at` set.
- `TestEnableAudits`: re-enable; one `EventEnabled`.
- `TestDisableWithStaleExpected` (Review Focus 4): barista already disabled, request `expected_enabled: true, enabled: false`; `errors.Is(err, response.ErrConflict)`; no `EventDisabled` beyond the first.
- `TestDisableLastManager`: the only Manager disables themselves; `response.ErrManagerInvariant`; no event.
- `TestSetEnabledSameStateRejected`: `enabled == expected_enabled` returns `response.ErrInvalid` before any transaction; no event of either kind.

- [ ] **Step 2: Run to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/staff/ -run 'TestDisable|TestEnable|TestSetEnabled'`
Expected: compile failure.

- [ ] **Step 3: Implement `set_enabled.go`**

Body is `internal/auth/staff_set_enabled.go:29-101`. The `enabled == expected_enabled` check stays before `ExecuteMutation`.

- [ ] **Step 4: Run to verify they pass**

Run: `go test -count=1 -tags=integration ./internal/staff/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/staff
git commit -m "feat(ba-6): enable and disable staff through the pipeline with audit"
```

---

### Task 6: Reset a staff PIN

**Files:**
- Create: `internal/staff/reset_pin.go`
- Modify: `internal/staff/slices.go` (add `ResetPin`)
- Test: `internal/staff/reset_pin_integration_test.go`

**Interfaces:**
- Produces: `type ResetPinHandler`, `func (h *ResetPinHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req ResetStaffPinRequest) (int, map[string]string, error)` returning `{"message": "đổi mã PIN thành công"}` as today
- Fingerprint: `{target_id}` only (spec §4.3)
- Audit: `EventPinReset`, details `{staff_identity_id}`

- [ ] **Step 1: Write the failing tests**

- `TestResetPinAuditsWithoutPin`: Manager PIN `"97531864"` resets the barista's PIN to `"13572468"`; one `EventPinReset`; the barista's sessions are revoked; `auth.VerifyPin(newHash, "13572468")` is true; `assertNoPinStored(t, "13572468")` and `assertNoPinStored(t, "97531864")`.
- `TestResetOwnPin` (Review Focus 1): the Manager resets their own PIN; the Manager's own session is revoked; one event.
- `TestResetPinUnknownTarget` (Review Focus 5): `response.ErrNotFound`; no event.
- `TestResetPinWrongManagerPin`: denial event with `operation == "staff.reset_pin"`; target PIN unchanged.

- [ ] **Step 2: Run to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/staff/ -run TestResetPin`
Expected: compile failure.

- [ ] **Step 3: Implement `reset_pin.go`**

Body is `internal/auth/staff_reset_pin.go:38-64`. Hash the new PIN before `ExecuteMutation` so a hashing error is a 400 that writes nothing.

- [ ] **Step 4: Run to verify they pass**

Run: `go test -count=1 -tags=integration ./internal/staff/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/staff
git commit -m "feat(ba-6): reset staff PIN through the pipeline with STAFF_PIN_RESET"
```

---

### Task 7: Switch `/staff/*` to the new slice and remove the old code

**Files:**
- Create: `internal/staff/http.go`, `internal/staff/routes.go`, `internal/staff/http_integration_test.go`
- Modify: `cmd/api/main.go` (around line 172), `internal/auth/routes.go`, `internal/auth/routes_test.go`, `internal/auth/dto.go`, `internal/auth/dto_test.go`, `internal/auth/auth_integration_test.go`
- Delete: `internal/auth/staff_create.go`, `staff_update.go`, `staff_set_enabled.go`, `staff_replace_roles.go`, `staff_reset_pin.go`, `staff_list.go`, `staff_me.go`, `manager_invariant.go`, `idempotency.go`, `idempotency_test.go`, `staff_test.go`, `staff_update_integration_test.go`

**Interfaces:**
- Produces: `func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware)`, mounting `v1.Group("/staff", authn.RequireAuth(auth.RoleManager), authn.RequireCapability(CapAdminister))` with the seven routes of `internal/auth/routes.go:98-104`
- Produces, in `http.go`: one `handle*` per route with the swag annotations moved from the `auth` handlers (`@Tags Staff`, same `@Router`), using `httpx.Actor`, `httpx.UUIDParam`, `httpx.BindBody` then `c.Validate` (wrapping failures in `response.ErrInvalid`), and `httpx.SendResult`; errors go through:

```go
var httpErrors = response.ErrorMapper{
    {Target: ErrInvalidManagerPIN, Spec: response.ErrorSpec{Status: 403, Code: "FORBIDDEN", Message: "PIN Quản lý không đúng"}},
    {Target: command.ErrRequestConflict, Spec: response.ErrorSpec{Status: 409, Code: "REQUEST_CONFLICT", Message: "mã yêu cầu (request_id) đã được dùng cho payload khác"}},
    {Target: command.ErrForbidden, Spec: response.ErrorSpec{Status: 403, Code: "FORBIDDEN", Message: "Bạn không có quyền thực hiện thao tác này"}},
    {Target: command.ErrUnauthorized, Spec: response.ErrorSpec{Status: 401, Code: "UNAUTHORIZED", Message: "Phiên đăng nhập đã hết hạn hoặc bị thu hồi"}},
}
```

Everything else (`response.ErrNotFound`, `ErrConflict`, `ErrManagerInvariant`, `ErrInvalid`) falls through to `response.Error`, which keeps today's codes and messages.

- [ ] **Step 1: Move the HTTP tests and write the new assertions**

Move `TestStaffAdministrationAndIdempotency`, `TestManagerInvariant`, `TestSessionRevocationOnDeactivation` from `internal/auth/auth_integration_test.go` and all of `staff_update_integration_test.go` into `internal/staff/http_integration_test.go`. Its `setupTestApp` registers both `auth.NewSlices(...).RegisterRoutes(v1)` and `staff.NewSlices(...).RegisterRoutes(v1, authSlices.Middleware)`, and truncates `audit_events` along with the auth tables. Change the assertion on reusing a `request_id` with a different body to `409` with code `REQUEST_CONFLICT`. Add:
- `TestHTTPWrongManagerPin`: `POST /api/v1/staff` with a wrong `manager_pin` returns 403, code `FORBIDDEN`, message `PIN Quản lý không đúng`.
- `TestHTTPNonManagerForbidden`: a Cashier's `GET /api/v1/staff` returns 403 `FORBIDDEN` (middleware).

`internal/auth/staff_test.go` is deleted, not moved: it is a hand-written SQL mock driver that matches the old handlers' exact queries, and the pipeline runs different ones. Tasks 2–6 cover its scenarios against the real database.

Move the staff validation cases out of `internal/auth/dto_test.go` (already copied in Task 1) and remove the staff entries from `internal/auth/routes_test.go` and `TestNewSlices`.

- [ ] **Step 2: Run to verify the moved tests fail**

Run: `go test -count=1 -tags=integration ./internal/staff/ -run 'TestHTTP|TestStaff|TestManagerInvariant|TestSessionRevocation'`
Expected: compile failure, `staff.Slices` has no `RegisterRoutes`.

- [ ] **Step 3: Implement `http.go` and `routes.go`; wire `cmd/api/main.go`; delete the old code**

In `main.go`, after `authSlices.RegisterRoutes(v1)`: `staffSlices := staff.NewSlices(db, queries)` and `staffSlices.RegisterRoutes(v1, authSlices.Middleware)`. Remove the staff fields, constructors and routes from `internal/auth/routes.go`, the staff DTOs from `internal/auth/dto.go`, and the files listed under Delete. Search for any other use of `auth.EnabledManagerInvariantLockID`, `auth.ExecuteWithIdempotency` or `auth.ComputeRequestHash`; there should be none.

- [ ] **Step 4: Run everything**

Run: `go build ./... && go vet ./... && go test -race ./... && TEST_DATABASE_URL=... go test -count=1 -tags=integration ./...`
Expected: all PASS; `grep -rn "staff_create\|ExecuteWithIdempotency" internal/auth` finds nothing.

- [ ] **Step 5: Commit**

```bash
git add -A internal/staff internal/auth cmd/api
git commit -m "feat(ba-6): serve /staff from the staff slice and remove the auth staff commands"
```

---

### Task 8: Regenerate Swagger and the web client

**Files:**
- Modify: `api/openapi/*` (generated), `web/src/api/generated/**` (generated), `web/src/features/staff/lib/staff.ts:1,19`

**Interfaces:**
- Consumes: Task 7's swag annotations

- [ ] **Step 1: Regenerate**

Run: `make swagger` then `cd web && bun run codegen`
Expected: the `auth.*Staff*` models are replaced by `staff.*` ones (Orval names them `StaffStaffDetailResponse` and so on; use whatever name it actually generates).

- [ ] **Step 2: Update the web import**

In `web/src/features/staff/lib/staff.ts`, replace `AuthStaffDetailResponse` with the generated name.

- [ ] **Step 3: Verify**

Run: `cd web && bun run build && bun test && bun run lint`
Expected: PASS, no type errors.

- [ ] **Step 4: Commit**

```bash
git add api/openapi web/src
git commit -m "chore(ba-6): regenerate Swagger and the web client for the staff slice"
```

---

### Task 9: ADR-070 and status docs

**Files:**
- Modify: `spec/decisions.md` (append), `docs/backlog/backend-alignment.md`, `docs/backlog/README.md`, `ROADMAP.md`, `docs/superpowers/specs/2026-12-11-ba-6-staff-administration-audit-design.md` (status line)

- [ ] **Step 1: Append ADR-070**

`## ADR-070: Staff administration is a slice on the shared command pipeline`, dated 2026-12-11, Accepted. Context: spec §1's four gaps and the `command` → `auth` import direction. Decision: spec §3, §4.1, §5. Rejected: spec §2 approaches 2 and 3. Consequences: ADR-063's "Staff commands still write no Audit Event" no longer holds; `request_id` reuse on `/staff/*` now returns `REQUEST_CONFLICT`; a no-op update or role replacement writes no event.

- [ ] **Step 2: Update the status docs**

BA-6 becomes "implemented, UAT pending" in `backend-alignment.md` (status line and the dated line under the table), `README.md`, and `ROADMAP.md`; the spec status line gains `; implemented`. Bump the ADR count in `ROADMAP.md` if it states one.

- [ ] **Step 3: Commit**

```bash
git add spec/decisions.md docs ROADMAP.md
git commit -m "docs: ADR-070 and BA-6 implemented"
```
