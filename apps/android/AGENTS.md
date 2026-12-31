# apps/android — agent guide

Native Android POS client for Open POS. Read this before changing build config,
dependencies, or UI here.

## What this app is

Kotlin + Jetpack Compose + Material 3 Expressive client for Android POS terminals,
talking to the authoritative Core POS server over the staff LAN. Current state:
**Part 1 takeaway cash sales, Part 2 dine-in & offline VietQR, Part 3 sales
shift management, Part 3A store features & dedicated pending orders screen, and
Part 3B manual discounts, order note & dine-in unsent draft total parity
implemented** — server connection (`GET /health` and
`ACCESS_LOCAL_NETWORK` on Android 17+), PIN sign-in/lock (`cashier` workspace),
menu browsing and search, takeaway and dine-in service modes, floor table map
and unassigned orders, multi-round ordering (send to bar, draft clear, withdraw
round, cancel queued unit), table changes and session merge with follow notices,
cash and offline VietQR checkout with idempotent `request_id` retries, store
feature switches (`StoreFeaturesStore` + `"features"` realtime topic),
dedicated `Đơn chờ` tab (`PendingOrdersScreen` & `PendingOrdersController` with
full line items, direct counter fulfillment when `kds` is OFF, and quick close),
manual line and bill discounts with mandatory reason, zero-bill confirmation
(`DISCOUNT_ZERO_UNCONFIRMED`), Service Session Order Note (`order_note`),
dine-in unsent draft total parity,
Sales Shift lifecycle (open shift with opening float & blind-count
boundary, mid-shift cash pay-in/pay-out with Manager PIN approval, closing
reconciliation with cash counts/recounts, VietQR observation, discrepancy
explanations + Manager approval, and closed shift handover summary), live updates
via `GET /changes` long-poll, and a width-adaptive layout (compact shell and
screens below 600dp for portrait phones; expanded tablet layout at 600dp and
above, with no orientation lock). Peripherals (Part 4) follow in a separate spec.

Application id is fixed at `com.laffy.openpos` (Android ids cannot contain `-`, so
`com.laffy.open-pos` is not valid) and is never driven by brand config.

Hard constraints:

- **minSdk 24 (Android 7.0), targetSdk 37.** POS terminals may be old Android 7
  hardware with low RAM.
- **No Google Services.** No `com.google.android.gms`, Play Services, Firebase,
  Crashlytics, ML Kit, Google Fonts network loading, or any runtime dependency on
  Google Play. The app must run on an AOSP device on a staff LAN with no Internet.
- **Never queue writes offline.** The server is authoritative; retries only cover
  idempotent requests (`CONTEXT.md`: Supported POS Client).

## Toolchain

| Tool | Version | Notes |
| --- | --- | --- |
| AGP | `9.5.3` | AGP 9 has built-in Kotlin; do **not** add `org.jetbrains.kotlin.android` |
| Gradle | `9.6.0` | Pinned in the wrapper; minimum for AGP 9.5 |
| Kotlin | `2.5.0` | Aligned by the Compose and Serialization plugins declared at the root with `apply false` |
| Compose BOM | `2026.12.00` | Compose 1.13.1, Material3 1.5.0 |
| compileSdk | `37` (+ `minorApiLevel = 1`) | Compose 1.13 AAR metadata requires 37.1; build-only |
| targetSdk | `37` | |
| minSdk | `24` | Android 7.0 |
| JDK | `17` | Minimum for AGP 9.5 |
| Core library desugaring | `desugar_jdk_libs 2.1.5` | Enabled in `compileOptions` |
| Release R8 | `isMinifyEnabled = true`, `isShrinkResources = true` | Never disable to chase a build failure; add a keep rule |
| OkHttp | `5.5.1` | Resolves `okhttp-android` (minSdk 21, minCompileSdk 37) + `androidx.startup` |
| Coil | `3.7.0` | `coil-compose` + `coil-network-okhttp` (minSdk 24); shares unauthenticated `OkHttpClient` |
| qrcodegen | `1.8.0` | `io.nayuki:qrcodegen` (pure Java); offline VietQR matrix drawn on Compose `Canvas` (no offscreen `Bitmap`) |
| kotlinx.serialization | `1.13.0` | JSON; plugin `org.jetbrains.kotlin.plugin.serialization` 2.5.0 |
| kotlinx.coroutines | `1.11.0` | Android dispatcher |

### Material 3 Expressive

- `OpenPosTheme` wraps the app in `MaterialExpressiveTheme` with
  `MotionScheme.expressive()`. Both are stable in material3 1.5.0.
- Colors are the Material default schemes: light leaves `colorScheme = null`
  (`MaterialExpressiveTheme` defaults to `expressiveLightColorScheme()`); dark
  passes the default `darkColorScheme()`. The app does not follow the web
  design system.
- `ui/theme/PosColors.kt` adds the roles Material 3 does not name: `PosTheme.status`
  (success, warning, info containers, light and dark) and `PosTheme.state`
  (disabled content/container, scrim). `PosSpacing` is the spacing scale and
  `PosTypography.kt` holds the `mono*` money/code styles.
- Stable Expressive APIs: `MaterialExpressiveTheme`, `MotionScheme`, toggle buttons,
  `ButtonGroup`, `SplitButton`, `FloatingToolbar`, `FlexibleBottomAppBar`, wavy
  progress indicators, expressive list items.
- Still need `@OptIn(ExperimentalMaterial3ExpressiveApi::class)`:
  `LoadingIndicator`, `ContainedLoadingIndicator`, `MaterialShapes`. Keep the
  opt-in in the one file that needs it.
- `LocalMotionScheme` was removed in 1.5.0; read `MaterialTheme.motionScheme`.

## Android 7 (API 24) library support

Pick libraries by what they declare, not by assumption. Before adding one, check
the AAR `AndroidManifest.xml` (`minSdkVersion`) and
`META-INF/com/android/build/gradle/aar-metadata.properties` (`minCompileSdk`).
Anything with `minSdkVersion > 24` is unusable here: latest Compose and Material3
already sit exactly on 24, so there is zero headroom.

Verified on 2026-12-28:

| Artifact | Version | minSdkVersion | minCompileSdk |
| --- | --- | --- | --- |
| `androidx.compose.material3:material3-android` | 1.5.0 | 24 | 37 |
| `androidx.compose.ui:ui-android` | 1.13.1 | 24 | 37.1 |
| `androidx.compose.foundation:foundation-android` | 1.13.1 | 24 | 37.1 |
| `androidx.compose.runtime:runtime-android` | 1.13.1 | 24 | 34 |
| `androidx.activity:activity-compose` | 1.13.1 | 23 | 36 |
| `androidx.lifecycle:lifecycle-runtime-compose-android` | 2.11.1 | 23 | 37 |
| `androidx.core:core-ktx` | 1.20.0 | 24 | 37 |
| `androidx.profileinstaller:profileinstaller` | 1.4.1 | 21 | 34 |

Consequences:

- **Do not bump `minSdk`.** Latest Compose/Material3 are already at 24; the next
  Compose releases may move past 24, making `compose-bom = 2026.12.00` the ceiling
  for Android 7 hardware until a deliberate upgrade is approved.
- **Do not add libraries with minSdk > 24**, or that need API 26+ without a
  desugared path. Prefer `androidx.*` and small AOSP-compatible libraries. Verify
  at pick time; already chosen: `okhttp-android` 5.5.1 (`minSdkVersion="21"`),
  `startup-runtime` 1.2.0 (21), and Coil 3.7.0 (`minSdkVersion="24"` in the AAR)
  for menu images. Avoid Hilt/Dagger (reflection/codegen weight; this repo wires
  dependencies manually), `material-icons-extended` (huge), WebView shells, and
  anything Play Services based.

## Memory budget (old Android 7 POS hardware)

This client runs on low-RAM terminals (1–2 GB) that also run the OS and launcher.
Keep it lean:

- Single `ComponentActivity`; no `Application` subclass unless it earns its cost.
- Load menu images at the displayed size with an evicting cache; never keep a full
  menu bitmap set in memory. Use vector drawables for chrome and icons.
- No reflection DI, no `material-icons-extended`, no background services, no
  WorkManager without a concrete job, no analytics/crash SDKs.
- Release builds are R8-minified and resource-shrunk. `profileinstaller` is
  included so Compose's bundled baseline profiles are installed (cold start/jank
  on API 24+).
- `android:allowBackup="false"` (no POS data lives on device); no `largeHeap`.

## Layout

| Path | What |
| --- | --- |
| `app/build.gradle.kts` | Single `:app` module: SDK levels, desugaring, release R8, Compose/Coil/OkHttp deps. |
| `gradle/libs.versions.toml` | Version catalog; bump versions here only. |
| `app/src/main/java/com/laffy/openpos/MainActivity.kt` | Single entry activity: `enableEdgeToEdge()`, sticky-immersive fullscreen (`hideSystemBars()`), touch-activity forwarding, hosts `OpenPosApp`. |
| `app/src/main/java/com/laffy/openpos/app/` | `AppContainer` (manual DI wiring, shared `OkHttpClient`, Coil `ImageLoader`, `StoreFeaturesStore`, `SaleStore`, `ShiftStore`, `CheckoutController`, `DineInController`, `ManualDiscountController`, `PendingOrdersController`) and `OpenPosApp` (top-level routing, 4-tab `Bán hàng`/`Bàn`/`Đơn chờ`/`Ca làm việc` shell with shared `PosTopBar` & shift status cue, compact `PosCompactTopBar` + `PosBottomBar` switch below 600dp, `ClosedShiftSummaryDialog`, zero-bill checkout confirmation dialog, `SecureWindowEffect` covering PIN and manager approval screens, foreground `GET /changes` loop routing `shift` to `ShiftStore` and `features` to `StoreFeaturesStore`). |
| `app/src/main/java/com/laffy/openpos/core/command/` | `RequestId.kt` — UUIDv7 generator for idempotent command `request_id`s; `AppCommands.kt` — intent-keyed command slots/tickets (reuse on identical intent, fresh after success or permanent 4xx/409, cleared on Service Session switch) and non-cancellable app-scope command execution. |
| `app/src/main/java/com/laffy/openpos/core/error/` | `ErrorMessages.kt` — maps known server error codes to Vietnamese copy (matching the web app). |
| `app/src/main/java/com/laffy/openpos/core/features/` | `StoreFeaturesStore.kt` — fail-closed owner of `GET /api/v1/features` switches (e.g. `kds`), epoch/generation-guarded refreshes, and reset on sign-out. |
| `app/src/main/java/com/laffy/openpos/core/format/` | `Money.kt` — pure `formatVnd(Long)` -> `35.000 đ` (unit-tested). |
| `app/src/main/java/com/laffy/openpos/core/image/` | `MenuImages.kt` — Coil 3.7.0 `menuImageLoader` (24 MB memory / 50 MB disk cache, `RGB_565`, no crossfade, shared unauthenticated `OkHttpClient`) and URL resolution. |
| `app/src/main/java/com/laffy/openpos/core/network/` | Domain ports (`AuthApi`, `ShiftApi`, `SalesApi`, `CatalogStoreApi`, `ChangesApi`) composed by `PosApi`, one shared `PosHttpTransport` with per-port adapters behind the `PosApiClient` facade (OkHttp + kotlinx.serialization for `/health`, `/api/v1/*`, and `/changes` long-poll), `ServerContract.kt` wire states/values and error codes, and `ApiModels.kt`. |
| `app/src/main/java/com/laffy/openpos/core/state/` | `RefreshGate` — epoch/generation stale-response gate for read-only stores; `CommandGate` — single-flight command + coalesced deferred-refresh gate with epoch/sign-out guard; `readCatching` — cancellation-preserving read capture. |
| `app/src/main/java/com/laffy/openpos/core/storage/` | `AppPrefs.kt` — app-private `SharedPreferences` for server URL, bearer token, last login code, and active Service Session id (never PIN). |
| `app/src/main/java/com/laffy/openpos/feature/connect/` | `ConnectScreen`, `ConnectController`, `ServerAddress` normalization, and `LocalNetworkPermission` (`ACCESS_LOCAL_NETWORK` on API 37+). |
| `app/src/main/java/com/laffy/openpos/feature/auth/` | `SessionManager` (sign-in, `cashier` workspace, lock/unlock without clearing session on wrong PIN `401`, throttled `/auth/activity`), `SignInScreen`, `LockScreen`, `PinPad`. |
| `app/src/main/java/com/laffy/openpos/feature/sales/` | `SaleStore` (authoritative server projections for menu/shift/tables/store profile/sessions, `setOrderNote`, command serialization, staleness guard, merge-follow tracking), `ChangeLoop` (long-poll backoff), `rules/` (pure ported rules: `Phase`, `CheckoutIds`, `DineIn`, `DineInIds`, `SessionActions`, `WithdrawRound`, `CancelUnit`, `DraftEdit`, `DraftItemWarning`, `ManualDiscounts`, `Discounts`, `MenuSearch`, `PendingOrders`, `Selection`, `Tender`, `CompactOrderSummary`), and `ui/` (`SalesScreen`, `MenuPane`, `OrderPanel`, `OrderNoteRow`, `OrderNoteDialog`, `ItemPickerDialog`, compact `CompactOrderBar` and full-screen `OrderSheet`). |
| `app/src/main/java/com/laffy/openpos/feature/tables/` | Floor map & unassigned dine-in orders: `rules/` (`Floor`, `Unassigned`) and `ui/` (`TablesScreen`, `TableCard`, `OpenTableDialog`, `SessionPickerDialog`). |
| `app/src/main/java/com/laffy/openpos/feature/shift/` | `ShiftStore` (single owner of current Sales Shift projection, blind-count redaction, serialized shift commands, staleness guard, pushing shift updates to `SaleStore.applyShift`), `rules/` (`Denomination`, `CashMovementRules`, `ShiftDiscrepancy`, `ShiftCommands`), and `ui/` (`ShiftScreen`, `NoActiveShiftView`, `OpenShiftView`, `ClosingReconciliationView`, `CashAmountEditor`, `DenominationGrid`, `ManagerApprovalDialog`, `OpenShiftDialog`, `CashMovementDialog`, `CashCountDialog`, `QrObservationDialog`, `CloseShiftDialog`, `ClosedShiftSummaryDialog`). |
| `app/src/main/java/com/laffy/openpos/feature/dinein/` | `DineInController` (send to bar with `confirm_zero` retry handling, open/change tables, clear draft, abandon, merge, withdraw round, cancel queued unit with preserved `request_id`s) and `ui/` (`DineInPanel`, `DineInHeader`, `ServiceModeSwitch`, `ChangeTablesDialog`, `MergeSessionDialog`, `WithdrawRoundDialog`, `CancelUnitDialog`). |
| `app/src/main/java/com/laffy/openpos/feature/discount/` | `ManualDiscountController` (draft/committed line & bill manual discount apply/remove with preserved `request_id`s and `409 DISCOUNT_ZERO_UNCONFIRMED` flow) and `ui/` (`ManualDiscountDialog`, `ZeroDiscountConfirmDialog`). |
| `app/src/main/java/com/laffy/openpos/feature/vietqr/` | Offline EMVCo/NAPAS VietQR payload builder (`VietQr`), payment state & confirmation guard (`PaymentQr`, `QrConfirm`), and Compose `Canvas` renderer (`VietQrCode`) backed by `io.nayuki:qrcodegen`. |
| `app/src/main/java/com/laffy/openpos/feature/checkout/` | Unified `CheckoutController` (takeaway & dine-in, cash & manual VietQR with preserved `request_id`s) and 2-tab `PaymentDialog` (`Tiền mặt` / `VietQR`, 1s confirm guard, change, resubmit). |
| `app/src/main/java/com/laffy/openpos/feature/pending/` | `PendingOrdersController` (direct counter fulfillment via `POST /preparation/units/fulfill` and direct session close with preserved `request_id`s), `rules/` (`PendingOrderLines`, filtering, status counts), `ui/` (`PendingOrdersScreen`, `PendingOrderCard`), and `CompletedSaleDialog` (shows table names for dine-in). |
| `app/src/main/java/com/laffy/openpos/ui/components/` | Shared Material 3 POS primitives (`PosTopBar`, compact `PosCompactTopBar`, compact 4-tab `PosBottomBar`, `PosDialog` with `PosScrim`/`PosDialogSurface`/`PosDialogFooter`/`PosConfirmDialog`, `PosSetupScreen`, `PosSummaryRow`, `PosTextField`, `PosNumericKeypad`, `PosChoiceTile`, `PosNoticeBanner` with `Error`/`Warning`/`Success`/`Info` tones, `PosButtons`, `PosQuantityStepper`) enforcing one unified surface hierarchy across all screens. Each has a `@Preview`. |
| `app/src/main/java/com/laffy/openpos/ui/layout/` | `WindowLayout.kt` — compact-width breakpoint for the whole app: `COMPACT_WIDTH_BREAKPOINT_DP = 600`, `isCompactWidth(widthDp) = widthDp < 600`, and `@Composable rememberCompactWidth()` from `LocalConfiguration.current.screenWidthDp` (unit-tested by `WindowLayoutTest`). |
| `app/src/main/java/com/laffy/openpos/ui/theme/Theme.kt` | `MaterialExpressiveTheme` wrapper using Material default color schemes (`MotionScheme.expressive()`), `OpenPosTypography`, and the `PosTheme` composition locals. |
| `app/src/main/java/com/laffy/openpos/ui/theme/Fonts.kt` | Bundled `BeVietnamPro` (UI) and `JetBrainsMono` (money/codes) families, `OpenPosTypography` (SemiBold titles). |
| `app/src/main/java/com/laffy/openpos/ui/theme/PosColors.kt` | `PosStatusColors`/`PosStateColors` plus the `PosTheme` accessors for roles M3 does not name. |
| `app/src/main/java/com/laffy/openpos/ui/theme/PosSpacing.kt` | Spacing scale (`xs` 4 → `xxl` 28, `touchTarget` 48) for padding, gaps and touch targets. |
| `app/src/main/java/com/laffy/openpos/ui/theme/PosTypography.kt` | `Typography.mono*` styles (M3 scale with `JetBrainsMono`) for money and codes. |
| `app/src/main/res/font/` | Bundled TTFs (Be Vietnam Pro 400/500/600/700, JetBrains Mono 400/500/600/700); licenses in `apps/android/licenses/`. |
| `app/src/main/res/values/strings.xml` | Vietnamese UI copy with full diacritics. |
| `app/src/main/res/values/brand.xml` | **Generated** by brand sync: `app_name` + `ic_launcher_background`. Do not edit by hand. |
| `app/src/main/res/drawable/ic_launcher_foreground.xml` | **Generated** vector mark from `assets.logoMark` (SVG) for the adaptive icon. |
| `app/src/main/res/mipmap-anydpi-v26/ic_launcher.xml` | **Generated** adaptive launcher icon (API 26+). |
| `app/src/main/res/mipmap-anydpi/ic_launcher.xml` | **Generated** vector launcher icon for API 24–25. |
| `app/src/main/AndroidManifest.xml` | Launcher activity (`configChanges`, no orientation lock), `INTERNET`, `ACCESS_NETWORK_STATE`, `ACCESS_LOCAL_NETWORK`, cleartext HTTP enabled for staff LAN. |
| `Taskfile.yml` | Tasks exposed as `android:*` from the repo root. |

## Commands

Needs `ANDROID_HOME` pointing at an SDK with platform `android-37.1`, build-tools
`36.0.0`, and JDK 17.

```powershell
task android:debug        # :app:assembleDebug
task android:release      # :app:assembleRelease (R8 + resource shrink)
task android:build        # both APKs
task android:install      # install debug on the connected device/emulator
task android:test         # :app:testDebugUnitTest
task android:lint         # :app:lintDebug
```

Direct wrapper: `cd apps/android && ./gradlew :app:assembleDebug` (Windows: `gradlew.bat`).

Brand sync (repo root): `task brand:sync` / `task brand:check`. It reads
`brand.json` (`app.android.name`, `assets.logoMark`) or `BRAND_CONFIG` /
`BRAND_CONFIG_JSON`, and rewrites `res/values/brand.xml` plus the three launcher
vector files. `assets.logoMark` must be an SVG whose shapes are `<path>` elements
(with optional `fill-rule="evenodd"` and `translate(...)`); other shapes fail sync.
The generated files carry a "Do not edit by hand" header.

## Fonts

Bundled offline under `res/font/` (no Google Fonts network loading, no downloadable
fonts). `BeVietnamPro` is the default UI family via `OpenPosTypography`; use
`JetBrainsMono` for money amounts and codes. Static TTFs are used on purpose:
variable fonts need API 26+. Keep `apps/android/licenses/*-OFL.txt` with the fonts.

## Networking

`PosApiClient(baseUrl)` targets the staff-LAN Core POS server (e.g.
`http://192.168.1.10:8080`) using OkHttp + kotlinx.serialization, covering
`GET /health` and the Part 1, Part 2, Part 3, Part 3A, and Part 3B endpoints under `/api/v1` (auth,
catalog, shifts — current shift, open shift, cash movements, start reconciliation,
cash count, QR observation, close shift — `tables/overview`, `store/profile`,
`features`, service sessions, dine-in open/table assignment/mode switch,
draft/round mutations, order note, draft/committed manual line and bill
discounts, `confirm_zero` commit flow, session merge, cash and manual QR
payments, preparation unit fulfill/cancel, and `/changes` long-poll). Failures surface as `PosApiException` (HTTP
status, error code, `isOutcomeUnknown`) or `IOException`. Default timeouts:
connect 3s, read 5s, call 10s. The `GET /changes` long-poll derives a client via
`httpClient.newBuilder()` with **15s read / 20s call** timeouts so the server's
10s hold never trips the default read limit.

The client never queues writes offline; retries only cover idempotent requests
carrying a preserved UUIDv7 `request_id`. Bearer tokens live in app-private
`SharedPreferences` (`AppPrefs`); PINs (both cashier and manager approval) are
never persisted or logged. Auth-failure reporting is an explicit per-request
`AuthFailurePolicy` on `PosHttpTransport` calls, never a path or global
error-code list: `401` from `/auth/unlock` and `/auth/sign-in` stay silent (so
`SessionManager` keeps the lock screen open on a wrong PIN), `403
MANAGER_APPROVAL_UNAVAILABLE` on cash movements and shift close stays inline in
`ManagerApprovalDialog`, `403 FEATURE_DISABLED` on `features` stays silent, and
`403` from `shiftDetail` reaches `ShiftDetailStore`'s feature revalidation
without calling `SessionManager.onAuthFailure` (a `401` there still notifies).

## Images (Coil 3.7.0)

`menuImageLoader(context, httpClient)` in `core/image/MenuImages.kt` uses Coil
3.7.0 (`coil-compose` + `coil-network-okhttp`, `minSdkVersion="24"`) and shares
the app's unauthenticated `OkHttpClient` connection pool. Low-RAM settings:
- Memory cache capped at **24 MB** (`MENU_IMAGE_MEMORY_CACHE_BYTES`).
- Disk cache capped at **50 MB** (`MENU_IMAGE_DISK_CACHE_BYTES`, `cacheDir/menu_images`).
- `allowRgb565(true)` and `crossfade(false)` to keep decoding and allocations light.
- Server-relative `/media/catalog/...` paths resolve against the saved server URL.

## Local network permission (Android 17 / API 37+)

`AndroidManifest.xml` declares `android.permission.ACCESS_LOCAL_NETWORK`.
`LocalNetworkPermission.kt` gates LAN requests on `Build.VERSION.SDK_INT >= 37`:
the connect screen explains why and requests it when tapping "Kết nối", surfaces
a missing-permission message with a link to app settings if denied, and re-checks
on every start. Older Android versions skip the prompt.

## Orientation & Fullscreen

The app does not lock orientation: `AndroidManifest.xml` declares no
`android:screenOrientation` (no `sensorLandscape`), and `MainActivity` handles
`configChanges` including `orientation|screenSize|screenLayout|smallestScreenSize`
so rotations and window resizes do not recreate the activity or drop state.
There is no orientation guard or portrait cover.

Layout adapts by **window width only**, via `ui/layout/WindowLayout.kt`:
`COMPACT_WIDTH_BREAKPOINT_DP = 600`, `isCompactWidth(widthDp) = widthDp < 600`,
and `rememberCompactWidth()` (`LocalConfiguration.current.screenWidthDp`).
Widths below 600dp (portrait phones) use the compact variants; widths of 600dp
and above keep the expanded tablet layout. Screens and components call
`rememberCompactWidth()` internally, so `@Preview(widthDp = 360)` exercises
compact and `@Preview(widthDp = 960)` exercises expanded.

Compact-width rules:

- **Shell (`OpenPosApp`):** `PosCompactTopBar` (staff name + `Khóa máy`) above
  the content and a 4-tab `PosBottomBar` below it, with table/pending count
  badges and the shift state badge. Expanded keeps `PosTopBar` and no bottom bar.
- **Sales (`SalesScreen`, `MenuPane`):** search field, horizontal category chip
  rail, and one-column item cards (`GridCells.Adaptive(minSize = 280.dp)`) above
  a persistent `CompactOrderBar` fed by `compactOrderSummary(state)`. Tapping
  `Xem đơn` opens the full-screen `OrderSheet` hosting the same
  `OrderPanelContent` as the expanded 372dp `OrderPanelPane`; `BackHandler`
  closes the sheet and keeps order state. Workspace dialogs opened from the
  sheet render above it and dismiss first.
- **Dialogs and shift views:** two-column bodies stack vertically on compact
  (cash summary above keypad, QR above transfer info, manager approval form
  above PIN, pending-orders header stacked, one-column denomination grid,
  stacked shift-detail rows, 2-per-row KPIs). Amounts and labels are never
  truncated. `PosDialog`/`PosModalDialog` cap width with `widthIn(max)` so a
  360dp phone gets a ~312dp surface.

The app runs in sticky-immersive fullscreen (`Window.hideSystemBars()` in
`ui/components/PosDialog.kt`, called from `MainActivity` and `PosModalDialog`),
hiding both the status bar and system navigation bar like a fullscreen game/kiosk.

## Testing

- **JVM unit tests only (`:app:testDebugUnitTest`).** Put fast unit tests in
  `app/src/test/java/` covering pure rules, stores, controllers, and API clients.
- **Do NOT add Android Instrumented UI tests (`src/androidTest`, Compose UI tests,
  Espresso, Robolectric) or automated E2E UI tests (UI Automator, Appium, Maestro,
  etc.).** They add heavy development overhead and are intentionally excluded from
  this app. Verify UI changes manually on an emulator or device.

## Rules

- **No Instrumented UI tests or automated E2E.** Never create `src/androidTest/`
  suites or wire Compose UI test / Espresso / automated E2E runners. Keep
  automated testing strictly to fast JVM unit tests (`:app:testDebugUnitTest`).

- **Compose only.** Use `androidx.compose.material3` components; no XML layouts, no
  Views, no AppCompat. Use `ComponentActivity` with `enableEdgeToEdge()`.
- **Compact layouts select by width only.** Use `rememberCompactWidth()`
  (`< 600dp`); never branch on orientation or lock orientation.
- **Theme only through tokens.** Screens read colors
  (`MaterialTheme.colorScheme` and `PosTheme.status`/`PosTheme.state`), text styles
  (`MaterialTheme.typography`, plus the `mono*` money/code styles), shapes
  (`MaterialTheme.shapes`), motion (`MaterialTheme.motionScheme`), and spacing
  (`PosSpacing`). They build from the `ui/components/` primitives and Material 3
  components. Keep literal `Color(...)`, `TextStyle`/`fontSize`/`fontWeight`
  overrides, `copy(alpha = …)`, `RoundedCornerShape`, and `MotionScheme` values
  inside `ui/theme/`. Status colours mean what they say: errors use
  `errorContainer`, warnings `PosTheme.status.warning*`, success and positive
  money `PosTheme.status.success*`/`onSuccessContainer`, in-progress
  `PosTheme.status.info*`.
- **Every shared component in `ui/components/` keeps a `@Preview`.**
- **Vietnamese UI copy.** User-facing strings go in `res/values/strings.xml`
  (default Vietnamese) with full diacritics; `app_name` lives in the generated
  `values/brand.xml`. Money is whole VND via `formatVnd` with dot thousands
  separators (`35.000 đ`), rendered in `JetBrainsMono` where tabular figures matter.
- **Touch targets ≥ 48dp**, visible focus, WCAG AA contrast (4.5:1 text, 3:1 UI).
- **No remote assets or fonts.** No Google Fonts URLs or downloadable fonts; new
  fonts are bundled under `res/font` with their license file in
  `apps/android/licenses/`.
- **Cleartext HTTP is scoped to the staff LAN.** `usesCleartextTraffic="true"` exists
  because the Core POS server is plain HTTP on the local network; never point the
  client at the public Internet.
- **Verify the release build when touching dependencies:** `task android:release`
  must pass with minify and resource shrink on.
