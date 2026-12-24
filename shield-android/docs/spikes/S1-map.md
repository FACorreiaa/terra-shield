# S1: Map, sheet, clusters and TalkBack

- **Date:** 2026-12-24
- **Devices:** emulators only: Android 9 (Pixel 6 size) and Android 17 (Pixel 8 size), arm64. No real phone yet.
- **Libraries:** MapLibre Native 13.8.1 (`android-sdk` for Vulkan, `android-sdk-opengl`), Compose BOM 2026.11.01, AGP 9.5.2.

## Question

Can one screen hold the web's basemap, our own clusters, a three-stop sheet and TalkBack nodes, on the oldest and newest Android we support? Vulkan or OpenGL?

## What was tried

`spikes/map`: 500 generated points over the exported `basemap.json`, laid out by `layoutMarkers` each time the camera settles. Eight device tests in `SpikeTest.kt`, plus gestures by hand.

```
ANDROID_SERIAL=<emulator> ./gradlew :map:connectedDebugAndroidTest [-PmapRenderer=vulkan]
```

The Android 9 emulator needs two settings, neither of which is about the app:
- `-gpu host -feature GLESDynamicVersion`, or it offers OpenGL ES 2.0 only.
- `adb shell wm density 380` for the size change test, because Android 9 caps `wm size` at twice the screen's width.

## Result

**Pass, with OpenGL.** All eight tests pass on both versions.

| | Vulkan (MapLibre's default) | OpenGL |
|---|---|---|
| Android 17 | Draws; the five tests that existed then pass | Draws; 8 of 8 tests pass |
| Android 9 | **Dies at start**: `vk::createInstanceUnique: ErrorIncompatibleDriver` | Draws; 8 of 8 tests pass |
| arm64 library | 13.1 MB | 11.1 MB |
| Frame time while panning 500 points, Android 17 | median 16 ms, 95% 20 to 26 ms | median 6 to 7 ms, 95% 9 to 47 ms |

- The Vulkan error is thrown on MapLibre's own render thread, so the app can't catch it. This emulator says it has Vulkan 1.1 and still fails, so a check of the device's features would not help. We don't know how many real phones behave like that.
- The frame times come from debug builds on emulators, on a Mac that was busy with other work. They show that both are usable, not which is faster: Vulkan's figure probably includes waiting for the screen.
- **The basemap matches the web's**: same places, labels and colours ([Android](images/android17-peek.png), [web](images/web-basemap.png)). Province borders are slightly stronger on Android. No style errors.
- **The sheet works**: [peek](images/android17-peek.png), [medium](images/android17-medium.png) and large. The list scrolls only at large and hands the drag back at its top. A sheet dragged during a fling leaves the fling alone, and the map's bottom inset ends equal to the sheet's height.
- **One map view survives** a change to 900 × 600 dp, with its centre and selection, in the [side panel layout](images/android17-side.png).
- **TalkBack** hears the markers and not MapLibre's own description. Checked by reading the accessibility tree as TalkBack does, not by listening to TalkBack.

Time for `layoutMarkers`, debug build on Android 17:

| Points | Mac, warmed up | Android 17 emulator |
|---|---|---|
| 500 | not measured | 9 to 22 ms, once 57 ms |
| 5,000 | median 4.7 ms, worst 33 ms | 37 to 99 ms |

The target was 16 ms. 5,000 points miss it.

### Traps found

1. `cameraPosition.padding` comes back rounded. Comparing it with the insets we want never matches, and each correction ends in another "camera idle", for ever. Remember the insets last applied instead.
2. `MapLibre.getInstance` must run before any MapLibre object is made, including a `GeoJsonSource`.
3. Marker nodes must go when the sheet covers the map, or TalkBack finds markers nobody can see.
4. Gradle runs device tests on every connected device. Always set `ANDROID_SERIAL`.

## Decision

- **OpenGL**, from `org.maplibre.gl:android-sdk-opengl`. The manifest requires OpenGL ES 3.0, so Play does not offer the app to phones that can't draw the map.
- **minSdk 28 stands.**
- **`layoutMarkers` runs off the main thread**, in both places it is called: when the camera settles and when events change. The result is dropped if a newer one has started.
- **Radii stay at 40 dp (cluster) and 28 dp (collision)**, not final: the spike's points were random. Compare with the iPhone on real events in Phase 2.

## Follow-ups

- Phase 1: light status bar icons (`enableEdgeToEdge` picks dark ones over our dark map), and a dark navigation bar on Android 9.
- Phase 2: TalkBack nodes for clusters too. The spike has them for markers only.
- Phase 2: listen with TalkBack itself, and measure frames in a release build on a real phone. Look at Vulkan again if OpenGL turns out slow there.
