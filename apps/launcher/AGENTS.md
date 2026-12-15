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
Remove-Item $env:MYGO_AUTOMATION -ErrorAction SilentlyContinue
Start-Process .\build\open-pos-launcher-e2e.exe
$deadline = (Get-Date).AddSeconds(10)
while (-not (Test-Path $env:MYGO_AUTOMATION) -and (Get-Date) -lt $deadline) { Start-Sleep -Milliseconds 100 }
if (-not (Test-Path $env:MYGO_AUTOMATION)) { throw "Timed out waiting for $env:MYGO_AUTOMATION" }
go tool mygo-automation open --socket $env:MYGO_AUTOMATION
```

## Pre-selected Go plugins

All five pre-selected plugins are pure-Go subpackages of `github.com/egoist/mygo` (no
npm package). Four of them (`automation` via blank import, `preferences`, `loading`,
`glass`) require no `mygo.Use` call; **`plugins/updater` requires calling
`mygo.Use(updater.Plugin)` (or `mygo.Use(updater.New(...))`) before `mygo.App.Run()`**
(otherwise `updater.MenuItem()`, `updater.CheckForUpdates()`, `updater.AutomaticChecks()`,
etc. panic and background update checks never start):

| Plugin | Import path | Notes |
| --- | --- | --- |
| Automation | `github.com/egoist/mygo/plugins/automation` | Wired via `automation_e2e.go` (`//go:build e2e`); list/act/screenshot running UI via `go tool mygo-automation`. |
| Preferences | `github.com/egoist/mygo/plugins/preferences` | Thread-safe JSON settings in `mygo.PathUserData` (`preferences.Get`, `preferences.Set`, `preferences.Delete`). |
| Loading | `github.com/egoist/mygo/plugins/loading` | 29 Native UI animated loading indicators. |
| Glass | `github.com/egoist/mygo/plugins/glass` | GPU/CPU shader blur, scroll edges, and Liquid Glass surfaces. |
| Updater | `github.com/egoist/mygo/plugins/updater` | Requires `mygo.Use(updater.Plugin)` or `mygo.Use(updater.New(...))` before `mygo.App.Run()`. Native UI update window (Sparkle-style) without a webview. |

## Native UI rules

- **MyGo 1.0 retained model:** a view function runs once when mounted. Read signals only inside reactive bindings — passing signals, memos, or `func() T` closures to element properties (e.g., `ui.Text(sig)`, `ui.Textf("%d", sig)`, `.Disabled(func() bool { ... })`, `.Style(...)`), `s.Dynamic`, structural primitives (`ui.Show`, `ui.For`, `ui.ForStore`, `ui.Dynamic`, `ui.DynamicOn`), or reactive primitives (`ui.NewMemo`, `ui.Watch`, `ui.Effect`) — never bare in the view body.
- **No elements outside views:** never construct UI elements inside event handlers, goroutines, `init()`, or package globals.
- **Background work -> UI thread:** service/process polling, HTTP health checks, and file I/O must run in goroutines and marshal signal mutations back to the main UI thread via `c := ui.Current()` before starting the goroutine and `c.Post(func() { ... })` (inside views/components where `*mygo.Window` is not in scope), or `win.Update(func() { ... })` (outside a view).
- **Always run `go tool mygo vet`:** catches untracked signal reads, off-thread signal writes, and unstable `For` keys statically.
- **Always test views with `ui.NewTester`:** keep view tests fast and headless in `*_test.go`, and assert `len(tt.Untracked()) == 0`, `len(tt.StaticEffects()) == 0`, and `len(tt.OwnedWrites()) == 0` in every view test.
