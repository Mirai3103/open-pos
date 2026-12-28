# Android POS, Part 1 — Acceptance Report

* **Date:** 2026-12-28
* **Latest automated check (review fix batch):** working tree on top of `7e1b7a10` (`testDebugUnitTest`, `lintDebug`, `assembleRelease`)
* **Manual emulator acceptance (round 2, pre-refactor UI):** `7780caec` (`fix(android): read HTTP bodies off main thread, keep picker in-tree, fix wrong unlock PIN copy`)
* **Initial acceptance commit (round 1):** `5eabfc1b` (`fix(android): cap completed sale dialog width and apply sheet insets`)
* **Spec:** [`docs/superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md`](../superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md)
* **Decision record:** ADR-103 in [`spec/decisions.md`](../../spec/decisions.md)
* **Status:** Automated checks **PASS** at the current working tree (`199` JVM unit tests, `0` lint errors / `3` known warnings, release build passes; see §1). Manual emulator acceptance **PASS** at `7780caec` (round 2, before the `defac9a3` shared-component/fullscreen refactor; screenshots and steps below are evidence for that commit only). `connectedDebugAndroidTest` and `src/androidTest` were removed in `7e1b7a10`; per `apps/android/AGENTS.md` UI verification is manual and automated coverage is JVM-only. Re-run the manual smoke checks on the refactored UI and review fix batch before final sign-off; per spec section 8, final sign-off closes on a real low-RAM tablet.

No `apps/server/` or `apps/web/` files were modified. No signing config is committed.

---

## 1. Automated Checks (current working tree on `7e1b7a10` + review fix batch)

| Command | Result | Details |
| --- | --- | --- |
| `./gradlew.bat :app:testDebugUnitTest` | **PASS** | 19 suites, **199 tests**, 0 failures, 0 errors, 0 skipped (includes review regression tests for refresh ordering, token guard, lock reconciliation, fail-closed envelope, userinfo rejection) |
| `./gradlew.bat :app:lintDebug` | **PASS** | **0 errors**, 3 warnings (`DiscouragedApi` on `sensorLandscape` in `AndroidManifest.xml:28`; false-positive English `Typos` on `"hoàn tất tất cả"`; `PluralsCandidate` on `%d trong`; see `apps/android/app/build/reports/lint-results-debug.txt`) |
| `./gradlew.bat :app:assembleRelease` | **PASS** | R8 minify + resource shrink enabled (`isMinifyEnabled = true`, `isShrinkResources = true`) |

`connectedDebugAndroidTest` / `src/androidTest` were removed in `7e1b7a10`; tests are JVM-only per `apps/android/AGENTS.md`. Round 2 at `7780caec` had previously passed 7 connected suites / 36 tests, but those suites no longer exist and are not part of the present verification.

> **Post-refactor UI verification pending:** `defac9a3` moved shared primitives into `ui/components/`, removed `tonalElevation`, and enabled sticky-immersive fullscreen; the review fix batch also changed dialog activity forwarding, picker/stepper gating, lock handling, and auth refresh cancellation. The manual screenshots and Steps 1–6 in sections 3–5 are evidence for `7780caec` only and must be repeated manually on the current build before final acceptance.

Round 1 (at `5eabfc1b`) passed 195 unit tests (35 connected Android tests then; suites later removed), 0 lint errors / 3 warnings, unsigned APK `2,714,935` bytes / signed `2,729,338` bytes.

Local signing used `zipalign -f -p 4` + `apksigner sign` from `build-tools/36.0.0` with `%USERPROFILE%\.android\debug.keystore` (`androiddebugkey`), written to the git-ignored `apps/android/app/build/outputs/apk/release/app-release-signed-local.apk`. Verified SHA-256 cert digest: `83f4f8190a8e0a80b44c773b543095445251d5fd5ad01bf88de6fa923f1462ed`.

---

## 2. Environment & Server Setup

* PostgreSQL container (`pos-cafe-db`, `postgres:18-alpine`) via Kiri WSL2 on `localhost:5432` (kept running after tests).
* Go Core POS server built from current repo (`./apps/server/cmd/api`) to scratch path, running on `127.0.0.1:8080` (`APP_ENV=development`).
* Seeded via `bun run scripts/dev-seed.ts`: 3 staff (`QL01`, `TH01`, `PB01`, PIN `1234`), 8 tables, 11 categories, 2 modifier groups, 76/76 items with images, 1 campaign (2 promotions).
* Opened Sales Shift via `POST /api/v1/shifts` (`TH01`, `opening_float_vnd = 1000000`, shift id `01a2bbba-d901-785e-9e46-92c81132e5a8`).
* Emulators:
  * `Medium_Tablet` (`emulator-5554`): Android 16 (API 36), `2560x1600`, `320 dpi`, `hw.ramSize=1907` MB (~2 GB).
  * `Medium_Phone_API_37.0` (`emulator-5556`): Android 17 (API 37), `1080x2400`.
  * `Android7_API24` (`emulator-5558`): Android 7.0 (API 24), `system-images/android-24/default/x86_64` (rev 8), `2560x1600`, `320 dpi`, `hw.ramSize=1907` MB (~2 GB).

---

## 3. Manual Acceptance Results (Signed Release Build)

| Step | Target | Status | Actual Result & Evidence |
| --- | --- | --- | --- |
| **1** | `Medium_Tablet` (API 36) | **PASS** (re-verified at `7780caec`) | **Round 2 (`7780caec`):** Cold launch `1033 ms`, connected (`127.0.0.1:8080` via `adb reverse`), signed in (`TH01`/`1234`) → full 11-category menu + images loaded **immediately on first try** with zero hang and zero disconnected banner ([`r2-tablet-initial-menu-ok.png`](android-part-1-screenshots/r2-tablet-initial-menu-ok.png)). **Round 1 (`5eabfc1b`):** Full sale flow verified — `#S00001` (`Bạc xỉu` `Size M`, `100% đường`, `Kem phô mai +10.000 đ`, `49.000 đ`), cash `100.000 đ` → change `51.000 đ`, `Đã gửi bếp`, KDS (`PB01`) advanced `IN_PREPARATION → READY → FULFILLED`, live-updated `Đơn chờ (1)` to `1 sẵn sàng hoàn tất`, tapped `Hoàn tất` → `Đã hoàn tất đơn #S00001` ([`01-tablet-connect.png`](android-part-1-screenshots/01-tablet-connect.png), [`04-tablet-step1-picker.png`](android-part-1-screenshots/04-tablet-step1-picker.png), [`05-tablet-step1-order.png`](android-part-1-screenshots/05-tablet-step1-order.png), [`06-tablet-step1-payment.png`](android-part-1-screenshots/06-tablet-step1-payment.png), [`07-tablet-step1-paid.png`](android-part-1-screenshots/07-tablet-step1-paid.png), [`08a-tablet-pending-ready.png`](android-part-1-screenshots/08a-tablet-pending-ready.png), [`step1-ready-to-close.png`](android-part-1-screenshots/step1-ready-to-close.png), [`step1-completed-sale.png`](android-part-1-screenshots/step1-completed-sale.png)). Round 1 initial-load failure screenshot kept for history: [`03c-tablet-release-menu-bug.png`](android-part-1-screenshots/03c-tablet-release-menu-bug.png). |
| **2** | `Medium_Tablet` (API 36) | **PASS** (round 1) | Held `#S00002` (`Cà phê dừa`, `39.000 đ`) via `Lưu chờ`, served `#S00003` (`Cà phê muối`, `32.000 đ`) end-to-end (`Khách tiếp theo`). `Đơn chờ (2)` showed `#S00002` as `Đang soạn` / `Tạm tính 39.000 đ` and `#S00003` as `Đang pha chế` / `0/1 món xong` / `32.000 đ` ([`step2-pending-list.png`](android-part-1-screenshots/step2-pending-list.png)). Reopened `#S00002`, verified post-commit price-change guard (`Số tiền đã thay đổi sau khi chốt đơn. Vui lòng kiểm tra và xác nhận lại.`, [`step2-reopened-price-changed.png`](android-part-1-screenshots/step2-reopened-price-changed.png)), then paid `100.000 đ` → `Đã thu 71.000 đ`, change `29.000 đ`, `Đã gửi bếp`. |
| **3** | `Medium_Tablet` (API 36) | **PASS** (round 1, response-drop proxy) | Routed app through a local TCP proxy (`drop-proxy-v2.ts`) that forwarded `POST /api/v1/sales/checks/.../payments/cash`, waited for `HTTP/1.1 200 OK` (payment committed in Postgres), then destroyed the client socket before the reply reached Android. Retry sent the **identical** `request_id=01a2bbcd-1143-762f-8d52-ed14d9745180` and succeeded (`Đã thu tiền`, `43.000 đ` change, `Đã gửi bếp`, [`step3-lost-reply-unknown.png`](android-part-1-screenshots/step3-lost-reply-unknown.png)). Verified via `GET /api/v1/sales/service-sessions` on `#S00006` (`01a2bbcc-1db8-7590-abbf-2b8026b2e30d`): `checks=1, payments=1, applied_amount_vnd=57000, cash_tendered_vnd=100000, change_due_vnd=43000`. |
| **4** | `Medium_Tablet` (API 36) | **PASS** (re-verified at `7780caec`) | **Round 2 (`7780caec`):** Tapped `Khóa máy`, entered wrong PIN `9999` → displayed **`Mã PIN không đúng.`** and stayed locked (did not sign out); unlocked cleanly with `1234`. **Round 1 (`5eabfc1b`):** Confirmed `#S00007` (`Cà phê dừa`, `39.000 đ`) remained intact after lock + wrong PIN + unlock ([`step4-unlocked-order-intact.png`](android-part-1-screenshots/step4-unlocked-order-intact.png)), and `FLAG_SECURE` blocked screenshots on Sign-In. |
| **5** | `Medium_Tablet` (API 36) | **PASS** (re-verified at `7780caec`) | While `Bạc xỉu` picker was open, marked `Size M` (`01a2bbb4-b68a-7dff-9917-57ea10a98530`) unavailable via `PATCH /api/v1/catalog/sizes/{id}/availability` (`200 OK`). The picker **live-updated** to remove `Size M` from the chips, displayed **`Size M vừa hết, vui lòng chọn kích cỡ khác.`**, and disabled `Thêm vào đơn, 39.000 đ` ([`r2-step5-size-m-sold-out.png`](android-part-1-screenshots/r2-step5-size-m-sold-out.png)). Restored `Size M` availability afterward. Round 1 failure screenshot kept for history: [`step5-size-m-sold-out-clean.png`](android-part-1-screenshots/step5-size-m-sold-out-clean.png). |
| **6** | `Medium_Phone_API_37.0` (API 37) + `Medium_Tablet` (API 36) | **PASS** (re-verified at `7780caec`) | **Permission (API 37, round 1):** Rationale shown, tapping `Kết nối` opened system prompt ([`step6-api37-permission-prompt.png`](android-part-1-screenshots/step6-api37-permission-prompt.png)), denying showed `Chưa có quyền truy cập mạng nội bộ.` + `Mở cài đặt` ([`step6-api37-permission-denied.png`](android-part-1-screenshots/step6-api37-permission-denied.png)), granting + relaunch reached Sign-In. **Rotation (`Medium_Tablet`):** `PaymentDialog` (`81.000 đ`, tender `100.000 đ`) covered in portrait and restored intact in landscape (round 1). **Round 2 (`7780caec`):** Opened `ItemPickerDialog` (`Bạc xỉu`, selected `Size S` + `Kem phô mai`, `42.000 đ`), rotated to portrait → full-screen `Xoay ngang máy để bán hàng` completely covered the picker ([`r2-step6-picker-portrait-cover.png`](android-part-1-screenshots/r2-step6-picker-portrait-cover.png)); rotated back to landscape → picker restored with `Size S` + `Kem phô mai` still selected and `Thêm vào đơn, 42.000 đ` enabled ([`r2-step6-picker-restored.png`](android-part-1-screenshots/r2-step6-picker-restored.png)). Round 1 failure screenshot kept for history: [`step6-tablet-portrait-cover.png`](android-part-1-screenshots/step6-tablet-portrait-cover.png). |
| **Android 7 (API 24)** | `Android7_API24` (`emulator-5558`) | **PASS** (re-verified at `7780caec`) | Installed signed release APK cleanly with no Google Play Services. Cold launch **`412 ms`**. Connected to `127.0.0.1:8080`, signed in (`TH01`/`1234`), loaded full 11-category menu + images immediately ([`r2-api24-menu-loaded.png`](android-part-1-screenshots/r2-api24-menu-loaded.png)). Completed full takeaway cash sale **`#S00009`**: `Bạc xỉu` (`Size M` + `Kem phô mai`, `49.000 đ`) → cash `100.000 đ` → change `51.000 đ`, `Đã gửi bếp` ([`r2-api24-paid.png`](android-part-1-screenshots/r2-api24-paid.png)) → KDS (`PB01`) advanced unit `01a2bc06-e714-76ea-b382-3a7341203f90` (`IN_PREPARATION → READY → FULFILLED`) → opened `#S00009` from `Đơn chờ (5)` → tapped `Hoàn tất` → `Đã hoàn tất đơn #S00009` / `49.000 đ` ([`r2-api24-completed-new-sale.png`](android-part-1-screenshots/r2-api24-completed-new-sale.png)). Post-sale PSS: **`38,827 KB (37.9 MB)`**. Round 1 failure screenshot kept for history: [`api24-sales-loaded.png`](android-part-1-screenshots/api24-sales-loaded.png). |

---

## 4. Defects Found & Resolution (`7780caec`)

| ID | Severity | Status | Issue & Fix |
| --- | --- | --- | --- |
| **Bug 1** | **CRITICAL** | **FIXED & VERIFIED** | `NetworkOnMainThreadException` in `PosApiClient.executeCall` (`PosApiClient.kt:479`). OkHttp resumed the coroutine on `Dispatchers.Main.immediate`, so `res.body.string()` read larger bodies (`menu/sellable` = 82 KB, `service-sessions/{id}`) on the `main` thread. **Fix:** Inject `ioDispatcher: CoroutineDispatcher = Dispatchers.IO` and wrap `response.use { res.body.string(); block(res, body) }` in `withContext(ioDispatcher)`. Covered by `PosApiTest.readsAndDecodesResponseBodyOnIoDispatcher`. Verified live on API 36 (initial menu + Step 5 live sold-out) and API 24 (full sale). |
| **Bug 2** | **MEDIUM** | **FIXED & VERIFIED** | `ItemPickerDialog` used Compose `Dialog(...)`, rendering in a separate window above `OrientationGuard`'s `PortraitCover` (and `LockScreen`). **Fix:** Replaced `Dialog(...)` in `ItemPickerDialog.kt` (and `AlertDialog(...)` for abandon confirmation in `SalesScreen.kt`) with in-tree scrim + centered `Surface` overlays with `BackHandler`, safe-drawing insets, and tap consumption. Previously covered by `ItemPickerTest.portraitCoverHidesItemPickerAndPreservesSelection` (instrumented suite removed in `7e1b7a10`) and verified live on `Medium_Tablet` ([`r2-step6-picker-portrait-cover.png`](android-part-1-screenshots/r2-step6-picker-portrait-cover.png), [`r2-step6-picker-restored.png`](android-part-1-screenshots/r2-step6-picker-restored.png)). |
| **Bug 3** | **LOW** | **FIXED & VERIFIED** | Wrong unlock PIN returned `401` and stayed locked properly, but displayed `"Phiên đăng nhập không hợp lệ hoặc đã hết hạn."`. **Fix:** Added `auth_wrong_pin` (`"Mã PIN không đúng."`) in `strings.xml` and mapped `error.statusCode == 401` on `LockScreen` to `R.string.auth_wrong_pin` (`SessionManager.unlock()` already signs out if `/auth/session` reports expired). Previously covered by `LockScreenTest` (instrumented suite removed in `7e1b7a10`) and verified live on `Medium_Tablet`. |

---

## 5. Memory (`dumpsys meminfo`) & Smoothness (`dumpsys gfxinfo`)

### Memory (Total PSS — target < 250 MB, no steady growth)

| Run / Device | Checkpoint | Total PSS | Total RSS | Native Heap PSS | Dalvik Heap PSS |
| --- | --- | ---: | ---: | ---: | ---: |
| Round 1, `Medium_Tablet` (`5eabfc1b`) | Cold launch (Connect) | **26,128 KB (25.5 MB)** | 154,044 KB | 8,292 KB | 2,053 KB |
| Round 1, `Medium_Tablet` (`5eabfc1b`) | `t = 0m` (`08:31:21Z`, menu + images) | **57,293 KB (56.0 MB)** | 193,848 KB | 38,013 KB | 5,864 KB |
| Round 1, `Medium_Tablet` (`5eabfc1b`) | `t = 5m` (`08:36:16Z`, 5 orders) | **57,298 KB (56.0 MB)** | 191,544 KB | 35,971 KB | 8,444 KB |
| Round 1, `Medium_Tablet` (`5eabfc1b`) | `t = 14m` (`08:45:16Z`, 7 orders, scroll, rotation) | **57,310 KB (56.0 MB)** | 193,636 KB | 35,235 KB | 7,532 KB |
| Round 1, `Medium_Tablet` (`5eabfc1b`) | `t = 15m06s` (`08:46:27Z`, final) | **54,276 KB (53.0 MB)** | 190,812 KB | 34,379 KB | 5,432 KB |
| **Round 2, `Medium_Tablet` (`7780caec`)** | After Step 5, Step 6 rotation, Step 4 lock, & 7-category image scroll | **88,972 KB (86.9 MB)** | 226,016 KB | 63,649 KB | 9,946 KB |
| **Round 2, `Android7_API24` (`7780caec`)** | After full sale `#S00009` | **38,827 KB (37.9 MB)** | — | 10,615 KB | 10,209 KB |

**Verdict:** **PASS** — Round 1 stayed flat across 15 minutes (`56.0 → 56.0 → 53.0 MB`), Round 2 peak after scrolling through all categories' images was **86.9 MB** (~35% of the 250 MB budget), and Android 7.0 used only **37.9 MB**.

### Smoothness (`dumpsys gfxinfo`, solo `Medium_Tablet`, scrolling 7 categories & menu grid)

| Run | Total Frames | Janky Frames | p50 | p90 | p95 | p99 | Missed Vsync | Slow UI Thread | Slow Bitmap Uploads | Slow Issue Draw |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Round 1 (`5eabfc1b`, contended) | 77 | 75 (97.40%) | 300 ms | 650 ms | 700 ms | 800 ms | 51 | 43 | 1 | 70 |
| Round 1 (`5eabfc1b`, solo) | 102 | 100 (98.04%) | 150 ms | 250 ms | 450 ms | 600 ms | 45 | 56 | 0 | 96 |
| **Round 2 (`7780caec`, solo)** | **506** | **12 (2.37%)** | **17 ms** | **22 ms** | **22 ms** | **44 ms** | **0** | **5** | **0** | **7** |

**Verdict:** **PASS** (emulator signal) — Moving HTTP body reads & JSON decoding off the `main` thread reduced janky frames from **98.04%** to **2.37%**, p50 from **150 ms** to **17 ms**, and missed vsync from **45** to **0**.

---

## 6. Not Tested / Follow-Ups

* **Real Android hardware (low-RAM tablet):** Not available yet; spec section 8 notes the owner's judgement on a real tablet closes Part 1.
* **Manual `"Thử lại"` tap after fully stopping the server mid-payment (Step 3 variant):** Step 3 was proven via deterministic post-commit TCP response drop showing identical `request_id` retry and `payments=1` on server; the UI `"Thử lại"` state with server stopped completely is covered by automated tests (`PosApiTest`; the former `PaymentDialogTest` instrumented suite was removed in `7e1b7a10`).
* **Manual verification of the review fix batch:** needs an emulator/device pass for lock offline/unknown, touch activity inside `PaymentDialog`/`CompletedSaleDialog`, picker/stepper gating while a shift closes, and the `defac9a3` fullscreen/shared-component layout.
* **Android 17 rotation during payment on a tablet:** `Medium_Phone_API_37.0` is a phone (honored `sensorLandscape`); rotation during payment and picker was verified on `Medium_Tablet` (API 36), which ignores `sensorLandscape` like tablets on Android 16/17.
