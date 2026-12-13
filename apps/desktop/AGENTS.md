# apps/desktop — agent guide

Wails **v3** (pinned `v3.1.0`) desktop shell for Open POS. Read this before
changing anything here.

## What this app is

A thin native shell around the web app. It has **no frontend of its own**:
`apps/web` is the only frontend, embedded into both the Go server
(`apps/server/internal/webui`) and this app (`frontend/dist`). Native
capabilities the browser cannot offer (receipt printer, cash drawer, ...) belong
here, in Go, exposed to the SPA through Wails bindings.

```
apps/web  ──build──▶ apps/web/dist ──copy-web-dist.ts──▶ apps/desktop/frontend/dist ──go:embed──▶ pos-desktop.exe
                                      └────────────────▶ apps/server/internal/webui/dist (server)
```

## Wails documentation

- **https://wails.io/llms.txt** — the doc index for **v3** (LLM-friendly). Start
  here: Services, bindings, events, windows, build system, Taskfile
  customization are all linked from it.
- The CLI is `wails3`, not `wails` (that is v2). v2 articles and snippets do not
  apply; check that anything you copy is v3.
- Individual `wails.io` pages sit behind a Cloudflare challenge, so `curl` or a
  plain fetch of them fails. `llms.txt` itself is fetchable. For API detail read
  the source instead: `go list -m -f '{{.Dir}}' github.com/wailsapp/wails/v3`
  (e.g. `pkg/application/application_options.go` for `Options`, `AssetOptions`).
- `wails3 generate bindings -help` and `wails3 init -help` document the CLI flags.

## Layout

| Path | What |
| --- | --- |
| `main.go` | App, window, asset server wiring. `OPENPOS_SERVER_URL` selects the server (default `http://localhost:8080`). |
| `routes.go` | Asset middleware: `serverProxy` forwards `/api`, `/media`, `/swagger`, `/health` to the server; `spaFallback` serves `index.html` for client-side routes. Tested in `routes_test.go`. |
| `frontend/dist/` | `go:embed` source. Only `.gitkeep` is tracked; filled by the build. Never edit by hand. |
| `build/` | Wails-generated packaging (icons, manifests, NSIS/MSIX, Linux, macOS, Android, iOS) and the shared Taskfiles. **Tracked on purpose**: the repo-root `.gitignore` ignores `build/`, with an explicit `!/apps/desktop/build/` exception. |
| `build/config.yml` | Product metadata and `wails3 dev` settings. After editing `info:`, run `wails3 task common:update:build-assets`. |
| `Taskfile.yml` | Entry tasks; also exposed as `desktop:*` from the root Taskfile. |

## Commands

Run from the repo root.

```
task desktop:build        # build apps/web, copy to frontend/dist, build bin/pos-desktop.exe
task desktop:dev          # wails3 dev, with apps/web's Vite dev server (not yet verified)
cd apps/desktop && go test ./...
bun test scripts/         # covers copy-web-dist.ts
```

`wails3` must be on `PATH`: `go install github.com/wailsapp/wails/v3/cmd/wails3@latest`
installs it into `$(go env GOPATH)/bin`. `wails3 doctor` checks the toolchain.

## Rules

- **Do not add a frontend here.** UI work happens in `apps/web`. If a desktop
  feature needs UI, build it there and keep it working in a plain browser too,
  because the same bundle is embedded in the server.
- **Keep `apps/web` relative-URL clean.** The SPA calls `/api/v1/...`; the proxy
  in `routes.go` makes that work in the desktop app. Do not hardcode server
  hosts in `apps/web`. If you add a server route prefix, add it to
  `serverPrefixes` in `routes.go`, to the Vite proxy in `apps/web/vite.config.ts`
  and to the server's SPA handler (`apps/server/internal/webui/handler.go`).
- **Native logic = Go services.** Put it in a struct registered via
  `application.NewService(...)` in `main.go`. Keep hardware access behind a small
  interface so it can be tested without a printer.
- **Bindings are planned, not wired yet.** Intended flow: generate TypeScript
  bindings into `apps/web` (`wails3 generate bindings -ts -i -d <dir under apps/web>`),
  gitignore the output, and have `apps/web` call them only through an adapter
  (e.g. `lib/printer.ts`) that falls back to a browser/server implementation,
  because the SPA also runs without Wails. Do not import the bindings directly in
  components. The `generate:bindings` task in `build/Taskfile.yml` still points
  at the template's `frontend/bindings` and is not a dependency of `build:frontend`.
- **Treat `build/` as generated.** Prefer changing `build/config.yml` and
  re-running `update:build-assets` over hand-editing icons, manifests or
  installer scripts. The Taskfile edits we made are in `build/Taskfile.yml`
  (`build:frontend`, `dev:frontend`); keep them when upgrading the template.

## Known issues

- **WebView2 fails to start when the `.exe` is on the `E:` drive**
  (`error creating controller with 800700aa: The requested resource is in use`).
  Reproduced with the untouched Wails scaffold, and the same binary runs from
  `C:`. It is environmental, not a code bug. When you need to run the window,
  copy `bin/pos-desktop.exe` to a `C:` path. `WEBVIEW2_USER_DATA_FOLDER` did not
  help. Unit tests and `go build` are unaffected.
- `build/android` and `build/ios` come from the template and are unused; Open POS
  targets Windows desktop. Do not extend them without being asked.
