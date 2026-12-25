package com.fernandocorreia.shield.core.screenshot

import android.graphics.BitmapFactory
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.junit4.ComposeContentTestRule
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.unit.Density
import com.dropbox.differ.SimpleImageComparator
import com.fernandocorreia.shield.core.designsystem.ShieldTheme
import com.github.takahirom.roborazzi.ExperimentalRoborazziApi
import com.github.takahirom.roborazzi.RoborazziOptions
import com.github.takahirom.roborazzi.RoborazziTaskType
import com.github.takahirom.roborazzi.ThresholdValidator
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File

/**
 * Draws one composition in [ShieldTheme] at a [fontScale] and captures it to `src/test/screenshots/<name>.png` in the
 * module under test. A second `setContent` in one test draws blank frames, so call [show] once per test, then change
 * the font scale or the state that the content reads, then [capture].
 */
public class ScreenshotHarness(private val compose: ComposeContentTestRule) {
    public var fontScale: Float by mutableFloatStateOf(1f)

    private var redraws by mutableIntStateOf(0)

    public fun show(content: @Composable () -> Unit) {
        compose.setContent {
            val density = LocalDensity.current
            CompositionLocalProvider(LocalDensity provides Density(density.density, fontScale)) {
                Box(Modifier.drawWithContent { if (redraws >= 0) drawContent() }) { ShieldTheme(content) }
            }
        }
        compose.waitForIdle()
    }

    public fun capture(name: String) {
        awaitDrawn(name)
        compose.onRoot().captureRoboImage("src/test/screenshots/$name.png", roborazziOptions = OPTIONS)
    }

    /**
     * On a busy machine a window can be captured before its content is drawn: one flat colour, its own background. So
     * the same capture is tried first, with a redraw after each miss, until it shows more than that. It stays empty
     * without one. A screen that never draws fails here, so no run records an empty reference image.
     */
    private fun awaitDrawn(name: String) {
        val file = File.createTempFile("probe", ".png")
        try {
            repeat(DRAW_ATTEMPTS) {
                compose.waitForIdle()
                compose.onRoot().captureRoboImage(file, roborazziOptions = PROBE)
                if (!isFlat(file)) return
                println("ScreenshotHarness: nothing drawn yet, attempt ${it + 1}")
                redraws++
            }
            error("$name: nothing drawn after $DRAW_ATTEMPTS attempts")
        } finally {
            file.delete()
        }
    }

    private fun isFlat(file: File): Boolean {
        val image = BitmapFactory.decodeFile(file.path)
        val pixels = IntArray(image.width * image.height)
        image.getPixels(pixels, 0, image.width, 0, 0, image.width, image.height)
        return pixels.all { it == pixels[0] }
    }

    private companion object {
        const val DRAW_ATTEMPTS = 5

        /** Always writes its file, whether the run records or verifies. */
        @OptIn(ExperimentalRoborazziApi::class) val PROBE = RoborazziOptions(taskType = RoborazziTaskType.Record)

        /**
         * Linux and macOS antialias a curve up to 2 levels in 255 apart per channel, just over Roborazzi's 0.007. Two
         * levels on all four channels are 0.0157; no pixel may differ by more.
         */
        val OPTIONS =
            RoborazziOptions(
                compareOptions =
                    RoborazziOptions.CompareOptions(
                        imageComparator = SimpleImageComparator(maxDistance = 0.016F),
                        resultValidator = ThresholdValidator(0F),
                    )
            )
    }
}
