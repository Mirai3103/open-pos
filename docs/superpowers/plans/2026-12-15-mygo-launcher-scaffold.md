# MyGo Windows Launcher Scaffold Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Scaffold a clean, verified Go Native UI Windows desktop launcher project at `apps/launcher` using MyGo `v1.0.0-beta.13`, wired into the `pos-cafe` monorepo (`go.work`, `Taskfile.yml`, `.gitignore`, root `mygo-skills`) with `apps/launcher/AGENTS.md` enforcing docs and source-code lookup before writing Native UI.

**Architecture:** Use `mygo init -template native` to generate the official pure-Go Native UI starter (`main.go`, `main_test.go`, `mygo.json`, `resources/icon.png`, `go.mod` with `tool github.com/egoist/mygo/cmd/mygo`), pin `mygo-automation` as a Go `tool` directive, add build-tagged `automation_e2e.go` (`//go:build e2e`) for opt-in `plugins/automation`, and integrate `apps/launcher` into the monorepo without prematurely introducing launcher business logic (deferred to Phase 2+).

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), MyGo `github.com/egoist/mygo@v1.0.0-beta.13` (Native UI on Direct3D 11 / WARP for Windows; built-in Go plugins `automation`, `preferences`, `loading`, `glass`, `updater`), Task (`Taskfile.yml`), Windows PowerShell 5.1.

**Spec:** `docs/superpowers/specs/2026-12-15-mygo-launcher-scaffold-design.md`

## Global Constraints

- MyGo version pinned to `v1.0.0-beta.13` across `apps/launcher/go.mod` and CLI invocations.
- Go module path: `github.com/Mirai3103/open-pos/apps/launcher`.
- App metadata in `apps/launcher/mygo.json`: `name: "Open POS Launcher"`, `identifier: "com.openpos.launcher"`, `version: "0.0.1"`, `out: "build"` (Windows desktop target; omit unused mobile-only keys).
- Pure Go Native UI (`-template native`): no WebView2, no Bun/Node frontend, no CGO.
- Keep `main.go` as the clean official native starter window; do not implement XAMPP/Laragon service management or Spotlight panel UI in this phase.
- Pre-selected official Go plugins (`automation`, `preferences`, `loading`, `glass`, `updater`) all live inside `github.com/egoist/mygo`; only `plugins/automation` is wired in code now behind `//go:build e2e`.
- Install `mygo-skills` at the repository root (`.agents/skills/mygo-skills/` and `.claude/skills/mygo-skills/`); do not keep duplicate copies under `apps/launcher/.agents` or `apps/launcher/.claude`.
- Do not modify `apps/desktop`, `apps/server`, `apps/web`, or `apps/guest` source code (only verify `apps/desktop` and `apps/server` remain green after updating `go.work`).
- Commit only task-scoped files (leave any pre-existing dirty/untracked user files such as `skills-lock.json`, `.stitch/`, `.superpowers/` untouched).

---

### Task 1: Scaffold `apps/launcher` with MyGo Native UI Template, Tools & E2E Automation

**Files:**
- Create: `apps/launcher/go.mod` (via `mygo init` + `go get -tool`)
- Create: `apps/launcher/go.sum` (via `mygo init` + `go mod tidy`)
- Create: `apps/launcher/main.go` (via `mygo init`)
- Create: `apps/launcher/main_test.go` (via `mygo init`)
- Create: `apps/launcher/mygo.json` (via `mygo init`, then updated to Open POS Windows metadata)
- Create: `apps/launcher/.gitignore` (via `mygo init`)
- Create: `apps/launcher/resources/icon.png` (via `mygo init`)
- Create: `apps/launcher/automation_e2e.go`

**Interfaces:**
- Consumes: Go 1.27 toolchain and `github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`.
- Produces: Buildable, tested Go module `github.com/Mirai3103/open-pos/apps/launcher` exposing `go tool mygo`, `go tool mygo-automation`, `//go:build e2e` automation opt-in, and `ui.NewTester` unit test.

- [ ] **Step 1: Run `mygo init -template native` to scaffold `apps/launcher`**

Run from repo root (`E:\Code\pos-cafe`):
```powershell
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 init -template native -name "Open POS Launcher" -module github.com/Mirai3103/open-pos/apps/launcher apps/launcher
```
Expected: Creates `apps/launcher/` with `go.mod`, `go.sum`, `main.go`, `main_test.go`, `mygo.json`, `.gitignore`, `resources/icon.png`, and starter `.agents`/`.claude` skill directories.

- [ ] **Step 2: Remove duplicate app-local skill copies (will be installed at repo root in Task 2)**

Run from repo root (`E:\Code\pos-cafe`):
```powershell
Remove-Item -Recurse -Force apps/launcher/.agents, apps/launcher/.claude -ErrorAction SilentlyContinue
Get-ChildItem -Force apps/launcher | Select-Object Name, Mode
```
Expected: `apps/launcher/.agents` and `apps/launcher/.claude` do not exist; `go.mod`, `main.go`, `main_test.go`, `mygo.json`, `resources` are present.

- [ ] **Step 3: Normalize `apps/launcher/mygo.json` for Open POS Windows launcher**

Overwrite `apps/launcher/mygo.json` with:
```json
{
  "name": "Open POS Launcher",
  "identifier": "com.openpos.launcher",
  "version": "0.0.1",
  "out": "build"
}
```

- [ ] **Step 4: Pin `mygo-automation` CLI as a Go `tool` directive in `apps/launcher/go.mod`**

Run:
```powershell
Push-Location apps/launcher
go get -tool github.com/egoist/mygo/plugins/automation/cmd/mygo-automation@v1.0.0-beta.13
Pop-Location
```
Expected: `apps/launcher/go.mod` contains both `tool github.com/egoist/mygo/cmd/mygo` and `tool github.com/egoist/mygo/plugins/automation/cmd/mygo-automation`.

- [ ] **Step 5: Add build-tagged E2E automation opt-in file `apps/launcher/automation_e2e.go`**

Create `apps/launcher/automation_e2e.go`:
```go
//go:build e2e

package main

import _ "github.com/egoist/mygo/plugins/automation"
```

- [ ] **Step 6: Verify `apps/launcher/main_test.go` includes `tt.Untracked()` and run tests, vet, builds, and doctor**

Read `apps/launcher/main_test.go` and confirm it uses `ui.NewTester` and fails if `len(tt.Untracked()) > 0` (if absent, add the `tt.Untracked()` assertion). Then run:
```powershell
Push-Location apps/launcher
go mod tidy
go test -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go tool mygo vet
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go build -o build/open-pos-launcher.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go build -tags e2e -o build/open-pos-launcher-e2e.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go tool mygo doctor
Pop-Location
```
Expected:
- `go test -v ./...` passes (`PASS`).
- `go tool mygo vet` exits 0 with zero warnings.
- Both `build/open-pos-launcher.exe` and `build/open-pos-launcher-e2e.exe` build with exit code 0.
- `go tool mygo doctor` reports toolchain status cleanly.

- [ ] **Step 7: Clean temporary build binaries and commit Task 1**

Run:
```powershell
Remove-Item -Recurse -Force apps/launcher/build -ErrorAction SilentlyContinue
git add apps/launcher/.gitignore apps/launcher/automation_e2e.go apps/launcher/go.mod apps/launcher/go.sum apps/launcher/main.go apps/launcher/main_test.go apps/launcher/mygo.json apps/launcher/resources/icon.png
git commit -m "feat(launcher): scaffold MyGo Native UI app with pinned CLI tools and e2e automation"
```
Expected: Clean commit containing only `apps/launcher/` scaffold files.

---

### Task 2: Integrate `apps/launcher` into Monorepo (`go.work`, `Taskfile.yml`, `.gitignore`, Root `mygo-skills`)

**Files:**
- Modify: `go.work`
- Modify: `go.work.sum` (if updated by `go work sync`)
- Create: `apps/launcher/Taskfile.yml`
- Modify: `Taskfile.yml`
- Modify: `.gitignore`
- Create: `.agents/skills/mygo-skills/SKILL.md` (via `go tool mygo install-skills`)
- Create: `.claude/skills/mygo-skills/SKILL.md` (via `go tool mygo install-skills`)

**Interfaces:**
- Consumes: `apps/launcher/go.mod` and `go tool mygo` from Task 1.
- Produces: Workspace-wide Go resolution (`go.work`), `task launcher:*` commands, `.mygo/` ignore rule, and root-level `mygo-skills` agent skills.

- [ ] **Step 1: Add `./apps/launcher` to root `go.work`**

Edit `go.work` so it reads:
```go
go 1.27.0

toolchain go1.27.1

use (
	./apps/desktop
	./apps/launcher
	./apps/server
)
```

Run `go work sync` from repo root to keep workspace dependency versions synchronized:
```powershell
go work sync
```
Expected: Exits 0 without error. Inspect `git diff go.work go.work.sum apps/desktop/go.mod apps/server/go.mod` — note whether `go work sync` touched `apps/desktop/go.mod` or `apps/server/go.mod` (if any module versions updated, verify both modules in Step 6).

- [ ] **Step 2: Create `apps/launcher/Taskfile.yml`**

Create `apps/launcher/Taskfile.yml`:
```yaml
version: '3'

tasks:
  dev:
    desc: Run Open POS Launcher in development mode with live reload
    cmds:
      - go tool mygo dev

  build:
    desc: Package Open POS Launcher for Windows
    cmds:
      - go tool mygo build

  build:e2e:
    desc: Build Open POS Launcher with the automation plugin enabled for E2E/agent driving
    cmds:
      - go build -tags e2e -o build/open-pos-launcher-e2e.exe .

  test:
    desc: Run launcher unit tests (including ui.NewTester view tests)
    cmds:
      - go test -v ./...

  vet:
    desc: Run go vet and MyGo 1.0 Native UI static checks
    cmds:
      - go tool mygo vet

  doctor:
    desc: Check host toolchain readiness for MyGo
    cmds:
      - go tool mygo doctor
```

- [ ] **Step 3: Include `launcher:` in root `Taskfile.yml`**

Edit `Taskfile.yml` under `includes:` to add `launcher`:
```yaml
includes:
  server:
    taskfile: apps/server
    dir: apps/server
  web:
    taskfile: apps/web
    dir: apps/web
  guest:
    taskfile: apps/guest
    dir: apps/guest
  desktop:
    taskfile: apps/desktop
    dir: apps/desktop
  launcher:
    taskfile: apps/launcher
    dir: apps/launcher
```

- [ ] **Step 4: Add `.mygo/` to root `.gitignore`**

Edit `.gitignore` under `# Binaries` to add `.mygo/`:
```gitignore
# Binaries
bin/
build/
.mygo/
```

- [ ] **Step 5: Install `mygo-skills` at the repository root**

Run:
```powershell
Push-Location apps/launcher
go tool mygo install-skills ../..
Pop-Location
Test-Path .agents/skills/mygo-skills/SKILL.md
Test-Path .claude/skills/mygo-skills/SKILL.md
```
Expected: Both `Test-Path` checks print `True`.

- [ ] **Step 6: Verify Taskfile wiring and `go.work` regression checks**

Run:
```powershell
task launcher:test
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
task launcher:vet
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Push-Location apps/desktop
go test ./...
$desktopCode = $LASTEXITCODE
Pop-Location
if ($desktopCode -ne 0) { exit $desktopCode }
Push-Location apps/server
go vet ./...
$serverCode = $LASTEXITCODE
Pop-Location
if ($serverCode -ne 0) { exit $serverCode }
```
Expected: `task launcher:test`, `task launcher:vet`, `apps/desktop` `go test ./...`, and `apps/server` `go vet ./...` all exit 0.

- [ ] **Step 7: Commit Task 2**

Run (include `go.work.sum` and any `go.mod`/`go.sum` updated by `go work sync` only if modified):
```powershell
git add go.work Taskfile.yml .gitignore apps/launcher/Taskfile.yml .agents/skills/mygo-skills .claude/skills/mygo-skills
if ((git status --porcelain go.work.sum) -ne "") { git add go.work.sum }
git commit -m "chore(launcher): integrate apps/launcher into go.work, Taskfile, and root mygo-skills"
```
Expected: Clean commit for monorepo integration.

---

### Task 3: Write `apps/launcher/AGENTS.md` and Run Full Spec Verification

**Files:**
- Create: `apps/launcher/AGENTS.md`

**Interfaces:**
- Consumes: Pinned `github.com/egoist/mygo@v1.0.0-beta.13`, `apps/launcher/Taskfile.yml`, `automation_e2e.go`, and root `mygo-skills` from Tasks 1-2.
- Produces: Authoritative `apps/launcher/AGENTS.md` and full verified scaffold.

- [ ] **Step 1: Write `apps/launcher/AGENTS.md`**

Create `apps/launcher/AGENTS.md`:
```markdown
# apps/launcher — agent guide

MyGo **v1.0** (pinned `v1.0.0-beta.13`) **Native UI** Windows desktop launcher
(XAMPP / Laragon-style control panel) for Open POS. Read this before changing
anything here.

## What this app is

A pure-Go desktop application whose UI is drawn directly on the GPU via
`github.com/egoist/mygo/ui` (Direct3D 11 on Windows, with WARP software fallback).
It has **no web frontend**, **no WebView2**, **no Bun/Node**, and **no CGO**
(`CGO_ENABLED=0`).

Current state: clean scaffold only. Functional launcher features (starting and
stopping local Open POS services, status indicators, logs, tray controls,
settings) belong to subsequent phases.

## Mandatory lookup workflow (before coding Native UI)

Do **not** guess MyGo widget signatures, style attributes, or lifecycle rules
from memory or pre-1.0 snippets. MyGo 1.0 replaced immediate-mode UI with a
**retained, signal-based UI** where each view runs once on mount.

Before writing or modifying Native UI code, consult these three sources in order:

1. **Online LLM docs index**:
   - **https://mygo.run/llms.txt** — index of every Markdown doc page
     (`docs/ui/*.md`, `docs/windows.md`, `docs/menus.md`, `docs/native.md`,
     `docs/plugins/*.md`).
   - **https://mygo.run/llms-full.txt** — full concatenated Markdown documentation.
2. **Version-matched built-in CLI guides** (always matches the version pinned in `go.mod`):
   ```powershell
   cd apps/launcher
   go tool mygo skills
   go tool mygo skills get maintenance     # element lifetimes, stable identity, threading, testing, upgrades
   go tool mygo skills get automation      # driving the running app with mygo-automation
   go tool mygo skills get native-modules  # only if adding custom native modules
   ```
   The root-installed `mygo-skills` skill (`.agents/skills/mygo-skills/` and
   `.claude/skills/mygo-skills/`) points to these same CLI guides.
3. **Local Go module source code (ground truth for exact APIs)**:
   Locate the pinned module directory in the Go module cache and read the real
   source files and examples directly:
   ```powershell
   cd apps/launcher
   go list -m -f '{{.Dir}}' github.com/egoist/mygo
   ```
   Key directories inside that module root:
   - `ui/` — retained elements, signals (`Signal`, `Memo`, `Watch`, `Effect`), widgets, `ui.NewTester`
   - `style/` — flexbox/grid/visual style attributes (usually imported as `s "github.com/egoist/mygo/style"`)
   - `plugins/preferences/` — JSON settings persistence (`preferences.Get` / `preferences.Set`)
   - `plugins/loading/` — 29 Native UI loading indicators
   - `plugins/glass/` — shader-based blur and Liquid Glass effects
   - `plugins/updater/` — Sparkle-style Native UI auto-update window
   - `plugins/automation/` — E2E / agent UI automation server and `mygo-automation` CLI
   - `docs/ui/` — per-widget Markdown reference bundled with the pinned version
   - `examples/` — complete reference apps matching this exact version

## Layout

| Path | What |
| --- | --- |
| `main.go` | Application entry point, window creation, and Native UI view. |
| `main_test.go` | Headless view tests using `ui.NewTester` (including `tt.Untracked()`). |
| `automation_e2e.go` | `//go:build e2e` opt-in blank import of `plugins/automation`; excluded from release builds. |
| `mygo.json` | App metadata (`Open POS Launcher`, `com.openpos.launcher`, output dir `build`). |
| `resources/icon.png` | 1024x1024 source icon used by `mygo dev` and `mygo build`. |
| `Taskfile.yml` | Local tasks exposed as `launcher:*` from the repo root Taskfile. |

## Commands

Run from the repo root (or `cd apps/launcher` for direct `go` commands):

```powershell
task launcher:dev         # go tool mygo dev (live reload on .go / mygo.json / resources changes)
task launcher:build       # go tool mygo build (packages Windows app into apps/launcher/build/)
task launcher:build:e2e   # go build -tags e2e -o build/open-pos-launcher-e2e.exe .
task launcher:test        # go test -v ./...
task launcher:vet         # go tool mygo vet (go vet + MyGo 1.0 Native UI checks)
task launcher:doctor      # go tool mygo doctor (host environment check)
```

Driving a built E2E binary with `mygo-automation` (PowerShell):

```powershell
cd apps/launcher
go build -tags e2e -o build/open-pos-launcher-e2e.exe .
$env:MYGO_AUTOMATION = "$env:TEMP\open-pos-launcher.sock"
Start-Process .\build\open-pos-launcher-e2e.exe
go tool mygo-automation open --socket $env:MYGO_AUTOMATION
```

## Pre-selected Go plugins

All five pre-selected plugins are subpackages of `github.com/egoist/mygo` (pure
Go, no npm package, no `mygo.Use` registration required for Native UI):

| Plugin | Import path | Notes |
| --- | --- | --- |
| Automation | `github.com/egoist/mygo/plugins/automation` | Wired via `automation_e2e.go` (`//go:build e2e`); list/act/screenshot running UI via `go tool mygo-automation`. |
| Preferences | `github.com/egoist/mygo/plugins/preferences` | Thread-safe JSON settings in `mygo.PathUserData` (`preferences.Get`, `preferences.Set`, `preferences.Delete`). |
| Loading | `github.com/egoist/mygo/plugins/loading` | 29 Native UI animated loading indicators. |
| Glass | `github.com/egoist/mygo/plugins/glass` | GPU/CPU shader blur, scroll edges, and Liquid Glass surfaces. |
| Updater | `github.com/egoist/mygo/plugins/updater` | Native UI update window (Sparkle-style) without a webview. |

## Native UI rules

- **MyGo 1.0 retained model:** a view function runs once when mounted. Read signals only inside reactive bindings (`ui.Bind`, `s.Dynamic`, `ui.Watch`, `ui.NewMemo`), never bare in the view body.
- **No elements outside views:** never construct UI elements inside event handlers, goroutines, `init()`, or package globals.
- **Background work -> `Window.Update`:** service/process polling, HTTP health checks, and file I/O must run in goroutines and push signal mutations back to the main UI thread via `win.Update(func() { ... })`.
- **Always run `go tool mygo vet`:** catches untracked signal reads, off-thread signal writes, and unstable `For` keys statically.
- **Always test views with `ui.NewTester`:** keep view tests fast and headless in `*_test.go`, and assert `len(tt.Untracked()) == 0` in every view test.
```

- [ ] **Step 2: Run full end-to-end verification checklist from the spec**

Run:
```powershell
Push-Location apps/launcher
go test -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go tool mygo vet
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go build -o build/open-pos-launcher.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go build -tags e2e -o build/open-pos-launcher-e2e.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go tool mygo doctor
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go tool mygo skills
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$modDir = go list -m -f '{{.Dir}}' github.com/egoist/mygo
Write-Output "MYGO_MODULE_DIR=$modDir"
if (-not (Test-Path "$modDir\ui")) { Write-Error "Missing ui/ in module cache"; exit 1 }
Remove-Item -Recurse -Force build -ErrorAction SilentlyContinue
Pop-Location
Push-Location apps/desktop
go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Pop-Location
Push-Location apps/server
go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Pop-Location
```
Expected: Every single command exits 0, `MYGO_MODULE_DIR` resolves to the cached `github.com/egoist/mygo@v1.0.0-beta.13` directory containing `ui/`.

- [ ] **Step 3: Commit Task 3**

Run:
```powershell
git add apps/launcher/AGENTS.md
git commit -m "docs(launcher): add AGENTS.md with mandatory MyGo docs and source lookup workflow"
```
Expected: Clean commit with `apps/launcher/AGENTS.md`; `git status --short` shows no unexpected files added by our tasks.
