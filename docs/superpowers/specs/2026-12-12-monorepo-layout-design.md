# Design Specification: Monorepo layout (`apps/*`)

**Status:** draft (2026-12-12)
**Scope:** repository layout and build tooling only; no behaviour change

---

## 1. Purpose

The repo is one Go module at the root with a Vite SPA in `web/` and build, deploy and
codegen files scattered at the top level. More apps are planned: a **launcher** (starts
the server and configures its port and database; probably C#/.NET, no webview) and a
**desktop app** (Wails, a thin terminal client of the in-store server). Other apps may
follow. The languages are not settled.

The goal is a layout where adding an app, in any language, means adding one folder
under `apps/` and one include line in the root Taskfile, without touching the other
apps.

### Goals

1. Every app lives in `apps/<name>/` and carries what it needs to build (manifest,
   source, codegen config, its own Taskfile).
2. The repo root keeps only orchestration: Taskfile, bun workspace root, `deploy/`,
   CI, docs, shared scripts and seed resources.
3. One cross-platform task runner works on Windows (where `make` is not installed today)
   and in CI.
4. Everything that works today still works: dev run, tests (unit and integration),
   lint, vuln scan, sqlc, swagger, orval, dev seed, single-binary build with the SPA
   embedded, Docker image, compose stacks, CI.

### Non-goals

- Creating the launcher or desktop apps, or any placeholder for them.
- Extracting a reusable `server.Run` package. The launcher will start the server binary
  as a child process and pass `PORT`, `DATABASE_URL`, etc. through the environment,
  which the server already reads (`internal/platform/config`), with `/health` for
  readiness. The desktop app talks to the server over HTTP (`VITE_API_BASE_URL`).
- Shared JS packages (`packages/ui`, `packages/api-client`). They are created when a
  second app actually consumes them, not before.
- Adding a web job to CI, or changing any Go or TS behaviour.

### Anti-goals

- A refactor that leaves any current workflow broken or "to be fixed later".
- Monorepo frameworks (Turborepo, Nx). Two to four apps do not need them.
- Losing file history: moves are `git mv`.

## 2. Approaches considered

- **A. Each app self-contained under `apps/` (chosen).** The Go backend moves whole into
  `apps/server/` with its own `go.mod`; the SPA into `apps/web/`. Root is orchestration
  only. Costs: the Go module path changes (≈330 files' imports, rewritten mechanically),
  and `go:embed` cannot reach outside the module, so the SPA build is copied into the
  server tree before an embedding build.
- **B. Go stays at root, only the SPA moves to `apps/web/`.** Smallest diff, no import
  rewrite. Rejected: the root stays a mix of Go and everything else, and the server is
  the one app not under `apps/`.

The user chose A. Task runner: the user asked whether a Taskfile is needed; it is the
designer's call (see §3.4).

## 3. Design

### 3.1 Target layout

```
apps/
  server/                       Go module github.com/Mirai3103/open-pos/apps/server
    go.mod, go.sum
    .golangci.yml
    .env.example                (from root; godotenv loads .env from the working dir)
    Taskfile.yml
    Dockerfile                  (build context is the repo root)
    cmd/api/
    internal/                   (unchanged content)
      webui/                    (was web/*.go: embed.go, handler.go, handler_test.go)
        dist/.gitkeep           (SPA build is copied here; contents gitignored)
    api/openapi/                (swag output)
    sql/queries/
    sqlc.yaml
  web/                          Vite SPA (was web/, minus the .go files)
    Taskfile.yml
    package.json, orval.config.ts, vite.config.ts, ...
deploy/
  docker-compose.yml            (dev Postgres)
  docker-compose.test.yml
  docker-compose.prod.yml
  .env.prod.example
  postgres/init/                (was sql/init)
scripts/                        dev-seed.ts, seed-data.ts (unchanged location)
resources/seeds/                (unchanged)
docs/                           (design-system/ moves to docs/design-system/)
spec/  CONTEXT.md  ROADMAP.md  README.md  AGENTS.md
Taskfile.yml                    root: includes apps/*/Taskfile.yml + cross-app tasks
package.json                    bun workspace root: "workspaces": ["apps/web"]
bun.lock                        (workspace lockfile, replaces apps/web/bun.lock)
go.work                         use ./apps/server (committed; future Go apps add a line)
.dockerignore  .gitignore  .gitattributes  .editorconfig  codecov.yml  codegraph.json
```

The `Makefile` is deleted once the Taskfile covers every target.

### 3.2 Go module

- Module path becomes `github.com/Mirai3103/open-pos/apps/server`; every import of
  `github.com/Mirai3103/open-pos/...` is rewritten to the new prefix.
- Package `web` becomes `internal/webui` (import path and package name). `cmd/api`
  calls `webui.RegisterHandlers`.
- `go.work` at the root lets `go`/gopls work from the repo root and is where a future
  Wails module joins. Task and CI Go commands still run inside `apps/server`.
- `.golangci.yml` path exclusions (`api/openapi`, `internal/platform/database/sqlc`)
  stay valid because they are relative to `apps/server`.

### 3.3 SPA embedding

- `apps/web` builds to its own `dist/` as today.
- A cross-platform copy step (a few lines of bun script, called from the server's
  `build` task) replaces `apps/server/internal/webui/dist/` contents with
  `apps/web/dist/`, keeping `.gitkeep`. With only `.gitkeep` present the server still
  compiles, so `go test`, `go vet` and lint never need a web build (as today).
- The Dockerfile's web stage builds `apps/web`; the Go stage copies its `dist` into
  `apps/server/internal/webui/dist`.

### 3.4 Task runner: Taskfile (go-task)

Designer's call: Taskfile instead of Make.

- `make` is not installed on the main dev machine (Windows); `task` is a single binary
  that runs the same on Windows, Linux and CI.
- Per-app Taskfiles plus root `includes:` match "one folder per app": the C# launcher
  will bring `apps/launcher/Taskfile.yml` with `dotnet` tasks and one include line.
- Root namespaces: `task server:test`, `task web:dev`, `task build` (web build, copy,
  server build), `task db:up` / `db:down` / `db:wait`, `task seed`, `task prod:*`.
- Every current Make target has a Taskfile equivalent with the same behaviour
  (including `TEST_DATABASE_URL`, `GOLANGCI_VERSION`, `GOVULNCHECK_VERSION` defaults and
  `-count=1` on integration runs). `check` = fmt, vet, lint, test.
- Shell-specific bits in today's Makefile (`until ... pg_isready`, `mkdir -p`, `touch`)
  are rewritten so they run under Task's built-in shell interpreter on Windows.

### 3.5 Deploy and CI

- Compose files move to `deploy/`; `build.context` becomes `..`, `dockerfile` becomes
  `apps/server/Dockerfile`, `sql/init` mounts become `./postgres/init`, the seed
  service still runs `scripts/dev-seed.ts`. Root `.dockerignore` stays (context is the
  root) and its `web/` entries follow the move.
- CI Go jobs set `working-directory: apps/server` (gofmt, `go mod tidy` diff, vet,
  tests, build), `setup-go` uses `apps/server/go.mod` / `go.sum` for version and cache,
  golangci-lint action gets `working-directory: apps/server`. Coverage paths follow.
  CI keeps calling go/golangci directly rather than through Task (no new CI
  dependency).

### 3.6 Everything else that names a path

- `apps/web/orval.config.ts` input: `../server/api/openapi/swagger.yaml`.
- `scripts/dev-seed.ts` runs from the root (`bun run scripts/dev-seed.ts`); its
  `REPO_ROOT`-relative path to `resources/seeds` still holds. Its `MEDIA_DIR` default
  (`<repo>/data/media`) must follow the server's new default location
  (`<repo>/apps/server/data/media`) so seeded images land where the server serves them.
  The prod compose `seed` service mounts `..:/app:ro` (repo root) and keeps its
  explicit `MEDIA_DIR`.
- The Dockerfile web stage installs from the workspace: root `package.json` and
  `bun.lock` plus `apps/web/package.json`, then builds `apps/web`.
- `.gitignore`: `web/dist` → `apps/web/dist`, add `apps/server/internal/webui/dist/*`
  with `!.gitkeep`, `node_modules/` at any depth, `apps/server/data/`, `apps/server/.env`.
- `MEDIA_DIR` default `./data/media` is relative to the server's working dir; the
  `server:run` task runs in `apps/server`, so local media lands in
  `apps/server/data/media` (gitignored). Existing local `data/media` can be moved there
  by hand.
- `codegraph.json` excludes: `web/...` → `apps/web/...`.
- README, AGENTS.md, `apps/web/AGENTS.md`, `apps/web/README.md`: layout tree, commands
  (`make x` → `task x`), and paths. Historical specs/plans under `docs/superpowers` are
  not rewritten.

## 4. Constraints and sequencing

- Lands as one PR, one commit per step (moves first, then fixes per area), each commit
  building and testing green where practical.
- Any branch still open (e.g. the `Mirai3103/temp` worktree) will conflict with the
  moves; merge or rebase those first, or accept rebasing them afterwards with
  `git mv`-aware tooling.
- Contributors need `task` installed (`winget install Task.Task`, `go install
  github.com/go-task/task/v3/cmd/task@latest`, or the release binary); README says so.

## 5. Verification

On Windows and in CI: `task server:check`, `task server:test-integration` against the
compose Postgres, `task web:build`, `task web:test`, `task web:lint`, `task codegen`
(sqlc, swagger, orval produce no diff), `task build` produces a binary that serves the
SPA and `/api/v1`, `docker compose -f deploy/docker-compose.prod.yml build` succeeds,
`task seed` runs against a running server, CI green.

## 6. Left to the builder

Exact task names beyond those above, the copy script's location and wording, and the
order of commits.
