# Launcher: background service and Manager PIN reset

**Date:** 2026-12-26
**Status:** Approved and implemented
**Builds on:** `2026-12-17-launcher-l3b-windows-service-design.md`, `2026-12-26-launcher-cloudflare-tunnel-design.md`

## 1. Intent

Two gaps in the launcher:

1. If every Manager forgets their PIN, nobody can get back into the POS. The person at the host PC should be able to set a new one.
2. In Windows Service mode only PostgreSQL and the POS server run before sign-in. Internet access, automatic backups and automatic updates wait for someone to sign in and open the launcher. After a power cut or overnight, the host should look after itself.

**Success:** the host boots to the Windows sign-in screen; guests can order over the tunnel, backups appear on schedule, and a downloaded update is installed at night, with nobody signed in.

**Non-goals:** launcher self-update; background work in normal (non-service) mode; remote control of the host; applying updates at any other time of day; backup copies to a network drive while nobody is signed in.

**The work has failed if:**
- the launcher and the service both run a tunnel, a backup or an update at the same time;
- an automatic update stops the server while a Shift is open;
- the launcher says Internet access is off while it is still on;
- a tunnel token or PIN reaches a command line, environment variable, log, status file or backup;
- the POS server's account can change the program files that other accounts run.

## 2. Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| **A. A third Windows service (the agent) owns the tunnel, backup schedule and update schedule** | The tunnel survives opening and closing the launcher. The two processes need a shared lock. | **Chosen by the owner** |
| B. The service works only while the launcher is closed | Smaller change, but the tunnel drops, and a temporary address changes, at every hand-over. | Rejected |

Decided by the owner: approach A; automatic installation only between 03:00 and 05:00 with no open Shift, after a backup and with automatic rollback; the existing switch still turns it off; anyone who can use the launcher on the host can reset a Manager's PIN.

## 3. Manager PIN reset

### Server commands

Two one-shot flags in `open-pos.exe`, handled before the logger and web server start. They read the database address from `.env` and do not run migrations.

- `--list-managers` prints a JSON array of enabled Managers: `id`, `display_name`, `login_code`.
- `--reset-manager-pin` reads `{"staff_id": "...", "pin": "..."}` from standard input. In one transaction it checks that the target is an enabled Manager, stores the new hash, revokes all their sessions, and writes a `STAFF_PIN_RESET` audit event with no actor and `"source": "launcher"`.

The PIN rules stay those of `auth.HashPin` (4 to 8 digits). Errors go to standard error without the PIN, with exit code 1.

**Why not an HTTP endpoint:** it would be a way to reset PINs without signing in, on a port the LAN can reach.

### Launcher

Settings gets a "Đặt lại PIN Quản lý" action: choose a Manager, enter the new PIN twice, confirm. PostgreSQL is started if needed. The dialog says that the person will be signed out everywhere.

- No enabled Manager: explain it and change nothing.
- A server too old to know the flag: ask for a server update.

The history page shows these events as made by "Launcher trên máy chủ".

## 4. The agent

### Process

- Service name `<Slug>-Agent`, automatic start, same restart-on-crash policy as the other two. It runs the existing service program with `--service-host --role=agent`.
- It has no service dependency on PostgreSQL or the server. A dependency would block stopping them, and the agent already waits for healthy services.
- It runs the launcher's existing backup, update and tunnel controllers, without a window.
- It writes `logs\agent.log`, rotated and redacted like the launcher log.

### Who does the background work

In Service mode with the agent installed, the agent is the only owner of the tunnel, the backup schedule and the update schedule. The launcher does not take over when the agent is stopped; it shows "Dịch vụ nền đang dừng" with a start button.

Whoever does background work must also hold `owner.lock` for as long as it runs. This is a Windows file lock, so a crash releases it. In normal mode the launcher holds it.

### Jobs started from the launcher

"Sao lưu ngay", restore, manual update and deleting a backup still run in the launcher. Two shared file locks keep the processes apart:

- `jobs.lock`: creating, restoring or deleting a backup, applying an update, recovering an interrupted job, uninstalling.
- `stage.lock`: downloading and unpacking an update.

If the other process holds a lock, the user sees that a job is running in the background and can try again. Scheduled work waits for the next tick.

If a restore or update journal remains and `jobs.lock` is free, its owner crashed. The agent recovers it at start and on its one-minute tick. The launcher also runs recovery, under the same lock, before it starts anything, and refuses to start the server while an uncommitted journal remains.

### Settings and status

- The launcher stays the only writer of `launcher.json`. The agent checks that file and the token file every second. An invalid file is ignored, and the last good settings stay in force.
- The agent writes `runtime\agent\status.json` on change, at most once a second, and at least every 5 seconds. It holds the state of the tunnel, backups and updates, the fingerprint of the settings in force, and recent notices. It never holds secrets.
- The launcher shows this status. After 20 seconds without a new one it says the background service is not responding.
- Turning Internet access or staff access **off** is reported as done only when the agent confirms the matching fingerprint. The report must also be written after the save. After 10 seconds without confirmation the launcher shows an error and offers to stop the background service; stopping it counts only once Windows reports it stopped. If a long job of the launcher's own keeps the setting from being saved for 10 seconds, the same error says so.
- Notices such as "update installed" or "backup failed three times" appear as Windows notifications the next time the launcher is open.

## 5. Automatic installation

The agent checks for, downloads and verifies releases as the launcher does today. It installs one only when all of these hold:

- automatic installation is on;
- local time is from 03:00 up to but not including 05:00;
- the staged version is newer and has not failed before;
- the server is running and healthy (a server someone stopped stays stopped);
- the database has no `OPEN` or `CLOSING` row in `sales_shifts` (the server treats both as active). If this cannot be read, it does not install.

The Shift check runs again after the safety backup, just before the server is stopped. The existing engine then handles the backup, health check and rollback.

While an update waits for a Shift to close, the launcher shows: "Bản X đã sẵn sàng, đang chờ đóng ca." A PC that is off every night never reaches the window. The launcher keeps showing the update as ready, and the user can install it by hand.

## 6. Accounts and file access

The agent runs as its own virtual account, `NT SERVICE\<Slug>-Agent`, which has no password. PostgreSQL and the server stay on `NetworkService`.

A folder created directly under `C:\` normally lets every signed-in account, including services, change its contents. The folders below therefore stop inheriting permissions and get an explicit list. SYSTEM and Administrators always have full access. "Local user" means someone signed in at the PC (`INTERACTIVE`).

| Folder | Agent | POS server | Local user |
| --- | --- | --- | --- |
| `runtime\service` | read, run | read, run | read, run |
| `runtime\postgres` | read, run | read, run | change |
| `runtime\server`, `runtime\.tmp` | change | read, run | change |
| `runtime\tunnel` | change | none | change |
| `runtime\agent` (status, locks) | change | none | change |
| `backups` | change | none | change |

The agent also gets read access to `launcher.json`, and change access to `data` (a rollback swaps the media folder) and `logs`. On the other two services it may query, start and stop, nothing more.

**Second backup folder:** the launcher grants the agent access when the folder is chosen. If that fails, or the folder is on a network drive, the main backup still succeeds and the launcher shows that the copy failed.

**Tunnel token:** encryption is currently tied to the Windows user, so the agent could not read it. In Service mode it is encrypted for the machine, and the folder permissions keep the POS server out.

**Accepted limits:** the data folder root keeps its inherited permissions, and each save replaces `launcher.json`. Where those permissions let the POS server account write, someone who controls that account can rewrite it: open the staff POS to the Internet, turn the tunnel, backups or updates off, lower retention so the agent deletes old backups, redirect the second backup copy, or change ports and service names. The file names no program to run, and the token stays unreadable. A signed-in Windows user can replace the programs in `runtime\server` and `runtime\postgres`, which the services run. Protecting the data folder root is a possible follow-up. Someone signed in at the PC could read it, as they already can the database password. Enabling Service mode converts the token after the folder is locked down; disabling converts it back. If it cannot be converted, the user must enter it again.

## 7. Turning it on and off

- **Enable Service mode:** the existing administrator prompt also installs the agent. If any service fails to install, all are removed and the launcher returns to normal mode.
- **Already in Service mode without the agent:** the existing "update service program" action installs it, with one administrator prompt. Until then the launcher does the background work as today.
- **Disable or uninstall:** the agent is stopped and removed first, then the server, then PostgreSQL. The launcher then takes over the background work.
- `launcher.json` stores the agent's service name beside the other two.

## 8. Testing

- Unit tests: ownership and locks across two processes, crash release, settings reload, stale status, confirmation of "off", every installation condition including a Shift opened during the backup, install rollback, token conversion.
- Windows tests: effective permissions in the table above; service command lines contain no secret.
- Server integration tests: reset, revoked sessions, audit event, non-Manager and disabled targets.
- By hand on a Windows PC, with administrator rights: reboot without signing in, then check the tunnel, a backup and an update. Automated tests cannot cover this.

## 9. Left to the builder

File layout inside packages, exact wording of secondary messages, and how status is polled. Two ADRs record the decisions: one for the agent, one for the PIN reset.
