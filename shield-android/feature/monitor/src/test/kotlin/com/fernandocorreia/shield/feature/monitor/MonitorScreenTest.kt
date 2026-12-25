package com.fernandocorreia.shield.feature.monitor

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.UriHandler
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.WindowInsets
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import androidx.core.graphics.Insets
import androidx.core.view.WindowInsetsCompat
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.designsystem.ShieldTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(qualifiers = "w360dp-h800dp-xhdpi")
class MonitorScreenTest {
    @get:Rule val compose = createComposeRule()

    private val opened = mutableListOf<String>()

    private fun show(insets: Insets = Insets.NONE, open: (String) -> Unit = { opened += it }) {
        val browser =
            object : UriHandler {
                override fun openUri(uri: String) = open(uri)
            }
        val bars = WindowInsetsCompat.Builder().setInsets(WindowInsetsCompat.Type.navigationBars(), insets).build()
        compose.setContent {
            DeviceConfigurationOverride(DeviceConfigurationOverride.WindowInsets(bars)) {
                CompositionLocalProvider(LocalUriHandler provides browser) { ShieldTheme { MonitorScreen(FlatMap) } }
            }
        }
    }

    private fun credit() = compose.onNodeWithTag("map-credit")

    /** The links in the credit, in reading order. */
    private fun links() = compose.onAllNodes(hasClickAction(), useUnmergedTree = true)

    @Test
    fun theCreditLinksToItsSources() {
        show()
        credit().assertTextEquals("OpenFreeMap © OpenMapTiles Data from OpenStreetMap")
        links().assertCountEquals(3)
        repeat(3) { links()[it].performClick() }
        assertEquals(
            listOf(
                "https://openfreemap.org",
                "https://www.openmaptiles.org/",
                "https://www.openstreetmap.org/copyright",
            ),
            opened,
        )
    }

    @Test
    fun theCreditClearsABarBelow() {
        show(Insets.of(0, 0, 0, 96)) // 48 dp at xhdpi
        val gap = 800.dp - credit().getUnclippedBoundsInRoot().bottom
        assertTrue("the credit is $gap above the edge", gap >= 48.dp)
    }

    @Test
    fun theCreditClearsABarBesideIt() {
        show(Insets.of(96, 0, 0, 0))
        val left = credit().getUnclippedBoundsInRoot().left
        assertTrue("the credit starts at $left", left >= 48.dp)
    }

    @Test
    fun aCreditLinkWithoutABrowserDoesNothing() {
        show { throw IllegalArgumentException("Can't open $it.") }
        links()[0].performClick()
        credit().assertExists()
    }
}
