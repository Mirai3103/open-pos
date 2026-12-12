# React + TypeScript + Vite

This app lives in `apps/web/` of the Open POS monorepo and is a **bun workspace**
(`workspaces: ["apps/web"]` in the root `package.json`, one `bun.lock` at the repo root).
Install dependencies with `bun install` anywhere in the repo.

Commands, from the repo root (or `bun run <script>` inside `apps/web/`):

| Task | Script | What it does |
| :--- | :--- | :--- |
| `task web:dev` | `bun run dev` | Vite dev server on http://localhost:5173, proxying `/api`, `/swagger`, `/media`, `/health` to the server on :8080 |
| `task web:build` | `bun run build` | Type-check and build into `apps/web/dist` |
| `task web:test` | `bun run test` | Unit tests |
| `task web:lint` | `bun run lint` | Oxlint |
| `task web:codegen` | `bun run codegen` | Regenerate the typed API client (`src/api/generated`) from `../server/api/openapi/swagger.yaml` |

`task build` (repo root) builds this app and embeds it in the Go binary: the build
output is copied into `apps/server/internal/webui/dist` before `go build`.

This template provides a minimal setup to get React working in Vite with HMR and some Oxlint rules.

Currently, two official plugins are available:

- [@vitejs/plugin-react](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react) uses [Oxc](https://oxc.rs)
- [@vitejs/plugin-react-swc](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react-swc) uses [SWC](https://swc.rs/)

## React Compiler

The React Compiler is enabled on this template. See [this documentation](https://react.dev/learn/react-compiler) for more information.

Note: This will impact Vite dev & build performances.
You can also try [the experimental native React Compiler support in plugin-react](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react/README.md#rust-react-compiler) by using `compiler: true` in the plugin options instead of using the Babel plugin.

## Expanding the Oxlint configuration

If you are developing a production application, we recommend enabling type-aware lint rules by installing `oxlint-tsgolint` and editing `.oxlintrc.json`:

```json
{
  "$schema": "./node_modules/oxlint/configuration_schema.json",
  "plugins": ["react", "typescript", "oxc"],
  "options": {
    "typeAware": true
  },
  "rules": {
    "react/rules-of-hooks": "error",
    "react/only-export-components": ["warn", { "allowConstantExport": true }]
  }
}
```

See the [Oxlint rules documentation](https://oxc.rs/docs/guide/usage/linter/rules) for the full list of rules and categories.
