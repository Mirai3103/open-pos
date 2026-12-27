# apps/android — agent guide

Native Android POS client for Open POS. Read this before changing build config,
dependencies, or UI here.

## What this app is

Kotlin + Jetpack Compose + Material 3 Expressive client for Android POS terminals,
talking to the authoritative Core POS server over the staff LAN. Current state:
project init only - default Material theme, app shell, bundled fonts, brand sync,
VND money formatter, and a minimal `PosApiClient` (`GET /health`). Business screens
belong to later tasks.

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
| kotlinx.serialization | `1.13.0` | JSON; plugin `org.jetbrains.kotlin.plugin.serialization` 2.5.0 |
| kotlinx.coroutines | `1.11.0` | Android dispatcher |

### Material 3 Expressive

- `OpenPosTheme` wraps the app in `MaterialExpressiveTheme` with
  `MotionScheme.expressive()`. Both are stable in material3 1.5.0.
- Colors are the Material default schemes: light leaves `colorScheme = null`
  (`MaterialExpressiveTheme` defaults to `expressiveLightColorScheme()`); dark
  passes the default `darkColorScheme()`. No project design-system tokens are
  applied yet — this is project init, UI work starts later.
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
  when images arrive. Avoid Hilt/Dagger (reflection/codegen weight; this repo wires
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
| `app/build.gradle.kts` | Single `:app` module: SDK levels, desugaring, release R8, Compose deps. |
| `gradle/libs.versions.toml` | Version catalog; bump versions here only. |
| `app/src/main/java/com/laffy/openpos/MainActivity.kt` | Entry activity and app shell. |
| `app/src/main/java/com/laffy/openpos/ui/theme/Theme.kt` | `MaterialExpressiveTheme` wrapper using Material default color schemes (`MotionScheme.expressive()`) and `OpenPosTypography`. |
| `app/src/main/java/com/laffy/openpos/ui/theme/Fonts.kt` | Bundled `BeVietnamPro` (UI) and `JetBrainsMono` (money/codes) families, `OpenPosTypography`. |
| `app/src/main/java/com/laffy/openpos/core/format/Money.kt` | Pure `formatVnd(Long)` -> `35.000 đ` (unit-tested). |
| `app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt` | OkHttp + kotlinx.serialization Core POS client; currently `GET /health`. |
| `app/src/main/res/font/` | Bundled TTFs (Be Vietnam Pro 400/500/600/700, JetBrains Mono 400/500/600/700); licenses in `apps/android/licenses/`. |
| `app/src/main/res/values/brand.xml` | **Generated** by brand sync: `app_name` + `ic_launcher_background`. Do not edit by hand. |
| `app/src/main/res/drawable/ic_launcher_foreground.xml` | **Generated** vector mark from `assets.logoMark` (SVG) for the adaptive icon. |
| `app/src/main/res/mipmap-anydpi-v26/ic_launcher.xml` | **Generated** adaptive launcher icon (API 26+). |
| `app/src/main/res/mipmap-anydpi/ic_launcher.xml` | **Generated** vector launcher icon for API 24–25. |
| `app/src/main/AndroidManifest.xml` | Launcher activity; cleartext HTTP enabled for the staff-LAN server. |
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
`http://192.168.1.10:8080`) using OkHttp + kotlinx.serialization. Only `GET /health`
exists so far; failures surface as `PosApiException` (HTTP status) or `IOException`.
Timeouts: connect 3s, read 5s, call 10s. The client never queues writes offline;
retries are only for idempotent requests. Add an auth/session layer only with the
PIN sign-in feature, keeping tokens in memory or app-private storage.

## Rules

- **Compose only.** Use `androidx.compose.material3` components; no XML layouts, no
  Views, no AppCompat. Use `ComponentActivity` with `enableEdgeToEdge()`.
- **Theme only through `MaterialTheme` tokens.** Screens read colors
  (`MaterialTheme.colorScheme`), text styles (`MaterialTheme.typography`), shapes
  (`MaterialTheme.shapes`), and motion (`MaterialTheme.motionScheme`), and build
  from Material 3 components. Keep literal `Color(...)`, `TextStyle`/`fontSize`
  overrides, `RoundedCornerShape`, and `MotionScheme` values inside `ui/theme/`, so
  a later brand theme is a change to `OpenPosTheme` alone. Exception:
  `JetBrainsMono` for VND amounts and codes.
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
