# Open POS Deployment & Operations Guide

Open POS ships as a single Go server binary (`open-pos`) with both the staff POS SPA (`/`) and guest QR ordering SPA (`/guest/`) embedded, backed by PostgreSQL 18, plus an optional Windows Desktop client (`pos-desktop`).

---

## 1. Runtime Environment Variables

The server reads OS environment variables first and falls back to the first `.env` file found in:

1. Current working directory (`./.env`)
2. Directory containing the `open-pos` executable (`<exe-dir>/.env`)

Existing OS environment variables are never overwritten by `.env`.

| Variable | Default | Required in `production` | Notes |
| --- | --- | --- | --- |
| `APP_ENV` | `development` | Recommended (`production`) | One of `development`, `production`, `test`. In `production`, `/swagger/*` is disabled and `DATABASE_URL` has no default. |
| `BIND_HOST` | `127.0.0.1` | No | Valid IP address or `localhost`. Set to `0.0.0.0` to accept LAN traffic. |
| `PORT` | `8080` | No | TCP port (`1`-`65535`). |
| `DATABASE_URL` | Dev URL (empty in `production`) | **Yes** | PostgreSQL 18 DSN, e.g. `postgres://cafe_pos:secret@127.0.0.1:5432/cafe_pos?sslmode=disable`. |
| `MEDIA_DIR` | `./data/media` | No | Directory for uploaded catalog images served under `/media`. |
| `STAFF_LAN_URL` | `""` | No | Stable `http://` or `https://` LAN URL (no credentials, query, or fragment) served to signed-in staff via `GET /api/v1/system/local-access` for the Local Access QR. |
| `CORS_ALLOWED_ORIGINS` | `*` in non-prod, empty in `production` | No | Comma-separated `http(s)://host[:port]` origins. Wildcard `*` is **rejected** in `production`. Leave empty when using same-origin web SPAs or the Desktop app proxy. |
| `TRUSTED_PROXIES` | Empty | No | Comma-separated IP addresses or CIDR ranges of the reverse proxies or tunnels in front of the server, for example `127.0.0.1,::1` when it runs on the same machine. Their `X-Forwarded-For` then identifies each client for the sign-in and guest rate limits; when it is empty, everyone behind the proxy shares one limit. In Docker, use the address the container sees, usually the network gateway. List only proxies you run, and make sure clients cannot reach the server from those addresses directly. The Launcher keeps this line when it rewrites `.env`. |
| `HTTP_READ_TIMEOUT` | `15s` | No | Positive Go duration (`time.ParseDuration`). |
| `HTTP_WRITE_TIMEOUT` | `15s` | No | Positive Go duration. |
| `HTTP_IDLE_TIMEOUT` | `60s` | No | Positive Go duration. |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | No | Positive Go duration. |

---

## 2. Deployment Options

### Option A: Single Binary Release

1. Provision PostgreSQL 18 (local or dedicated host).
2. Unpack the release archive (see `deploy/release/README.txt`) and copy `deploy/release/.env.example` to `.env` alongside `open-pos`.
3. Fill in `DATABASE_URL`, set `APP_ENV=production`, set `BIND_HOST=0.0.0.0` for LAN access, and configure `STAFF_LAN_URL` (for example `http://192.168.1.50:8080`).
4. Verify the binary build metadata before starting:
   ```sh
   ./open-pos --version
   ```
5. Start the server (embedded SQL migrations run automatically on startup):
   ```sh
   ./open-pos
   ```

### Option B: Docker Compose (`deploy/docker-compose.prod.yml`)

1. Copy `deploy/.env.prod.example` to `deploy/.env`.
2. Set a strong `POSTGRES_PASSWORD`.
3. To expose the server on the LAN, set `APP_HOST_BIND=0.0.0.0` and `STAFF_LAN_URL=http://<host-lan-ip>:<APP_PORT>` in `deploy/.env` (inside the container, `BIND_HOST` is already set to `0.0.0.0` on port `8080`).
4. Leave `CORS_ALLOWED_ORIGINS=` empty unless an external browser origin requires cross-origin access.
5. Build and start:
   ```sh
   task prod:build
   task prod:up
   ```

---

## 3. Verification & Health Checks

- **CLI version:**
  ```sh
  open-pos --version
  # open-pos <version> (commit <sha>, built <timestamp>)
  ```
- **HTTP health & readiness:**
  ```sh
  curl http://127.0.0.1:8080/health
  ```
  Returns HTTP `200` with:
  ```json
  {
    "status": "healthy",
    "database": "up",
    "version": "<version>",
    "time": "2026-12-14T00:00:00Z"
  }
  ```
  Returns HTTP `503` (`"status": "unhealthy"`, `"database": "down"`) if the database ping fails.
- **Production hardening checks:**
  - `GET /swagger/index.html` returns `404` when `APP_ENV=production`.
  - `GET /_desktop/config` returns `404` on the server (desktop endpoints exist only inside the desktop shell).

---

## 4. First-Run Bootstrap & Sign-In

On an empty database, create the initial manager account via `POST /api/v1/auth/bootstrap`:

```sh
curl -X POST http://127.0.0.1:8080/api/v1/auth/bootstrap \
  -H "Content-Type: application/json" \
  -d '{"display_name":"Store Manager","login_code":"MGR01","pin":"123456"}'
```

- Returns `201 Created` on first setup, or `409 Conflict` if a manager already exists.
- Sign in via the web/desktop UI or API (`POST /api/v1/auth/sign-in` with `{"login_code":"MGR01","pin":"123456"}`).

---

## 5. Local Access QR (Staff LAN Tablets & Phones)

1. Assign the server host a static/reserved LAN IP (e.g. `192.168.1.50`).
2. Set `BIND_HOST=0.0.0.0` (or `APP_HOST_BIND=0.0.0.0` in Docker) and `STAFF_LAN_URL=http://192.168.1.50:8080`.
3. Ensure the host firewall allows inbound TCP traffic on the configured port from the store LAN subnet.
4. Sign in on any POS client and open **Settings** (`Cài đặt`). The **Local Access QR** section queries `GET /api/v1/system/local-access` and renders a scannable QR code for staff phones/tablets on the same Wi-Fi/LAN.

---

## 6. Windows Desktop App (`pos-desktop`)

1. Run the Windows NSIS installer (`open-pos-desktop-setup_<version>_windows_amd64.exe` from GitHub Releases, or `pos-desktop-amd64-installer.exe` when built locally with `task desktop:windows:package`) on the cashier or kitchen workstation.
2. Launch **Open POS**.
3. On first launch, enter the POS server base URL (e.g. `http://192.168.1.50:8080`). The desktop shell tests `<server-url>/health` and persists the URL to the per-user configuration directory (`%APPDATA%\Open POS\config.json`).
4. All `/api`, `/media`, `/swagger`, and `/health` calls are proxied by the desktop shell to the configured server, so no `CORS_ALLOWED_ORIGINS` entry is needed for desktop terminals.
5. **Managed override:** Setting the `OPENPOS_SERVER_URL` environment variable locks the desktop app to that server URL and disables UI edits.

---

## 7. Internet Access with Cloudflare Tunnel (Windows Launcher)

The launcher can publish guest ordering to the Internet without opening a router port. Turn on **Truy cập từ Internet** on the **Mạng LAN & QR** page. `cloudflared` is downloaded the first time. Internet access works only while the launcher is open; minimized to the tray is fine.

### What is reachable

| Setting | Reachable from the Internet |
| --- | --- |
| Default | `/guest/*`, `/api/v1/guest/*`, `/media/*` |
| **Mở cả trang nhân viên (POS)** on | The staff POS and its API as well |
| Never | `/api/v1/auth/bootstrap`, `/swagger/*` |

Before opening the staff POS, update the server and the launcher together, and give managers 8-digit PINs. Wrong PINs from the Internet are limited to 5 per 15 minutes and 20 per day for each login code. The limit covers sign-in, session unlock and Manager approval together, and does not lock out terminals in the store.

### Temporary address

Leave the token empty. The launcher shows a random `https://….trycloudflare.com` address that changes on every start. Use it for trials, not for printed table QR codes.

### Fixed hostname

You need a domain managed by Cloudflare. Run these commands once on any computer with `cloudflared`, using your own hostname:

```powershell
cloudflared tunnel login
cloudflared tunnel create open-pos
cloudflared tunnel route dns open-pos order.example.com
cloudflared tunnel token open-pos
```

Paste the printed token and the hostname into the launcher and select **Lưu tên miền**. Keep the token secret: anyone who has it can answer requests for your hostname. Then use `https://order.example.com` as the address when printing table QR codes in the POS.

Not yet verified: a tunnel created in the Cloudflare dashboard. If you use one, its public hostname must point to `http://127.0.0.1:8790`, never to the POS server port, which would bypass the path filter.

### Troubleshooting

- **Port 8790 is in use:** close the other program, then turn Internet access on again.
- **Cannot reach Cloudflare:** allow outbound port 7844 (UDP and TCP).
- **Token must be entered again:** the token is encrypted for one Windows user on one computer, so it does not move with the data folder.
