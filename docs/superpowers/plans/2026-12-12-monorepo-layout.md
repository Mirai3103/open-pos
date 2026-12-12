# Monorepo Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the repo to an `apps/*` layout (Go backend in `apps/server`, Vite SPA in `apps/web`), with a root Taskfile replacing the Makefile, and no behaviour change.

**Architecture:** Every app is self-contained under `apps/<name>/` with its own Taskfile; the root holds orchestration only (Taskfile with `includes`, bun workspace root, `go.work`, `deploy/`, CI, docs, seed scripts). The SPA build is copied into `apps/server/internal/webui/dist` before an embedding Go build, because `go:embed` cannot reach outside the module.

**Tech Stack:** Go 1.27 (Echo, sqlc, swag), bun + Vite + orval, go-task v3, Docker Compose, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-12-monorepo-layout-design.md`

## Global Constraints

- No behaviour change in Go or TS code; only paths, the module path, and the `web` → `webui` package rename.
- Every file move uses `git mv` (history preserved).
- New Go module path: `github.com/Mirai3103/open-pos/apps/server`.
- Taskfile defaults copied from the Makefile: `TEST_DATABASE_URL=postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable`, `GOLANGCI_VERSION=v2.15.0`, `GOVULNCHECK_VERSION=v1.8.0`; integration runs keep `-count=1`.
- Every task must run in PowerShell on Windows under Task's built-in shell: no `make`, no `until`/`sleep`, no `mkdir -p`/`touch` reliance on Git Bash.
- CI calls `go`/`golangci-lint` directly (no Task in CI).
- No launcher/desktop placeholders, no `packages/*`, no new CI web job.
- Commits: one per task, conventional message, **no Co-Authored-By trailer**. All tasks land in one PR at the end.

## Review Focus

1. **Existing dev database survives the compose move:** `deploy/docker-compose.yml` keeps `name: cafe-pos`, so `task db:up` reuses volume `cafe-pos_postgres_data` instead of creating an empty DB. Checked in Task 3, Step 7.
2. **Stale SPA assets:** a second `task build` after a web change must not leave old hashed files in `internal/webui/dist`, and must keep `.gitkeep`. Pinned by `syncDist` tests in Task 3.
3. **Server and seed agree on media dir:** `task server:run` (cwd `apps/server`, `MEDIA_DIR=./data/media`) and `task seed` (default `<repo>/apps/server/data/media`) resolve to the same folder, so seeded images are served. Checked in Task 3, Step 9.
4. **Prod `.env` location:** with `-f deploy/docker-compose.prod.yml`, compose reads `deploy/.env`; a deployment with a root `.env` fails loudly on `POSTGRES_PASSWORD is required`, which the README must state. Task 4 and Task 5.
5. **Running Go from the repo root:** with `go.work`, `go build ./apps/server/...` from the root works, but the server started from the root reads no `apps/server/.env`; README says to use `task server:run`. Task 5.

---

### Task 0: Branch

- [ ] **Step 1:** `git switch -c refactor/monorepo-layout` (from `master`, which carries the two spec commits).
- [ ] **Step 2:** Point local `master` back at the remote (the spec commits now live on the branch): `git branch -f master origin/master`. Expected: `git log master -1 --format=%h` prints `aa2355f`.

### Task 1: Go backend into `apps/server`

**Files:**
- Move (`git mv`): `cmd/`, `internal/`, `api/`, `sqlc.yaml`, `go.mod`, `go.sum`, `.golangci.yml`, `.env.example` → `apps/server/`; `sql/queries/` → `apps/server/sql/queries/`; `web/embed.go`, `web/handler.go`, `web/handler_test.go` → `apps/server/internal/webui/`
- Create: `apps/server/internal/webui/dist/.gitkeep`, `go.work`
- Delete: `web/dist/.gitkeep` (git rm)
- Modify: every `*.go` importing `github.com/Mirai3103/open-pos/...`; `apps/server/cmd/api/main.go` (`web.` → `webui.`)

**Interfaces:**
- Produces: module `github.com/Mirai3103/open-pos/apps/server`; package `webui` at `apps/server/internal/webui` exporting `RegisterHandlers(e *echo.Echo) error`, `RegisterFS(e *echo.Echo, fsys fs.FS) error`, `DistFS() (fs.FS, error)`; embed root `apps/server/internal/webui/dist`; swagger at `apps/server/api/openapi/swagger.yaml`.

- [ ] **Step 1: Move files** with the `git mv` list above. `sql/init` stays for Task 3.
- [ ] **Step 2: Rename module.** In `apps/server`: `go mod edit -module github.com/Mirai3103/open-pos/apps/server`.
- [ ] **Step 3: Rewrite imports.** In every `apps/server/**/*.go`: `"github.com/Mirai3103/open-pos/web"` → `"github.com/Mirai3103/open-pos/apps/server/internal/webui"` first, then `"github.com/Mirai3103/open-pos/` → `"github.com/Mirai3103/open-pos/apps/server/` (match the leading quote so nothing is rewritten twice). Change `package web` → `package webui` in the three moved files and `web.RegisterHandlers` → `webui.RegisterHandlers` in `cmd/api/main.go`.
- [ ] **Step 4: Check for leftovers.** Run from repo root: `git grep -n "Mirai3103/open-pos/" -- ':!docs' ':!*.md' | grep -v "open-pos/apps/server"` → expected: no output (the GitHub remote URL in non-Go files, if any, is fine to keep; inspect each hit).
- [ ] **Step 5: Create** `apps/server/internal/webui/dist/.gitkeep` (empty) and root `go.work`:

```
go 1.27.0

toolchain go1.27.1

use ./apps/server
```

- [ ] **Step 6: Verify** in `apps/server`: `gofmt -l .` → empty; `go mod tidy` then `git diff --exit-code -- go.mod go.sum` → exit 0; `go vet ./...` → ok; `go test -race ./...` → PASS (includes `internal/webui` handler tests and the `swagger_test.go` files that read `../../api/openapi/swagger.json`, still valid); `go build -o NUL ./cmd/api` (PowerShell) → ok. From the repo root: `go build ./apps/server/...` → ok. If `go.work.sum` appears, commit it.
- [ ] **Step 7: Verify integration tests** (Postgres from the current root compose, still in place): `docker compose up -d --wait`, then in `apps/server` with `TEST_DATABASE_URL` set to the constraint value: `go test -count=1 -tags=integration ./...` → PASS.
- [ ] **Step 8: Commit** `refactor(server): move Go backend to apps/server`.

### Task 2: SPA into `apps/web` + bun workspace

**Files:**
- Move (`git mv`): everything left in `web/` → `apps/web/`
- Create: root `package.json`
- Delete: `apps/web/bun.lock` (replaced by root `bun.lock`)
- Modify: `apps/web/orval.config.ts`, `.gitignore`, `codegraph.json`

**Interfaces:**
- Consumes: swagger at `apps/server/api/openapi/swagger.yaml` (Task 1).
- Produces: root workspace; `bun run --cwd apps/web <script>` works; web build output `apps/web/dist/`.

- [ ] **Step 1: Move** `web/` → `apps/web/` (`git mv web apps/web` after Task 1 removed the Go files; `node_modules`/`dist` are untracked, delete local copies).
- [ ] **Step 2: Root `package.json`:** `{ "name": "open-pos", "private": true, "workspaces": ["apps/web"] }`. Run `bun install` at the root, `git rm apps/web/bun.lock`, add the new root `bun.lock`. Dependency versions must not change: `bun install --frozen-lockfile` succeeds afterwards.
- [ ] **Step 3: orval** input target → `../server/api/openapi/swagger.yaml`.
- [ ] **Step 4: `.gitignore`:** replace `/data/` with `apps/server/data/`; add `node_modules/`, `apps/server/internal/webui/dist/*` and `!apps/server/internal/webui/dist/.gitkeep`. `apps/web/.gitignore` keeps `dist/*`; drop its `!dist/.gitkeep` line (nothing is kept there any more).
- [ ] **Step 5: `codegraph.json`:** every `web/` exclude → `apps/web/`.
- [ ] **Step 6: Verify:** `bun run --cwd apps/web build` → ok; `bun run --cwd apps/web test` → PASS; `bun run --cwd apps/web lint` → no new errors; `bun run --cwd apps/web codegen` then `git status --porcelain apps/web/src/api/generated` → empty.
- [ ] **Step 7: Commit** `refactor(web): move SPA to apps/web as a bun workspace`.

### Task 3: Taskfile, `deploy/` and dev scripts

**Files:**
- Create: `Taskfile.yml`, `apps/server/Taskfile.yml`, `apps/web/Taskfile.yml`, `scripts/copy-web-dist.ts`, `scripts/copy-web-dist.test.ts`
- Move (`git mv`): `docker-compose.yml`, `docker-compose.test.yml`, `docker-compose.prod.yml`, `.env.prod.example` → `deploy/`; `sql/init/` → `deploy/postgres/init/`
- Modify: the three compose files, `scripts/dev-seed.ts`
- Delete: `Makefile`; `.gitattributes` line `Makefile text eol=lf`

**Interfaces:**
- Consumes: Task 1 and 2 paths.
- Produces: `export function syncDist(src: string, dest: string): void` in `scripts/copy-web-dist.ts` (CLI entry when run directly: `bun scripts/copy-web-dist.ts` syncs `apps/web/dist` → `apps/server/internal/webui/dist`); task names in the table below.

- [ ] **Step 1: Install Task** if `task --version` fails: `winget install Task.Task`.
- [ ] **Step 2: Write failing tests** `scripts/copy-web-dist.test.ts` (bun:test, temp dirs via `fs.mkdtempSync`):
  - `copies every file and subfolder from src into dest` → `dest/index.html` and `dest/assets/a.js` exist with src contents.
  - `removes files in dest that are not in src` → stale `dest/assets/old.js` is gone.
  - `keeps dest/.gitkeep` → still exists after sync.
  - `throws when src has no index.html` → `expect(() => syncDist(src, dest)).toThrow(/index.html/)`, and dest untouched.
- [ ] **Step 3:** `bun test scripts/` → FAIL (module not found).
- [ ] **Step 4: Implement `syncDist`** with `node:fs` (`rmSync` each dest entry except `.gitkeep`, then `cpSync(src, dest, { recursive: true })`); guard on `src/index.html` first. Run directly (`import.meta.main`), resolve paths from `import.meta.dir`.
- [ ] **Step 5:** `bun test scripts/` → PASS.
- [ ] **Step 6: Move compose files and fix paths.** Keep each file's `name:`. Dev/test: init mount `./postgres/init:/docker-entrypoint-initdb.d:ro`. Prod: `build.context: ..`, `build.dockerfile: apps/server/Dockerfile` (file created in Task 4), seed volume `..:/app:ro`, seed `command` unchanged (`scripts/dev-seed.ts` relative to `/app`). Add a header comment to the prod file: secrets come from `deploy/.env` (copy `deploy/.env.prod.example`).
- [ ] **Step 7: Verify DB volume reuse:** `docker compose -f deploy/docker-compose.yml up -d --wait`, then `docker volume ls` shows only the existing `cafe-pos_postgres_data`, and `docker compose -f deploy/docker-compose.yml exec -T postgres psql -U cafe_pos -d cafe_pos -c "select count(*) from staff"` returns the existing count (non-zero on a seeded dev DB).
- [ ] **Step 8: `scripts/dev-seed.ts`:** default `MEDIA_DIR` → `path.join(REPO_ROOT, "apps", "server", "data", "media")`; usage comment → `task seed`.
- [ ] **Step 9: Taskfiles.** Root `Taskfile.yml` (`version: '3'`) with `includes: { server: { taskfile: apps/server, dir: apps/server }, web: { taskfile: apps/web, dir: apps/web } }` and a `default` task running `task --list`. Every task gets a `desc`. Server vars hold the constraint defaults; server build output is `{{.ROOT_DIR}}/build/open-pos{{exeExt}}`.

| Task | Runs | Where |
|---|---|---|
| `server:run` | `go run ./cmd/api` | apps/server |
| `server:build` | `go build -o <output> ./cmd/api` | apps/server |
| `server:fmt` / `vet` / `tidy` | `gofmt -w .` / `go vet ./...` / `go mod tidy` | apps/server |
| `server:lint` / `vuln` | install pinned tool if missing (`go install ...@{{.VERSION}}`), then run on `./...` | apps/server |
| `server:test` | `go test -race ./...` | apps/server |
| `server:test-integration` / `-fast` | `go test -count=1 [-race] -tags=integration ./...` with `TEST_DATABASE_URL` env | apps/server |
| `server:test-db-clean` | `go run ./internal/testdb/cmd/cleanup` with `TEST_DATABASE_URL` | apps/server |
| `server:coverage` | `go test -count=1 -cover -tags=integration ./...` with `TEST_DATABASE_URL` | apps/server |
| `server:check` | fmt, vet, lint, test (in order) | apps/server |
| `server:sqlc` / `server:swagger` | `sqlc generate` / `swag init -g cmd/api/main.go -o api/openapi` | apps/server |
| `web:install` / `dev` / `build` / `test` / `lint` / `codegen` | `bun install` / `bun run dev` / `build` / `test` / `lint` / `codegen` | apps/web |
| `build` | `web:build`, `bun scripts/copy-web-dist.ts`, `server:build` (sequential) | root |
| `codegen` | `server:sqlc`, `server:swagger`, `web:codegen` (sequential) | root |
| `check` | `server:check`, `web:lint`, `web:test`, `bun test scripts/` | root |
| `db:up` / `db:wait` | `docker compose -f deploy/docker-compose.yml up -d --wait` (both; `--wait` replaces the old pg_isready loop) | root |
| `db:down` / `db:logs` | `... down` / `... logs -f postgres` | root |
| `seed` | `bun run scripts/dev-seed.ts` | root |
| `prod:build` / `up` / `down` / `seed` | `docker compose -f deploy/docker-compose.prod.yml build` / `up -d` / `down` / `--profile tools run --rm seed` | root |
| `clean` | remove `build/` and `bin/` (Task built-in `rm -rf`) | root |

- [ ] **Step 10: Delete** `Makefile` and its `.gitattributes` line.
- [ ] **Step 11: Verify in PowerShell:** `task --list` shows every task above; `task check` → PASS; `task server:test-integration-fast` → PASS; `task build` → `build/open-pos.exe` exists; run it with `apps/server/.env` values and `GET /` returns the SPA `index.html`, `GET /health` → 200; run `task build` again after touching a web file → no stale asset files in `apps/server/internal/webui/dist`; `task codegen` → `git status --porcelain` shows no changes; `task server:run` + `task seed` → seed succeeds and a seeded product image is served from `/media/...` (Review Focus 3).
- [ ] **Step 12: Commit** `build: replace Makefile with Taskfile, move compose to deploy/`.

### Task 4: Docker image and CI

**Files:**
- Move (`git mv`): `Dockerfile` → `apps/server/Dockerfile`
- Modify: `apps/server/Dockerfile`, `.dockerignore`, `.github/workflows/ci.yml`

**Interfaces:**
- Consumes: workspace root `package.json` + `bun.lock` (Task 2), compose `build` paths (Task 3).

- [ ] **Step 1: Dockerfile** (context = repo root). Web stage: copy `package.json`, `bun.lock`, `apps/web/package.json`; `bun install --frozen-lockfile`; copy `apps/web/`; `bun run --cwd apps/web build`. Go stage: `WORKDIR /build/apps/server`, copy `apps/server/go.mod` + `go.sum`, `go mod download`, copy `apps/server/`, copy web stage `apps/web/dist` → `./internal/webui/dist`, same `go build -trimpath -ldflags="-s -w" -o /build/bin/open-pos ./cmd/api`. Runtime stage unchanged.
- [ ] **Step 2: `.dockerignore`:** `web/node_modules/` → `**/node_modules/`; `web/dist/` → `apps/web/dist/`; `data/media/catalog/` → `apps/server/data/`; keep the rest.
- [ ] **Step 3: CI.** Go jobs (`unit`, `integration`, `lint`) get `defaults.run.working-directory: apps/server`; `setup-go` gets `cache-dependency-path: apps/server/go.sum`; golangci-lint action gets `working-directory: apps/server`; Codecov `files:` → `./apps/server/coverage-*.out`. Commands otherwise unchanged.
- [ ] **Step 4: Verify:** `task prod:build` → image builds; with a throwaway `deploy/.env` from the example, `task prod:up` then `curl http://127.0.0.1:8088/health` → `"healthy"` and `curl http://127.0.0.1:8088/` → SPA HTML; `task prod:down`; delete the throwaway `deploy/.env`. CI is verified when the PR opens.
- [ ] **Step 5: Commit** `ci: build and test from apps/server`.

### Task 5: Docs and leftovers

**Files:**
- Move (`git mv`): `design-system/` → `docs/design-system/`
- Modify: `README.md`, `apps/web/README.md`

- [ ] **Step 1: README.** Layout tree matches spec §3.1; every `make <x>` → its `task` name from Task 3; `go run ./cmd/api` → `task server:run`; Prerequisites add Task (`winget install Task.Task` or `go install github.com/go-task/task/v3/cmd/task@latest`); paths `cmd/api`, `internal/...`, `web/` → `apps/server/...`, `apps/web/`; local `.env` lives in `apps/server/` (copy `.env.example`), prod `.env` in `deploy/`; one line on moving an existing root `data/media` to `apps/server/data/media`; `docker compose ...` commands get `-f deploy/docker-compose.yml`. `apps/web/README.md`: same path/command updates.
- [ ] **Step 2: Leftover sweep:** `git grep -nE "\bmake (run|build|test|dev-seed|docker|swagger|sqlc)|cmd/api|\bweb/(src|dist)" -- ':!docs/superpowers' ':!docs/backlog' ':!.agents' ':!.superpowers'` → every hit is a correct new path or intentional.
- [ ] **Step 3: Verify the root** contains only: `apps/ deploy/ docs/ scripts/ resources/ spec/ .github/`, tooling dot-dirs, `Taskfile.yml package.json bun.lock go.work(.sum) README.md AGENTS.md CONTEXT.md ROADMAP.md codecov.yml codegraph.json skills-lock.json opencode.jsonc` and dotfiles (`git ls-files | cut -d/ -f1 | sort -u`).
- [ ] **Step 4: Final full check:** `task check`, `task server:test-integration`, `task build` → all green.
- [ ] **Step 5: Commit** `docs: update paths and commands for the apps/ layout`. Then open one PR from `refactor/monorepo-layout`.
