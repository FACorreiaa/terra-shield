package com.fernandocorreia.shield.core.map

import android.accessibilityservice.AccessibilityServiceInfo
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.Drawable
import android.os.ParcelFileDescriptor
import android.os.Process
import android.view.accessibility.AccessibilityNodeInfo
import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.maplibre.android.camera.CameraUpdateFactory
import org.maplibre.android.geometry.LatLng

/** The map alone, with real tiles. */
@RunWith(AndroidJUnit4::class)
class MapHostTest {
    @get:Rule val rule = createAndroidComposeRule<ComponentActivity>()

    private lateinit var host: MapHost
    private var insets by mutableStateOf(MapInsets())
    private var coverAtStart: Drawable? = null

    @Before
    fun showTheMap() {
        makeTheMap()
        rule.setContent {
            Box {
                host.Content(MapContent(), insets, {}, Modifier.fillMaxSize())
                Box(Modifier.size(48.dp).semantics { contentDescription = BESIDE })
            }
        }
        rule.waitUntil(START) { onMain { host.ready } }
    }

    private fun makeTheMap() = onMain {
        host = MapHost(rule.activity)
        coverAtStart = host.view.foreground
        rule.activity.lifecycle.addObserver(host)
    }

    private fun <T> onMain(read: () -> T): T = rule.runOnUiThread(read)

    private fun shell(command: String): String {
        val output = InstrumentationRegistry.getInstrumentation().uiAutomation.executeShellCommand(command)
        return ParcelFileDescriptor.AutoCloseInputStream(output).bufferedReader().use { it.readText() }
    }

    private fun bottomPadding(): Double = onMain { host.map?.cameraPosition?.padding?.get(3) ?: 0.0 }

    /** MapLibre covers the map with a colour until it has drawn, and its own choice is a pale beige. */
    @Test
    fun theMapIsNeverPaleWhileItLoads() =
        assertEquals(ShieldColors.canvas.toArgb(), (coverAtStart as ColorDrawable).color)

    @Test
    fun basemapLoadsWithoutStyleErrors() {
        var idle = false
        onMain { host.mapView.addOnDidBecomeIdleListener { idle = true } }
        rule.waitUntil(START) { idle }
        assertEquals(emptyList<String>(), host.styleErrors)
        val log = shell("logcat -d --pid=${Process.myPid()} -s Mbgl:W")
        assertEquals("", log.lines().filter { "Mbgl" in it }.joinToString("\n"))
    }

    /** Applying the insets must not itself end in another idle that applies them again. */
    @Test
    fun theMapComesToRest() {
        var idles = 0
        onMain { host.map?.addOnCameraIdleListener { idles++ } }
        insets = MapInsets(top = 101, bottom = 333)
        rule.waitUntil(2_000) { bottomPadding() > 0 }
        idles = 0
        Thread.sleep(1_000)
        assertTrue("$idles idles in a second without a touch", idles <= 1)
    }

    /** A panel comes to rest in the middle of a camera move, which must still end where it was going. */
    @Test
    fun insetsWaitForTheCamera() {
        val destination = LatLng(42.0, 8.0)
        onMain { host.map?.animateCamera(CameraUpdateFactory.newLatLngZoom(destination, 4.0), 4_000) }
        rule.waitUntil(2_000) { onMain { host.camera.moving } }
        insets = MapInsets(bottom = 600)
        rule.waitForIdle()
        Thread.sleep(1_000)
        assertTrue("the map still moves", onMain { host.camera.moving })
        assertEquals(0.0, bottomPadding(), 0.0)

        rule.waitUntil(10_000) { bottomPadding() > 0 }
        rule.waitUntil(2_000) { onMain { !host.camera.moving } }
        assertEquals(600.0, bottomPadding(), 1.0)
        val end = checkNotNull(onMain { host.center })
        assertEquals(destination.latitude, end.latitude, 0.01)
        assertEquals(destination.longitude, end.longitude, 0.01)
    }

    /** The saved camera brings its old padding back, for panels that may be gone. */
    @Test
    fun aRestoredMapTakesTheNewInsets() {
        insets = MapInsets(bottom = 600)
        rule.waitUntil(5_000) { bottomPadding() > 0 }
        rule.activityRule.scenario.recreate()
        makeTheMap()
        onMain { rule.activity.setContentView(host.view) }
        rule.waitUntil(START) { onMain { host.ready } }
        onMain { host.camera.setInsets(MapInsets()) }
        rule.waitUntil(5_000) { onMain { !host.camera.moving } }
        assertEquals(0.0, bottomPadding(), 0.0)
    }

    /** What TalkBack reads: only what is important for accessibility, in place of MapLibre's own description. */
    @Test
    fun theMapViewIsHiddenFromTalkBack() {
        rule.waitUntil(5_000) { BESIDE in spoken() }
        assertEquals(listOf(BESIDE), spoken())
    }

    private fun spoken(): List<String> {
        val automation = InstrumentationRegistry.getInstrumentation().uiAutomation
        automation.serviceInfo =
            automation.serviceInfo.apply {
                flags = flags and AccessibilityServiceInfo.FLAG_INCLUDE_NOT_IMPORTANT_VIEWS.inv()
            }
        fun walk(node: AccessibilityNodeInfo?): List<String> =
            if (node == null) emptyList()
            else
                listOfNotNull(node.contentDescription?.toString()) +
                    (0 until node.childCount).flatMap { walk(node.getChild(it)) }
        return walk(automation.rootInActiveWindow)
    }

    private companion object {
        const val START = 20_000L
        const val BESIDE = "beside the map"
    }
}
