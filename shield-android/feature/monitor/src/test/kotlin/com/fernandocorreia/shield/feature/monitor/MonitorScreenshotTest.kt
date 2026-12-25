package com.fernandocorreia.shield.feature.monitor

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.screenshot.ScreenshotHarness
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(AndroidJUnit4::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(qualifiers = "w360dp-h800dp-xhdpi")
class MonitorScreenshotTest {
    @get:Rule val compose = createComposeRule()

    private val shots = ScreenshotHarness(compose)

    @Test
    fun portrait() {
        shots.show { MonitorScreen(FlatMap) }
        shots.capture("monitor")
        shots.fontScale = 2f
        shots.capture("monitor-font-200")
    }

    @Test
    @Config(qualifiers = "w800dp-h360dp-land-xhdpi")
    fun landscape() {
        shots.show { MonitorScreen(FlatMap) }
        shots.capture("monitor-landscape")
    }
}
