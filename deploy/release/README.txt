Open POS - Single Binary Release Package
==========================================

Contents
--------
- open-pos (or open-pos.exe) : Standalone POS server + embedded Staff & Guest web apps
- .env.example                : Sample production environment configuration

Quick Start
-----------
1. Ensure PostgreSQL 18 is running and create a database/user for Open POS.
2. Copy .env.example to .env next to the binary and set:
   - APP_ENV=production
   - BIND_HOST=0.0.0.0        (to accept LAN connections; use 127.0.0.1 for local-only)
   - DATABASE_URL=...         (your PostgreSQL 18 connection string)
   - STAFF_LAN_URL=...        (e.g. http://192.168.1.50:8080 for Local Access QR)
3. Verify the binary version:
     ./open-pos --version
4. Start the server (migrations run automatically on startup):
     ./open-pos
5. Verify health:
     GET http://<host>:<port>/health
     Expect HTTP 200 with {"status":"healthy","database":"up","version":"..."}
6. First-run manager bootstrap:
     POST http://<host>:<port>/api/v1/auth/bootstrap
     Body: {"display_name":"Store Manager","login_code":"MGR01","pin":"123456"}
   Then sign in via the web UI or POST /api/v1/auth/sign-in.
7. Staff LAN devices & Desktop app:
   - Phone/tablet browsers on the same LAN can scan the Local Access QR in Settings
     (requires STAFF_LAN_URL to be configured).
   - Windows Desktop app: install via the Windows installer, then enter the server
     URL (e.g. http://192.168.1.50:8080) on first launch.

Full documentation: docs/operations/deployment.md
