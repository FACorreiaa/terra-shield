# Android Phase 1a: App, Checks and Map Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** an Android app that opens on our dark map, with every check running in CI from the first commit.

**Architecture:** a Gradle build in `shield-android/` with Khepri's convention plugins, renamed. Four modules now: `:app`, `:core:designsystem`, `:core:map`, `:feature:monitor`, plus `:core:screenshot` for tests. `:core:map` is the only one that sees MapLibre and hides it behind `MapSurface`. The data side is `2026-12-25-android-phase-1b-data.md`, on its own branch after this one is merged.

**Tech Stack:** Kotlin, Jetpack Compose, Hilt, MapLibre Native (OpenGL), Gradle convention plugins, detekt, ktfmt, Roborazzi, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-24-android-app-design.md`; spike results in `shield-android/docs/spikes/`

## Global Constraints

- Versions are Khepri's (`apps/north/north-android-app/gradle/libs.versions.toml`): AGP 9.5.2, Kotlin 2.4.21, Compose BOM 2026.11.01, Hilt 2.60.1, detekt 2.0.0-alpha.6, ktfmt 0.64, Roborazzi 1.79.0. New library: `org.maplibre.gl:android-sdk-opengl` 13.8.1 only. Copy only the catalog entries that are used.
- minSdk 28, targetSdk 37, compileSdk 37 with minorApiLevel 1, JDK 21.
- Package root and application id `com.fernandocorreia.shield`; debug adds `.debug`. App name "Evenwatch". Plugin ids `shield.*`.
- Dark only, English only. No colour in a view: add a token.
- No secrets and no private paths: the repository is public. Release builds stay unsigned until the owner makes an upload key (Phase 2).
- Tests never call the production API, a real feed or a tile server. Exception: the device tests in Task 5 load real tiles, as the spike did.
- Run device tests only on `shield28` and `shield37`, with `ANDROID_SERIAL` set. The other emulators belong to other sessions.
- `shield-android/spikes` stays untouched. Phase 2 deletes it, after taking the sheet and the markers.

## Review Focus

1. The phone is offline at first start: the app opens on the dark canvas with the credit, and does not crash or show a white screen (Task 5).
2. The phone is rotated or folded while the map moves: the same map view stays, at the same place (Task 5).
3. The phone uses the light system theme: status and navigation bar icons are still light on our dark map, on Android 9 too (Task 4).
4. Font size 200%: the map credit wraps and stays readable, clear of the navigation handle (Task 4).
5. A release build, shrunk by R8, starts and draws the map (Task 6).

---

### Task 1: Build, checks and CI

CI on Linux is the one thing this Mac can't prove, so it comes first, on an app with nothing in it.

**Files:**
- Create: `shield-android/{settings.gradle.kts,build.gradle.kts,gradle.properties,gradlew,gradlew.bat}`, `shield-android/gradle/` (wrapper and `libs.versions.toml`)
- Create: `shield-android/build-logic/` from Khepri's: `Shared`, `QualityPlugin`, `AndroidApplicationPlugin`, `AndroidLibraryPlugin`, `CorePlugin` (both classes), `KotlinJvmPlugin`, `ComposePlugin`, `HiltPlugin`, `ScreenshotPlugin`, a new `DeviceTestPlugin`, and `detekt-rules` with `NoNotNullAssertion`, `NoHardcodedUiText`, `UseAppClock` and their tests
- Create: `shield-android/config/{detekt/detekt.yml,lint/lint.xml}`, `shield-android/tools/{check_api_level.py,test_check_api_level.py}`
- Create: `shield-android/app/` with an empty `MainActivity`
- Create: `.github/workflows/ci-android.yml`

**Interfaces:**
- Produces: plugin ids `shield.android.application`, `shield.android.library`, `shield.kotlin.jvm`, `shield.core`, `shield.core.jvm`, `shield.compose`, `shield.hilt`, `shield.screenshot`, `shield.device-test`, `shield.quality`. A library's namespace is `com.fernandocorreia.shield` + its path with dots.

- [ ] **Step 1: Copy and rename.** Replace `khepri` with `shield` in ids, packages and the detekt rule set. Leave out `RoomPlugin`, `FeaturePlugins`, `SyncContractTask`, `ModuleGraphPlugin` (Task 2 writes ours), `AccountStateNeedsCleaner`, `checkTranslations` and the string tools. Remove the "all four locales" wording from `NoHardcodedUiText` and `MissingTranslation` from Lint's errors. `allowedCompositionLocals` starts empty. detekt, ktfmt and Spotless skip `**/*.gen.kt` and `spikes/`. Khepri has no device tests, so `DeviceTestPlugin` is ours: it sets `testInstrumentationRunner` to `androidx.test.runner.AndroidJUnitRunner` and adds the Compose BOM, `ui-test-junit4` and `androidx.test.ext:junit` to `androidTestImplementation`, as in `spikes/map/build.gradle.kts`.
- [ ] **Step 2: Run the copied tests.** `cd shield-android && ./gradlew :detekt-rules:test testTools` (`testTools` runs `python3 -m unittest discover -s tools`). Expected: PASS.
- [ ] **Step 3: `./gradlew check :app:assembleDebug`.** Expected: BUILD SUCCESSFUL.
- [ ] **Step 4: Prove each gate fails.** One at a time, then undo: a `!!` in `MainActivity` (detekt), a badly indented line (Spotless), `Text("Hello")` (detekt). Expected: `check` fails and names the file each time. Record the three messages in the PR.
- [ ] **Step 5: Write `ci-android.yml`.** Triggers: push to `main` and PRs to `main`, on paths `shield-android/**`, `backend/api/openapi.yaml`, `fixtures/api/**`, `design/tokens.json`, `scripts/generate-tokens.mjs`, and the workflow itself. One job `check` on `ubuntu-latest`, `timeout-minutes: 45`, `permissions: contents: read`, concurrency as in `ci-web.yml`, `actions/checkout@v7`, Temurin 21, `gradle/actions/setup-gradle`, then in `shield-android`: `./gradlew check :app:assembleDebug --continue`. Upload `**/build/reports/`, `**/build/test-results/` and `**/build/outputs/roborazzi/` on failure, 7 days. No secrets.
- [ ] **Step 6: Commit `android: build, checks and CI`, push, open a draft PR.** Expected: the `check` job passes on GitHub. Do not start Task 2 before it does.

### Task 2: Module graph

**Files:**
- Create: `shield-android/build-logic/convention/src/main/kotlin/com/fernandocorreia/shield/buildlogic/ModuleGraph.kt` and `ModuleGraphPlugin.kt`
- Test: `shield-android/build-logic/convention/src/test/kotlin/com/fernandocorreia/shield/buildlogic/ModuleGraphTest.kt`

**Interfaces:**
- Produces: `fun moduleGraphViolations(edges: List<String>): List<String>` (edges as `":a -> :b"`), and the task `assertModuleGraph`, part of `check`.

The allowed edges:

| From | To |
|---|---|
| `:app` | any `:core:*`, any `:feature:*` |
| `:feature:<x>` | `:core:{model,data,map,designsystem,ui,telemetry}` |
| `:core:api` | nothing |
| `:core:network` | `:core:{model,api}` |
| `:core:data` | `:core:{model,api,network}` |
| `:core:map` | `:core:{model,designsystem}` |
| `:core:ui` | `:core:{model,designsystem}` |
| `:core:{designsystem,telemetry,testing}` | `:core:model` |
| `:core:screenshot` | `:core:designsystem` |

- [ ] **Step 1: Give build-logic a test setup** (Khepri's has none): JUnit 6 and `useJUnitPlatform()` in `convention/build.gradle.kts`. Then write the failing test.

```kotlin
@Test
fun `allowed edges pass`() =
    assertEquals(
        emptyList<String>(),
        moduleGraphViolations(listOf(":app -> :core:network", ":feature:ask -> :core:data", ":core:map -> :core:model")),
    )

@ParameterizedTest
@ValueSource(
    strings =
        [
            ":feature:monitor -> :core:api",
            ":feature:monitor -> :core:network",
            ":feature:monitor -> :feature:ask",
            ":core:model -> :core:designsystem",
            ":core:map -> :core:data",
        ]
)
fun `a forbidden edge is named`(edge: String) = assertEquals(listOf("not allowed: $edge"), moduleGraphViolations(listOf(edge)))
```

- [ ] **Step 2: Run it.** `./gradlew -p build-logic :convention:test`. Expected: FAIL, `moduleGraphViolations` unresolved.
- [ ] **Step 3: Implement it**, and the plugin that feeds it every project edge outside test, detekt and lint configurations, as Khepri's does. The root `check` depends on it through `gradle.includedBuild("build-logic").task(":convention:test")`; see it run in `./gradlew check`'s output.
- [ ] **Step 4: A check for MapLibre.** Only `:core:map` may declare a dependency in the group `org.maplibre.gl`; anything else is `":x declares org.maplibre.gl"` from the same task. Test it as a second function, `mapLibreViolations(declaring: List<String>): List<String>`: `[":core:map"]` gives nothing, `[":app"]` gives one line.
- [ ] **Step 5: Run `./gradlew check`.** Expected: PASS, with `Module graph OK`.
- [ ] **Step 6: Commit** `android: module graph check`.

### Task 3: Design tokens and theme

**Files:**
- Modify: `scripts/generate-tokens.mjs` (a new output after the web ones; correct the header comment, which lists only Apple)
- Create (generated, committed): `shield-android/core/designsystem/src/main/kotlin/com/fernandocorreia/shield/core/designsystem/Tokens.gen.kt`
- Create: `shield-android/core/designsystem/build.gradle.kts`, `.../designsystem/ShieldTheme.kt`
- Modify: `.github/workflows/ci-android.yml`
- Test: `shield-android/core/designsystem/src/test/kotlin/com/fernandocorreia/shield/core/designsystem/TokensTest.kt`

**Interfaces:**
- Produces: `object ShieldColors` (one `Color` per entry in `colors`, plus `severityMinor` to `severityExtreme` and the `kind` colours), `ShieldSpace.s1` to `s10`, `ShieldRadius.xs` to `pill` (both `Dp`), `ShieldAlpha` (`Float`), `ShieldMotion` (milliseconds as `Int`; `springResponse` and `springDamping` as `Float`), `ShieldType` (one `TextStyle` per entry in `type.scale`: size and tracking in `sp`, weight, `fontFeatureSettings = "tnum"` where `digits` is monospaced), and `@Composable fun ShieldTheme(content: @Composable () -> Unit)`.
- The font is the phone's own, as SF is on iPhone. Severity and hazard-type mappings come in Phase 2, with the first marker that needs them.

- [ ] **Step 1: Write the failing test.** Read `design/tokens.json` (path passed as a system property and declared as a test input) and assert: `ShieldColors.canvas` equals `colors.canvas.dark`, `ShieldColors.severityExtreme` equals `severity.extreme.dark`, `ShieldSpace.s4 == 16.dp`, `ShieldRadius.lg == 18.dp`, `ShieldAlpha.hairlineStrong == 0.14f`, and each `type.scale` entry has a `ShieldType` style with its size.
- [ ] **Step 2: Run it.** `./gradlew :core:designsystem:testDebugUnitTest`. Expected: FAIL, unresolved references.
- [ ] **Step 3: Add the Kotlin output to the generator**, then `node scripts/generate-tokens.mjs`. `ShieldTheme` wraps `MaterialTheme` with a dark colour scheme built from the tokens; views use the `Shield*` objects.
- [ ] **Step 4: Run** the test and `node scripts/generate-tokens.mjs --check`. Expected: PASS, `tokens up to date`, and `git diff --stat` shows no change to the Apple or web outputs.
- [ ] **Step 5: CI.** Add `node scripts/generate-tokens.mjs --check` as a step before Gradle in `ci-android.yml`.
- [ ] **Step 6: Commit** `android: design tokens and theme`.

### Task 4: The first screen, with a stand-in map

**Files:**
- Create: `shield-android/core/map/src/main/kotlin/com/fernandocorreia/shield/core/map/{MapSurface.kt,MapInsets.kt}`
- Create: `shield-android/core/screenshot/` (Khepri's `ScreenshotHarness`)
- Create: `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/{MonitorScreen.kt,MapCredit.kt}` and `res/values/strings.xml`
- Create: `shield-android/app/src/main/kotlin/com/fernandocorreia/shield/{ShieldApplication,MapModule}.kt`
- Modify: `shield-android/app/` (`MainActivity`, manifest, theme, icon)
- Test: `feature/monitor/src/test/.../MonitorScreenTest.kt`, `MonitorScreenshotTest.kt`; `app/src/test/.../MainActivityTest.kt`

**Interfaces:**
- Produces:

```kotlin
/** The pixels each side of the map that panels cover. */
public data class MapInsets(val left: Int = 0, val top: Int = 0, val right: Int = 0, val bottom: Int = 0)

/** The map, without MapLibre in sight. Screenshot tests put a flat colour here: Roborazzi can't draw a GL surface. */
public interface MapSurface {
    @Composable public fun Content(insets: MapInsets, modifier: Modifier)
}
```
- `@Composable fun MonitorScreen(map: MapSurface, modifier: Modifier = Modifier)`
- `@HiltAndroidApp class ShieldApplication`, named in the manifest. `MainActivity` is an `@AndroidEntryPoint` and gets its `MapSurface` by injection from `MapModule` (`ActivityComponent`, `@ActivityScoped`): a flat colour in this task, `MapHost` from Task 5. MapLibre's native library can't load on the JVM, so `MainActivityTest` replaces `MapModule` with the flat colour for good.

- [ ] **Step 1: Write the failing tests.**
  - `theCreditLinksToItsSources`: the credit shows "OpenFreeMap © OpenMapTiles Data from OpenStreetMap", with links to `https://openfreemap.org`, `https://www.openmaptiles.org/` and `https://www.openstreetmap.org/copyright`.
  - `theCreditClearsTheNavigationBar`: with a 48 dp bottom inset, the credit's bottom edge is at least 48 dp above the screen's; with a 48 dp left inset (landscape with three buttons, or a camera cutout), its left edge is at least 48 dp in.
  - `aCreditLinkWithoutABrowserDoesNothing`: with a `UriHandler` that throws `IllegalArgumentException`, a tap does not crash.
  - `systemBarIconsAreLight` (`MainActivityTest`, at SDK 28 and 37 in both system themes): `isAppearanceLightStatusBars` and `isAppearanceLightNavigationBars` are false. On SDK 28 the navigation bar colour is `ShieldColors.canvas`.
  - Screenshots `monitor`, `monitor-font-200` and `monitor-landscape`.
- [ ] **Step 2: Run them.** Expected: FAIL, `MonitorScreen` unresolved.
- [ ] **Step 3: Implement.** `MonitorScreen` is the map edge to edge with `MapCredit` bottom left. `MainActivity` calls `enableEdgeToEdge` with dark `SystemBarStyle`s. The window background is `canvas`, so the start is never white. The harness is Khepri's without appearance and language. Its `redraw()` flips light and dark, which we don't have: replace that with a counter read inside a `drawWithContent` around the content.
- [ ] **Step 4: Icon.** An adaptive launcher icon from `design/brand/evenwatch/icon.svg`, with a monochrome layer. Look at it in a circle and a rounded square.
- [ ] **Step 5: Run** `./gradlew recordRoborazziDebug`, look at all three images, then `./gradlew check`. Expected: PASS here and in CI, which compares the images on Linux.
- [ ] **Step 6: Commit** `android: monitor screen`.

### Task 5: The real map

**Files:**
- Create: `shield-android/core/map/src/main/kotlin/com/fernandocorreia/shield/core/map/MapHost.kt`
- Create (generated, committed): `shield-android/core/map/src/main/assets/basemap.json`
- Modify: `shield-android/app/` (manifest, `MainActivity`), `.github/workflows/ci-web.yml`
- Test: `shield-android/core/map/src/androidTest/kotlin/com/fernandocorreia/shield/core/map/MapHostTest.kt` (the map alone), `shield-android/app/src/androidTest/kotlin/com/fernandocorreia/shield/MainActivityDeviceTest.kt` (what needs the real activity)

**Interfaces:**
- Consumes: `MapSurface`, `MapInsets`; the spike's `MapHost`, minus markers, clusters and frame statistics
- Produces: `class MapHost(context: Context) : MapSurface, DefaultLifecycleObserver` with `val ready: Boolean` (Compose state), `val styleErrors: List<String>`, and, so that `:app`'s tests need no MapLibre, `val view: View`, `val center: Coordinate?` and `fun clearTileCache(onDone: () -> Unit)`. `Coordinate(latitude, longitude)` is the first type in `:core:model`; create that module here with `shield.core.jvm`

- [ ] **Step 1: Export the style.** From `shield-app-web/apps/web`: `vpx ./tools/export-basemap.ts ../../../shield-android/core/map/src/main/assets/basemap.json`. In `ci-web.yml`, add the same command with `--check` to the job "Tokens and API client are current" (as `../../node_modules/.bin/vpx`, so it does not depend on the path), and the file to the workflow's paths: the web owns the style, so a web change must fail when the copy is stale.
- [ ] **Step 2: Write the failing device tests.**
  - `MapHostTest`: `basemapLoadsWithoutStyleErrors`, `theMapComesToRest` and `theMapViewIsHiddenFromTalkBack`, from `SpikeTest`.
  - `MainActivityDeviceTest`: `oneMapViewSurvivesASizeChange`, from `SpikeTest`: the same `view` and the same centre within 0.01° after a change to 900 × 600 dp.
  - `MapHostTest`: `insetsWaitForTheCamera`: new insets during a 4 s camera move are applied after it, and the move ends where it was going. This is `theInsetFollowsTheSheet` without the sheet.
  - `MainActivityDeviceTest`: `opensOffline`: with Wi-Fi and mobile data off (`svc wifi disable`, `svc data disable`, which work on Android 9 too) and `clearTileCache()` done, `MainActivity` shows the credit and `ready` becomes true within 5 s (the style is a file in the app), so the background is our canvas. First check that the network really is off: a connection to a public host must fail, or the test proves nothing. An `@After` turns both on again.
- [ ] **Step 3: Implement.** The four traps in `shield-android/CLAUDE.md` apply: `MapLibre.getInstance` first, compare insets with the last ones applied, apply them only when the camera is idle, hide the view from accessibility. MapLibre's own logo and attribution are off, because `MapCredit` replaces them. The start position is latitude 20, longitude 0, zoom 1.
- [ ] **Step 4: Manifest.** `<uses-feature android:glEsVersion="0x00030000" android:required="true" />`; `INTERNET` (in `core/map`'s manifest, since its own tests need it too); `configChanges="screenSize|smallestScreenSize|screenLayout|orientation|uiMode|keyboard|keyboardHidden|navigation"`, so that plugging in a keyboard doesn't reload the map either (not `density`: MapLibre reads it once, so the activity must restart); `android:allowBackup="false"` until there are preferences to back up (Phase 3).
- [ ] **Step 5: Run `./gradlew check`:** `MainActivityTest` still passes, with the flat colour. **Then the device tests** on `shield37`, then `shield28` (start it with `-gpu host -feature GLESDynamicVersion`; `wm density 380` for the size change). Expected: all pass on both. Save the output for the PR.
- [ ] **Step 6: Commit** `android: the map`.

### Task 6: Release build and documents

**Files:**
- Modify: `shield-android/app/build.gradle.kts`, `.github/workflows/ci-android.yml`
- Create: `shield-android/app/proguard-rules.pro`, `shield-android/app/src/{debug,minified}/{AndroidManifest.xml,res/xml/network_security_config.xml}`, `shield-android/README.md`
- Modify: `shield-android/CLAUDE.md`, `README.md`, `docs/BACKLOG.md`

- [ ] **Step 1: Build types.** `release` runs R8 and shrinks resources, with `API_BASE_URL` `https://shield-api.facorreia.com`. `debug` uses `http://10.0.2.2:<port>`, from `SHIELD_API_PORT`, else 8080. `minified` is `release` against that local address, signed with the debug key, never uploaded. Cleartext and `ACCESS_LOCAL_NETWORK` (Android 17 needs it to reach a local address) exist only in `debug` and `minified`.
- [ ] **Step 2: `verifyReleaseManifest`**, from Khepri, as part of `check`: fails when the release manifest asks for `ACCESS_LOCAL_NETWORK` or allows cleartext, or when `API_BASE_URL` is not https. Prove it: move the permission into `src/main` and see `check` fail with `release must not ask for ACCESS_LOCAL_NETWORK`, then undo.
- [ ] **Step 3: Run the shrunk app.** `./gradlew :app:installMinified` on both emulators. Expected: the map draws, no crash in logcat. This proves R8 for the map only. The API's classes are checked in Phase 2, with the first screen that loads events; until then R8 removes them as unused. Keep rules only for what fails without them, each with a comment.
- [ ] **Step 4: CI** also runs `:app:assembleRelease`.
- [ ] **Step 5: Documents.** `shield-android/CLAUDE.md`: status, the commands, and this rule in place of "UI text still goes in string resources": *Sentences that `shield-core` builds in Swift are built in `core:model`, in English, with their tests ported. Every other word on screen is a string resource.* README: how to build, run against a local API, and run device tests. Include that Android 17 asks for the local network at run time, and that without `adb shell pm grant com.fernandocorreia.shield.debug android.permission.ACCESS_LOCAL_NETWORK` calls time out with no message. Maestro flows start in Phase 2, with the first path worth following. `BACKLOG.md`: A1 gets a line for each half.
- [ ] **Step 6: Commit** `android: release build and documents`. Fable reviews the whole branch, then the PR leaves draft. The owner merges.
