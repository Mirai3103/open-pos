# Open POS desktop

Wails v3 shell around the Open POS SPA. There is no frontend of its own:
`apps/web` is the only frontend, embedded into both the Go server
(`apps/server`) and this app.

## Run

From the repo root (needs `wails3`: `go install github.com/wailsapp/wails/v3/cmd/wails3@latest`):

```
task desktop:dev     # wails3 dev: apps/web via Vite, hot reload
task desktop:build   # builds apps/web, copies it to frontend/dist, builds bin/pos-desktop
```

## How it fits together

- `frontend/dist` is the `go:embed` source. Only `.gitkeep` is checked in;
  `task desktop:build` fills it with `scripts/copy-web-dist.ts desktop`.
- The SPA calls relative URLs (`/api/v1/...`). `routes.go` proxies `/api`,
  `/media`, `/swagger` and `/health` to the Open POS server, so no CORS setup is
  needed. The server URL is `OPENPOS_SERVER_URL` (default `http://localhost:8080`).
- `routes.go` also serves `index.html` for client-side routes so reload and
  deep links work.
- `build/` is Wails' generated packaging (icons, installers). Metadata lives in
  `build/config.yml`.
