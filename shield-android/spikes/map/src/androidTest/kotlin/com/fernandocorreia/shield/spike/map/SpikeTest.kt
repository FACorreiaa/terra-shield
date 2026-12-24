package com.fernandocorreia.shield.spike.map

import android.accessibilityservice.AccessibilityServiceInfo
import android.graphics.Point
import android.os.ParcelFileDescriptor
import android.os.Process
import android.view.accessibility.AccessibilityNodeInfo
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getBoundsInRoot
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipe
import androidx.compose.ui.test.swipeLeft
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class SpikeTest {
    @get:Rule val rule = createAndroidComposeRule<SpikeActivity>()

    private val host
        get() = rule.activity.host

    private val density
        get() = rule.activity.resources.displayMetrics.density

    private fun <T> onMain(read: () -> T): T = rule.runOnUiThread(read)

    private fun shell(command: String): String {
        val output = InstrumentationRegistry.getInstrumentation().uiAutomation.executeShellCommand(command)
        return ParcelFileDescriptor.AutoCloseInputStream(output).bufferedReader().use { it.readText() }
    }

    /** Left, top, right, bottom, in pixels. */
    private fun padding(): DoubleArray = host.map!!.cameraPosition.padding ?: DoubleArray(4)

    private fun awaitMarkers() = rule.waitUntil(20_000) { onMain { host.ready && host.onScreen.isNotEmpty() } }

    @After
    fun restoreSize() {
        shell("wm size reset")
    }

    @Test
    fun basemapLoadsWithoutStyleErrors() {
        var idle = false
        onMain { host.view.addOnDidBecomeIdleListener { idle = true } }
        awaitMarkers()
        rule.waitUntil(20_000) { idle }
        assertEquals(emptyList<String>(), host.errors)
        val log = shell("logcat -d --pid=${Process.myPid()} -s Mbgl:W")
        assertEquals("", log.lines().filter { "Mbgl" in it }.joinToString("\n"))
    }

    /** Applying the insets must not itself end in another idle that applies them again. */
    @Test
    fun theMapComesToRest() {
        awaitMarkers()
        rule.waitForIdle()
        var idles = 0
        onMain { host.map!!.addOnCameraIdleListener { idles++ } }
        Thread.sleep(1_000)
        assertTrue("$idles idles in a second without a touch", idles <= 1)
    }

    @Test
    fun theInsetFollowsTheSheet() {
        awaitMarkers()
        val before = onMain { host.map!!.cameraPosition.target!! }
        rule.onNodeWithTag("map").performTouchInput { swipeLeft(startX = right * 0.8f, endX = right * 0.3f, durationMillis = 80) }
        rule.onNodeWithTag("peek").performTouchInput { swipe(center, center.copy(y = center.y - 300 * density), 300) }
        rule.waitUntil(10_000) { onMain { host.onScreen.isNotEmpty() && padding()[3] > 300 * density } }
        rule.waitForIdle()

        val root = rule.onNodeWithTag("map").getBoundsInRoot()
        val sheet = rule.onNodeWithTag("sheet").getBoundsInRoot()
        val covered = (root.bottom - sheet.top).value * density
        assertEquals(covered.toDouble(), onMain { padding()[3] }, 1.0)
        val moved = onMain { host.map!!.cameraPosition.target!!.longitude } - before.longitude
        assertTrue("the map kept its fling: moved $moved degrees", moved > 1)
    }

    @Test
    fun aMarkerCanBeActivatedByItsNode() {
        awaitMarkers()
        val first = onMain { host.onScreen.first().point }
        rule.onNodeWithContentDescription(first.label()).assertIsDisplayed().performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(first.id, onMain { host.selectedId })
    }

    /** What TalkBack reads: only what is important for accessibility, in place of MapLibre's own description. */
    @Test
    fun theMapViewIsHiddenFromTalkBack() {
        awaitMarkers()
        rule.waitForIdle()
        val label = onMain { host.onScreen.first().point.label() }
        rule.waitUntil(5_000) { label in spoken() }
        assertEquals(emptyList<String>(), spoken().filter { "MapLibre" in it })
    }

    @Test
    fun aCoveredMapHasNoMarkerNodes() {
        awaitMarkers()
        val label = onMain { host.onScreen.first().point.label() }
        openSheetFully()
        assertEquals(0, rule.onAllNodesWithContentDescription(label).fetchSemanticsNodes().size)
    }

    @Test
    fun theListScrollsOnlyInAnOpenSheet() {
        awaitMarkers()
        val list = rule.onNodeWithTag("list")
        fun scrolled() = list.fetchSemanticsNode().config[SemanticsProperties.VerticalScrollAxisRange].value()
        fun sheetTop() = rule.onNodeWithTag("sheet").getBoundsInRoot().top

        openSheetFully()
        val open = sheetTop()
        assertEquals("the drags that open the sheet leave the list alone", 0f, scrolled())
        list.performTouchInput { swipe(center, center.copy(y = center.y - 200 * density), 400) }
        rule.waitForIdle()
        assertTrue(scrolled() > 0)
        assertEquals(open, sheetTop())
        repeat(3) {
            list.performTouchInput { swipe(center, center.copy(y = center.y + 300 * density), 400) }
            rule.waitForIdle()
        }
        assertEquals(0f, scrolled())
        assertTrue("at its top, the list hands the drag to the sheet", sheetTop() > open)
    }

    private fun openSheetFully() {
        repeat(2) {
            rule.onNodeWithTag("peek").performTouchInput { swipe(center, center.copy(y = center.y - 300 * density), 300) }
            rule.waitForIdle()
        }
    }

    private fun spoken(): List<String> {
        val automation = InstrumentationRegistry.getInstrumentation().uiAutomation
        automation.serviceInfo =
            automation.serviceInfo.apply {
                flags = flags and AccessibilityServiceInfo.FLAG_INCLUDE_NOT_IMPORTANT_VIEWS.inv()
            }
        fun walk(node: AccessibilityNodeInfo?): List<String> =
            if (node == null) emptyList()
            else listOfNotNull(node.contentDescription?.toString()) + (0 until node.childCount).flatMap { walk(node.getChild(it)) }
        return walk(automation.rootInActiveWindow)
    }

    @Test
    fun oneMapViewSurvivesASizeChange() {
        awaitMarkers()
        val (activity, view) = rule.activity to host.view
        val selected = onMain { host.onScreen.first().point.id.also(host::select) }
        rule.waitForIdle()
        val centre = onMain { host.map!!.cameraPosition.target!! }

        val size = Point((900 * density).toInt(), (600 * density).toInt())
        shell("wm size ${size.x}x${size.y}")
        rule.waitUntil(10_000) { onMain { host.view.width == size.x } }
        rule.onNodeWithTag("side panel").assertIsDisplayed()
        rule.waitUntil(10_000) { onMain { padding()[0] > 0 && host.onScreen.isNotEmpty() } }

        assertSame(activity, rule.activity)
        assertSame(view, host.view)
        assertTrue(onMain { host.view.isAttachedToWindow })
        assertEquals(selected, host.selectedId)
        val after = onMain { host.map!!.cameraPosition.target!! }
        assertEquals(centre.latitude, after.latitude, 0.01)
        assertEquals(centre.longitude, after.longitude, 0.01)
    }
}
