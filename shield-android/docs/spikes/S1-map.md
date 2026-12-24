# S1: Map, sheet, clusters and TalkBack

- **Date:** 2026-12-24
- **Devices:** emulators only: Android 9 (Pixel 6 size) and Android 17 (Pixel 8 size), arm64. No real phone yet.
- **Libraries:** MapLibre Native 13.8.1 (`android-sdk` for Vulkan, `android-sdk-opengl`), Compose BOM 2026.11.01, AGP 9.5.2.

## Question

Can one screen hold the web's basemap, our own clusters, a three-stop sheet and TalkBack nodes, on the oldest and newest Android we support? Vulkan or OpenGL?

## What was tried

`spikes/map`: 500 generated points over the exported `basemap.json`, laid out by `layoutMarkers` each time the camera settles. Nine device tests in `SpikeTest.kt`, plus gestures by hand. The output is in [S1-log.txt](S1-log.txt).

```
ANDROID_SERIAL=<emulator> ./gradlew :map:connectedDebugAndroidTest [-PmapRenderer=vulkan]
```

The Android 9 emulator needs two settings, neither of which is about the app:
- `-gpu host -feature GLESDynamicVersion`, or it offers OpenGL ES 2.0 only.
- `adb shell wm density 380` for the size change test, because Android 9 caps `wm size` at twice the screen's width.

## Result

**Pass, with OpenGL.** All nine tests pass on both versions.

| | Vulkan (MapLibre's default) | OpenGL |
|---|---|---|
| Android 17 | Draws; 9 of 9 tests pass | Draws; 9 of 9 tests pass |
| Android 9 | **Dies at start**: `vk::createInstanceUnique: ErrorIncompatibleDriver` | Draws; 9 of 9 tests pass |
| arm64 library | 13.1 MB | 11.1 MB |
| Median frame while panning 500 points, Android 17 | 14 to 16 ms | 6 to 14 ms |

- The Vulkan error is thrown on MapLibre's own render thread, so the app can't catch it. This emulator says it has Vulkan 1.1 and still fails, so a check of the device's features would not help. We don't know how many real phones behave like that.
- The frame times come from debug builds on emulators, on a Mac that was busy with other work. Single frames took up to 80 ms on Android 17 and over 100 ms on Android 9. The figures change several times over with the Mac's load, so they say nothing certain about a real phone, nor about which renderer is faster.
- **The basemap matches the web's**: same places, labels and colours ([Android](images/android17-peek.png), [web](images/web-basemap.png)). Province borders are slightly stronger on Android. No style errors.
- **The sheet works**: [peek](images/android17-peek.png), [medium](images/android17-medium.png) and [large](images/android17-large.png). The list scrolls only at large and hands the drag back at its top. When the sheet comes to rest while the map is still moving, the map finishes its move, and its bottom inset ends equal to the sheet's height. The test uses a camera animation for that, not a finger's fling.
- **One map view survives** a change to 900 × 600 dp, with its centre and selection, in the [side panel layout](images/android17-side.png).
- **TalkBack** hears the markers and not MapLibre's own description. Checked by reading the accessibility tree as TalkBack does, not by listening to TalkBack.

Time for `layoutMarkers`:

| Points | Mac, warmed up | Android 17 emulator, debug build |
|---|---|---|
| 500 | not measured | 9 to 51 ms |
| 5,000 | median 4.7 ms, worst 33 ms | 37 to 74 ms |

The target was 16 ms. 5,000 points miss it.

### Traps found

1. `cameraPosition.padding` comes back rounded. Comparing it with the insets we want never matches, and each correction ends in another "camera idle", for ever. Remember the insets last applied instead.
2. `MapLibre.getInstance` must run before any MapLibre object is made, including a `GeoJsonSource`.
3. Marker nodes must go when the sheet covers the map, or TalkBack finds markers nobody can see.
4. Gradle runs device tests on every connected device. Always set `ANDROID_SERIAL`.

## Decision

- **OpenGL**, from `org.maplibre.gl:android-sdk-opengl`. The app's manifest will require OpenGL ES 3.0 (Phase 1), so Play does not offer the app to phones that can't draw the map.
- **minSdk 28 stands.**
- **`layoutMarkers` runs off the main thread**, in both places it is called: when the camera settles and when events change. The result is dropped if a newer one has started.
- **Radii stay at 40 dp (cluster) and 28 dp (collision)**, not final: the spike's points were random. Compare with the iPhone on real events in Phase 2.

## Follow-ups

- Phase 1: light status bar icons (`enableEdgeToEdge` picks dark ones over our dark map), and a dark navigation bar on Android 9.
- Phase 1, in `layoutMarkers`: take the server's clusters as fixed obstacles, and use a cluster's real size (36 to 56 dp) when it hides markers. With one 28 dp radius, markers overlap large bubbles.
- Phase 5: the side panel layout needs insets for the status bar and the navigation handle. In the spike the map credit runs into the handle.
- Phase 2: draw clusters under hazards, as on iPhone (ADR 27). The spike draws them on top.
- Phase 2: TalkBack nodes for clusters too, and always one for the selected marker. The spike has the 50 most severe markers only.
- Phase 2: on a real phone, fling the map and pull the sheet up at once.
- Phase 2: listen with TalkBack itself, and measure frames in a release build on a real phone. Look at Vulkan again if OpenGL turns out slow there.
