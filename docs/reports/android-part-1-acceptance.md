# Android POS, Part 1 — Acceptance Report

* **Date:** 2026-12-28
* **Tested commit:** `5eabfc1b` (`fix(android): cap completed sale dialog width and apply sheet insets`)
* **Spec:** [`docs/superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md`](../superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md)
* **Decision record:** ADR-102 in [`spec/decisions.md`](../../spec/decisions.md)
* **Status:** **DONE_WITH_CONCERNS** — Automated checks and release build pass, memory is well under budget (~53–56 MB PSS vs 250 MB), and core takeaway flows work; however, real-device/emulator acceptance uncovered **1 critical bug (`NetworkOnMainThreadException` in `PosApiClient.executeCall`)**, **2 medium/low UX defects**, and high emulator `gfxinfo` jank (requires real tablet verification).

No Android production/test code, `apps/server/`, or `apps/web/` files were modified in Task 10. All bugs below are reported honestly without workarounds in source.

---

## 1. Automated Checks

| Command | Result | Details |
| --- | --- | --- |
| `./gradlew.bat :app:testDebugUnitTest` | **PASS** | 19 suites, **195 tests**, 0 failures, 0 errors, 0 skipped |
| `./gradlew.bat :app:lintDebug` | **PASS** | **0 errors**, 3 warnings (`DiscouragedApi` on `sensorLandscape` in `AndroidManifest.xml:28`; false-positive English `Typos` on Vietnamese `"hoàn tất tất cả"` in `strings.xml:49`; `PluralsCandidate` on `%d trong` in `strings.xml:124`) |
| `./gradlew.bat :app:assembleRelease` | **PASS** | R8 minify + resource shrink enabled (`isMinifyEnabled = true`, `isShrinkResources = true`); `app-release-unsigned.apk` = **2,714,935 bytes (2.59 MB)**; locally signed APK = **2,729,338 bytes (2.60 MB)** (no signing config committed) |
| `./gradlew.bat :app:connectedDebugAndroidTest` | **PASS** | 7 suites, **35 tests**, 0 failures, 0 errors, 0 skipped on `Medium_Tablet(AVD) - 16` (`emulator-5554`, 6m16s) |

Local signing used `zipalign -f -p 4` + `apksigner sign` from `build-tools/36.0.0` with `%USERPROFILE%\.android\debug.keystore` (`androiddebugkey`), written to the git-ignored `apps/android/app/build/outputs/apk/release/app-release-signed-local.apk`. Verified SHA-256 cert digest: `83f4f8190a8e0a80b44c773b543095445251d5fd5ad01bf88de6fa923f1462ed`.

---

## 2. Environment & Server Setup

* PostgreSQL container (`pos-cafe-db`, `postgres:18-alpine`) via Kiri WSL2 on `localhost:5432` (kept running after tests).
* Go Core POS server built from current repo (`./apps/server/cmd/api`) to scratch path, running on `127.0.0.1:8080` (`APP_ENV=development`).
* Seeded via `bun run scripts/dev-seed.ts`: 3 staff (`QL01`, `TH01`, `PB01`, PIN `1234`), 8 tables, 11 categories, 2 modifier groups, 76/76 items with images, 1 campaign (2 promotions).
* Opened a Sales Shift via `POST /api/v1/shifts` (`TH01`, `opening_float_vnd = 1000000`, shift id `01a2bbba-d901-785e-9e46-92c81132e5a8`).
* Emulators:
  * `Medium_Tablet` (`emulator-5554`): Android 16 (API 36), `2560x1600`, `320 dpi`, `hw.ramSize=1907` MB (~2 GB).
  * `Medium_Phone_API_37.0` (`emulator-5556`): Android 17 (API 37), `1080x2400`.
  * `Android7_API24` (`emulator-5558`): Android 7.0 (API 24), `system-images/android-24/default/x86_64` (rev 8), `2560x1600`, `320 dpi`, `hw.ramSize=1907` MB (~2 GB).

---

## 3. Manual Acceptance Results (Signed Release Build)

| Step | Target | Status | Actual Result & Evidence |
| --- | --- | --- | --- |
| **1** | `Medium_Tablet` (API 36) | **PASS (with Bug 1 on initial load)** | Connected (`GET /health`), signed in (`TH01` / `1234`). Initial `GET /catalog/menu/sellable` hit **Bug 1** (`Đang tải thực đơn…` + disconnected banner; screenshot [`03c-tablet-release-menu-bug.png`](android-part-1-screenshots/03c-tablet-release-menu-bug.png)) until a `catalog` event refreshed it ([`03d-tablet-after-catalog-event.png`](android-part-1-screenshots/03d-tablet-after-catalog-event.png)). Also hit Bug 1 once via `10.0.2.2:8080`, then switched to `adb reverse tcp:8080 tcp:8080` (`127.0.0.1:8080`). Sold `Bạc xỉu` (`Size M`, `100% đường`, `Kem phô mai +10.000 đ`, total `49.000 đ`) for cash `100.000 đ` → change `51.000 đ`, `Đã gửi bếp`. KDS (`PB01`) advanced unit `01a2bbc3-9d40-7764-97f3-360d62c79366` through `IN_PREPARATION → READY → FULFILLED`; Android live-updated `Đơn chờ (1)` to `1 sẵn sàng hoàn tất`, opened `#S00001`, tapped `Hoàn tất`, and showed `Đã hoàn tất đơn #S00001` / `49.000 đ`. Screenshots: [`01-tablet-connect.png`](android-part-1-screenshots/01-tablet-connect.png), [`04-tablet-step1-picker.png`](android-part-1-screenshots/04-tablet-step1-picker.png), [`05-tablet-step1-order.png`](android-part-1-screenshots/05-tablet-step1-order.png), [`06-tablet-step1-payment.png`](android-part-1-screenshots/06-tablet-step1-payment.png), [`07-tablet-step1-paid.png`](android-part-1-screenshots/07-tablet-step1-paid.png), [`08a-tablet-pending-ready.png`](android-part-1-screenshots/08a-tablet-pending-ready.png), [`step1-ready-to-close.png`](android-part-1-screenshots/step1-ready-to-close.png), [`step1-completed-sale.png`](android-part-1-screenshots/step1-completed-sale.png). |
| **2** | `Medium_Tablet` (API 36) | **PASS** | Held `#S00002` (`Cà phê dừa`, `39.000 đ`) via `Lưu chờ`, served `#S00003` (`Cà phê muối`, `32.000 đ`) end-to-end (`Khách tiếp theo`). `Đơn chờ (2)` showed `#S00002` as `Đang soạn` / `Tạm tính 39.000 đ` and `#S00003` as `Đang pha chế` / `0/1 món xong` / `32.000 đ` ([`step2-pending-list.png`](android-part-1-screenshots/step2-pending-list.png)). Reopened `#S00002`, verified accidental extra item triggered the post-commit price-change guard (`Số tiền đã thay đổi sau khi chốt đơn. Vui lòng kiểm tra và xác nhận lại.`, [`step2-reopened-price-changed.png`](android-part-1-screenshots/step2-reopened-price-changed.png)), then paid `100.000 đ` → `Đã thu 71.000 đ`, change `29.000 đ`, `Đã gửi bếp`. |
| **3** | `Medium_Tablet` (API 36) | **PASS (via response-drop proxy)** | Routed app through a local TCP proxy (`drop-proxy-v2.ts`) that forwarded `POST /api/v1/sales/checks/.../payments/cash` to the real server, waited for `HTTP/1.1 200 OK` (payment committed in Postgres), then destroyed the client socket before the answer reached Android. Observed exact same `request_id` on retry: first attempt `request_id=01a2bbcd-1143-762f-8d52-ed14d9745180` → `HTTP/1.1 200 OK` (dropped); retry `request_id=01a2bbcd-1143-762f-8d52-ed14d9745180` → succeeded (`Đã thu tiền`, `43.000 đ` change, `Đã gửi bếp`, [`step3-lost-reply-unknown.png`](android-part-1-screenshots/step3-lost-reply-unknown.png)). Verified via `GET /api/v1/sales/service-sessions` on `#S00006` (`01a2bbcc-1db8-7590-abbf-2b8026b2e30d`): `checks=1, payments=1, applied_amount_vnd=57000, cash_tendered_vnd=100000, change_due_vnd=43000`. Note: because the retry completed automatically and cleanly within OkHttp/retry flow without leaving the server stopped, the manual `"Thử lại"` button with server fully stopped was not captured separately (covered by `PaymentDialogTest` and `PosApiTest`). |
| **4** | `Medium_Tablet` (API 36) | **PASS (with Bug 3 copy issue)** | Created `#S00007` (`Cà phê dừa`, `39.000 đ`, `100% đường`), tapped `Khóa máy`. Wrong PIN `9999` returned `401` on `/auth/unlock` + `200` on `/auth/session` and **kept the lock screen open** (did not sign out). However, the displayed message was `"Phiên đăng nhập không hợp lệ hoặc đã hết hạn."` instead of a wrong-PIN message (**Bug 3**). Unlocking with `1234` restored `#S00007` intact ([`step4-unlocked-order-intact.png`](android-part-1-screenshots/step4-unlocked-order-intact.png)). Note: `FLAG_SECURE` correctly blocked screenshots on Sign-In (`02-tablet-signin.png` came out 20 KB black). |
| **5** | `Medium_Tablet` (API 36) | **FAIL (blocked by Bug 1)** | While `Bạc xỉu` picker was open, marked `Size M` (`01a2bbb4-b68a-7dff-9917-57ea10a98530`) unavailable via `PATCH /api/v1/catalog/sizes/{id}/availability` (`200 OK` at `15:39:48.913`). Server logged `GET /api/v1/catalog/menu/sellable` `200 OK` (`7.1ms`), but **Bug 1** (`NetworkOnMainThreadException`) caused the refresh to fail and show the disconnected banner behind the dialog, disabling the confirm button without displaying the live `Size M` sold-out notice ([`step5-size-m-sold-out-clean.png`](android-part-1-screenshots/step5-size-m-sold-out-clean.png)). Same behavior observed earlier on `Cà phê đen nóng` (`CFDN`). Availability was restored afterward. |
| **6** | `Medium_Phone_API_37.0` (API 37) + `Medium_Tablet` | **PARTIAL / Bug 2** | **Permission (API 37, `emulator-5556`):** Rationale shown on Connect screen (`Ứng dụng cần quyền truy cập mạng nội bộ để kết nối máy chủ của quán.`). Tapping `Kết nối` triggered the system prompt ([`step6-api37-permission-prompt.png`](android-part-1-screenshots/step6-api37-permission-prompt.png)). Denying showed `Chưa có quyền truy cập mạng nội bộ.` + `Mở cài đặt` ([`step6-api37-permission-denied.png`](android-part-1-screenshots/step6-api37-permission-denied.png)). After granting `ACCESS_LOCAL_NETWORK` (`pm grant` + relaunch), `Kết nối` reached Sign-In (`Đăng nhập thu ngân`). **Rotation:** On `Medium_Phone_API_37.0`, phone honored `sensorLandscape` (with `wm set-ignore-orientation-request true`, Android letterboxed the landscape window rather than flipping `LocalConfiguration`). Tested portrait rotation on `Medium_Tablet` (API 36): `PaymentDialog` (`81.000 đ`, tender `100.000 đ`) showed full-screen `Xoay ngang máy để bán hàng` in portrait and restored `Khách đưa 100.000 đ` intact in landscape (**PASS**). However, rotating while **`ItemPickerDialog`** was open left the picker visible above `PortraitCover` (**Bug 2**, [`step6-tablet-portrait-cover.png`](android-part-1-screenshots/step6-tablet-portrait-cover.png)). |
| **Android 7 (API 24)** | `Android7_API24` (`emulator-5558`) | **FAIL (blocked by Bug 1)** | Signed release APK installed cleanly (`minSdk 24`) and cold-launched in **487 ms** with no Google Play Services ([`api24-connect.png`](android-part-1-screenshots/api24-connect.png)). Connected to `127.0.0.1:8080`, signed in (`TH01` / `1234`), loaded `Đơn chờ (5)` and `shiftOpen = true`. **Bug 1** prevented `GET /catalog/menu/sellable` from completing on every attempt (sign-in, two `catalog` availability toggles, lock/unlock — [`api24-sales-loaded.png`](android-part-1-screenshots/api24-sales-loaded.png)), so completing a sale on API 24 was blocked until Bug 1 is fixed. |

---

## 4. Defects Found (Not Fixed in Task 10)

### Bug 1 — **CRITICAL:** `NetworkOnMainThreadException` in `PosApiClient.executeCall`

* **Where:** `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt:479` (and `SaleStore.kt:671` / `ChangeLoop.kt:52`)
* **Captured via `jdb` on `Android7_API24` (reproduced on API 24 & API 36, both `10.0.2.2` and `127.0.0.1`, both debug & release, with and without gzip):**
  ```text
  Exception occurred: android.os.NetworkOnMainThreadException
    at android.os.StrictMode$AndroidBlockGuardPolicy.onNetwork (StrictMode.java:1,303)
    at java.net.SocketInputStream.read (SocketInputStream.java:150)
    at okhttp3.internal.http1.Http1ExchangeCodec$ChunkedSource.read (Http1ExchangeCodec.kt:494)
    at okio.GzipSource.read (GzipSource.kt:67)
    at okhttp3.ResponseBody.string (ResponseBody.kt:190)
    at com.laffy.openpos.core.network.PosApiClient.executeCall (PosApiClient.kt:479)
    at androidx.compose.ui.platform.AndroidUiDispatcher.performTrampolineDispatch (...)
    at android.app.ActivityThread.main (...)
  ```
* **Root cause:** `client.newCall(request).await()` receives headers on OkHttp's background thread, then resumes the coroutine on the caller's dispatcher (`Dispatchers.Main.immediate`). `res.body.string()` then reads the body synchronously on the `main` thread. Small responses that fit in the initial buffer succeed by accident; larger responses (`GET /catalog/menu/sellable` = 82 KB, `GET /sales/service-sessions/{id}` = 2.9 KB, or multi-order session lists) trigger an extra `SocketInputStream.read()` on the main thread and throw `NetworkOnMainThreadException`.
* **Secondary symptom:** `SaleStore.readCatching` silently catches `Throwable`, leaves `menu = null`, and sets `connected = false`. Then `runChangeLoop`'s next empty `GET /changes` poll calls `setConnected(true)` unconditionally, hiding the disconnected banner while `"Đang tải thực đơn…"` spins indefinitely.
* **Suggested fix (for follow-up commit):** Execute `res.body.string()` (and JSON decoding) inside `withContext(Dispatchers.IO)` in `PosApiClient.executeCall`, and consider only marking `connected = true` when required initial reads (`menu`) are present or retrying failed menu/shift loads.

### Bug 2 — **MEDIUM:** `ItemPickerDialog` renders above `PortraitCover` in portrait

* **Where:** `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt` (missing `isLandscape` guard unlike `OpenPosApp.kt`'s `PaymentDialog` / `PendingOrdersSheet` / `CompletedSaleDialog`).
* **Evidence:** [`step6-tablet-portrait-cover.png`](android-part-1-screenshots/step6-tablet-portrait-cover.png) — Compose `Dialog(...)` creates a separate window above `OrientationGuard`'s `PortraitCover`, leaving `ItemPickerDialog` visible and interactive in portrait while `"Xoay ngang máy để bán hàng"` is dimmed behind it.

### Bug 3 — **LOW:** Wrong unlock PIN displays session-expired wording

* **Where:** `SessionManager.unlock()` / `ErrorMessages.kt`.
* **Evidence:** Entering `9999` on `LockScreen` returned `401` from `/auth/unlock`, correctly checked `/auth/session` and stayed locked (did not sign out), but rendered `"Phiên đăng nhập không hợp lệ hoặc đã hết hạn."` instead of `"Mã PIN không đúng"`.

---

## 5. Memory (`dumpsys meminfo`) & Smoothness (`dumpsys gfxinfo`)

Measured on **`Medium_Tablet` (`emulator-5554`, ~1907 MB RAM)** running the **signed release APK** (`com.laffy.openpos`):

### Memory (Total PSS — target < 250 MB, no steady growth)

| Checkpoint | Timestamp (UTC) | Total PSS | Total RSS | Native Heap PSS | Dalvik Heap PSS |
| --- | --- | ---: | ---: | ---: | ---: |
| Cold launch (Connect screen) | `08:18:22Z` | **26,128 KB (25.5 MB)** | 154,044 KB | 8,292 KB | 2,053 KB |
| `t = 0m` (Sales screen, 76 items + images) | `08:31:21Z` | **57,293 KB (56.0 MB)** | 193,848 KB | 38,013 KB | 5,864 KB |
| `t = 5m` (after 5 orders & browsing) | `08:36:16Z` | **57,298 KB (56.0 MB)** | 191,544 KB | 35,971 KB | 8,444 KB |
| `t = 14m` (after 7 orders, scroll, rotation) | `08:45:16Z` | **57,310 KB (56.0 MB)** | 193,636 KB | 35,235 KB | 7,532 KB |
| `t = 15m06s` (final) | `08:46:27Z` | **54,276 KB (53.0 MB)** | 190,812 KB | 34,379 KB | 5,432 KB |

**Verdict:** **PASS** — peaked at **56.0 MB PSS** (~22% of the 250 MB budget) with **−3.0 MB** delta from `t = 0m` to `t = 15m06s` (flat, no growth).

### Smoothness (`dumpsys gfxinfo` after scrolling categories & menu items)

| Run | Total Frames | Janky Frames | p50 | p90 | p95 | p99 | Missed Vsync | Slow UI Thread | Slow Bitmap Uploads | Slow Issue Draw |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Contended (while `emulator-5556` booted) | 77 | 75 (**97.40%**) | 300 ms | 650 ms | 700 ms | 800 ms | 51 | 43 | 1 | 70 |
| **Solo `Medium_Tablet`** | 102 | 100 (**98.04%**) | 150 ms | 250 ms | 450 ms | 600 ms | 45 | 56 | **0** | 96 |

**Verdict:** High jank percentage on the emulator's virtual GPU/renderer (`Slow issue draw commands: 96 / 102`, `Slow bitmap uploads: 0`). Fixing **Bug 1** (moving response body reads off the `main` thread) and re-measuring on a real low-RAM tablet are required before closing the smoothness criterion per spec section 8.

---

## 6. Not Tested / Follow-Ups

* **Real Android hardware (low-RAM tablet):** Not available yet; spec section 8 notes the owner's judgement on a real tablet closes Part 1.
* **Manual `"Thử lại"` tap after fully stopping the server mid-payment (Step 3 variant):** Step 3 was proven via deterministic post-commit TCP response drop showing identical `request_id` retry and `payments=1` on server; the UI `"Thử lại"` state with server stopped completely is covered by automated tests (`PaymentDialogTest`, `PosApiTest`).
* **Step 5 live sold-out notice & Android 7 (API 24) completed sale:** Re-run immediately after fixing **Bug 1** (`withContext(Dispatchers.IO)` in `PosApiClient.executeCall`).
* **Android 17 rotation during payment on a tablet:** `Medium_Phone_API_37.0` is a phone (which honored `sensorLandscape`); rotation during payment was verified on `Medium_Tablet` (API 36), which ignores `sensorLandscape` like tablets on Android 16/17.
