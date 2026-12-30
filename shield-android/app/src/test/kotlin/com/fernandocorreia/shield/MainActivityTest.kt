package com.fernandocorreia.shield

import android.graphics.drawable.ColorDrawable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.core.view.WindowCompat
import androidx.lifecycle.ViewModelProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.map.MapContent
import com.fernandocorreia.shield.core.map.MapEvent
import com.fernandocorreia.shield.core.map.MapInsets
import com.fernandocorreia.shield.core.map.MapSurface
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.feature.monitor.MonitorViewModel
import dagger.hilt.android.testing.BindValue
import dagger.hilt.android.testing.HiltAndroidRule
import dagger.hilt.android.testing.HiltAndroidTest
import dagger.hilt.android.testing.HiltTestApplication
import dagger.hilt.android.testing.UninstallModules
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Rule
import org.junit.Test
import org.junit.rules.RuleChain
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

/** The real activity and graph, but not the map: MapLibre's native library can't load on the JVM. */
@HiltAndroidTest
@UninstallModules(MapModule::class)
@RunWith(AndroidJUnit4::class)
@Config(application = HiltTestApplication::class, sdk = [28, 37])
class MainActivityTest {
    private val hilt = HiltAndroidRule(this)
    private val compose = createAndroidComposeRule<MainActivity>()

    @get:Rule val rules: RuleChain = RuleChain.outerRule(hilt).around(compose)

    @BindValue
    val map: MapSurface =
        object : MapSurface {
            @Composable
            override fun Content(
                content: MapContent,
                insets: MapInsets,
                onEvent: (MapEvent) -> Unit,
                modifier: Modifier,
            ) = Box(modifier.background(ShieldColors.canvas))

            override fun frame(box: GeoBox, minimumSpan: Double) = Unit
        }

    @Test @Config(qualifiers = "notnight") fun systemBarIconsAreLightOnALightPhone() = assertDarkWindow()

    @Test @Config(qualifiers = "night") fun systemBarIconsAreLightOnADarkPhone() = assertDarkWindow()

    @Test
    @Config(sdk = [28])
    @Suppress("DEPRECATION")
    fun theNavigationBarIsTheCanvasOnAndroid9() = compose.runOnIdle {
        assertEquals(ShieldColors.canvas.toArgb(), compose.activity.window.navigationBarColor)
    }

    /** What loads events is made by Hilt: a missing piece shows only when a screen asks for it. */
    @Test
    @Config(sdk = [37])
    fun theActivityHasTheMonitorsModel() = compose.runOnIdle {
        assertNotNull(ViewModelProvider(compose.activity)[MonitorViewModel::class.java])
    }

    private fun assertDarkWindow() {
        compose.onNodeWithTag("map-credit").assertExists()
        compose.runOnIdle {
            val window = compose.activity.window
            val bars = WindowCompat.getInsetsController(window, window.decorView)
            assertFalse(bars.isAppearanceLightStatusBars)
            assertFalse(bars.isAppearanceLightNavigationBars)
            assertEquals(ShieldColors.canvas.toArgb(), (window.decorView.background as ColorDrawable).color)
        }
    }
}
