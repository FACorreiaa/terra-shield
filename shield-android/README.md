# Evenwatch for Android

Kotlin and Jetpack Compose. It mirrors the iPhone app; what is still missing is in `docs/parity-checklist.md`. Rules and traps: `CLAUDE.md`.

## Build

You need JDK 21 and the Android SDK (platform 37.1). Set `ANDROID_HOME`, or `sdk.dir` in `local.properties`.

```bash
./gradlew :app:installDebug     # on the connected phone or emulator
./gradlew check                 # CI runs this, the token check, and the debug and release builds
./gradlew spotlessApply         # formats the code
./gradlew recordRoborazziDebug  # new reference images; look at each one before you commit it
```

| Build type | What for | API |
|---|---|---|
| `debug` | daily work | local |
| `minified` | release code, shrunk by R8, signed with the debug key; never uploaded | local |
| `release` | Google Play; unsigned until there is an upload key | `https://shield-api.facorreia.com` |

## A local API

`debug` and `minified` call port 8080 of the developer's machine, which an emulator reaches at `10.0.2.2`. In `backend/`: `make db-up migrate`, then `make run` and `make worker`. Set `SHIELD_API_PORT` when you build if the API uses another port.

From Android 17 an app may reach a local address only after the person allows it. Until then calls time out and say nothing:

```bash
adb shell pm grant com.fernandocorreia.shield.debug android.permission.ACCESS_LOCAL_NETWORK
```

For `minified`, the id ends in `.minified`.

## Device tests

They show what the JVM can't: the real map. CI doesn't run them, so run them on Android 9 and Android 17 before a change to `core:map` or `MainActivity` is merged.

```bash
ANDROID_SERIAL=emulator-5554 ./gradlew :core:map:connectedDebugAndroidTest :app:connectedDebugAndroidTest
```

- Always set `ANDROID_SERIAL`: without it they run on every connected device.
- They load real map tiles, and one turns the device's network off and on again. Use an emulator, not your phone.
- Start an Android 9 emulator with `-gpu host -feature GLESDynamicVersion`, or it has no OpenGL ES 3.0.
- The size-change test needs room for 900 × 600 dp. On a small emulator, first run `adb shell wm density 380`.

`LocalApiTest` needs the local API above, with events in its database, and is skipped unless you ask for it:

```bash
ANDROID_SERIAL=emulator-5554 ./gradlew :app:connectedDebugAndroidTest -Pandroid.testInstrumentationRunnerArguments.localApi=true
```

Maestro flows start in Phase 2, with the first path worth following.
