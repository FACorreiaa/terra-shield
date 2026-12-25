package com.fernandocorreia.shield

import android.graphics.Point
import android.os.ParcelFileDescriptor
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createEmptyComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.fernandocorreia.shield.core.map.MapHost
import com.fernandocorreia.shield.core.model.Coordinate
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/** What needs the real activity and the real map. */
@RunWith(AndroidJUnit4::class)
class MainActivityDeviceTest {
    @get:Rule val rule = createEmptyComposeRule()

    private lateinit var scenario: ActivityScenario<MainActivity>

    private fun <T> read(read: (MainActivity) -> T): T {
        var value: Result<T>? = null
        scenario.onActivity { value = runCatching { read(it) } }
        return checkNotNull(value).getOrThrow()
    }

    private val MainActivity.host
        get() = map as MapHost

    private fun shell(command: String): String {
        val output = InstrumentationRegistry.getInstrumentation().uiAutomation.executeShellCommand(command)
        return ParcelFileDescriptor.AutoCloseInputStream(output).bufferedReader().use { it.readText() }
    }

    private fun network(on: Boolean) {
        val action = if (on) "enable" else "disable"
        shell("svc wifi $action")
        shell("svc data $action")
        val deadline = System.nanoTime() + NETWORK_SECONDS * 1_000_000_000L
        while (online() != on && System.nanoTime() < deadline) Thread.sleep(500)
        assertEquals("the network is on", on, online())
    }

    private fun online(): Boolean =
        try {
            Socket().use { it.connect(InetSocketAddress("1.1.1.1", 443), 2_000) }
            true
        } catch (_: IOException) {
            false
        }

    @After
    fun restore() {
        shell("wm size reset")
        if (!online()) network(on = true)
    }

    private fun open() {
        scenario = ActivityScenario.launch(MainActivity::class.java)
        rule.waitUntil(20_000) { read { it.host.ready } }
    }

    private fun centre(): Coordinate = checkNotNull(read { it.host.center })

    /**
     * Throws the map eastwards and says where it was just after the finger left. On a busy machine the app can sleep
     * through a whole swipe; its moves then arrive as one, which is no gesture, and it takes another swipe.
     */
    private fun fling(): Coordinate {
        val start = centre()
        val (width, height) = read { it.host.view.width to it.host.view.height }
        repeat(3) {
            shell("input swipe ${width * 3 / 4} ${height / 2} ${width / 4} ${height / 2} 100")
            val now = centre()
            if (now.longitude > start.longitude + 5) return now
        }
        error("the map did not move from $start")
    }

    /** The centre, once it has stopped changing. */
    private fun settled(): Coordinate {
        var last = centre()
        repeat(20) {
            Thread.sleep(300)
            val now = centre()
            if (now == last) return now
            last = now
        }
        error("the map never came to rest")
    }

    @Test
    fun oneMapViewSurvivesASizeChange() {
        open()
        val activity = read { it }
        val view = read { it.host.view }
        val before = checkNotNull(read { it.host.center })

        val density = activity.resources.displayMetrics.density
        val size = Point((900 * density).toInt(), (600 * density).toInt())
        shell("wm size ${size.x}x${size.y}")
        rule.waitUntil(10_000) { read { it.host.view.width == size.x } }

        assertSame(activity, read { it })
        assertSame(view, read { it.host.view })
        assertTrue(read { it.host.view.isAttachedToWindow })
        val after = checkNotNull(read { it.host.center })
        assertEquals(before.latitude, after.latitude, 0.01)
        assertEquals(before.longitude, after.longitude, 0.01)
    }

    /** Folding the phone in the middle of a fling: the map goes on from where it was, not from its start. */
    @Test
    fun aMovingMapSurvivesASizeChange() {
        open()
        val (activity, view) = read { it to it.host.view }
        val moving = fling()
        val density = activity.resources.displayMetrics.density
        val width = (900 * density).toInt()
        shell("wm size ${width}x${(600 * density).toInt()}")
        rule.waitUntil(10_000) { read { it.host.view.width == width } }

        val end = settled()
        assertSame(activity, read { it })
        assertSame(view, read { it.host.view })
        assertTrue("from $moving to $end", end.longitude >= moving.longitude - 0.01)
        assertEquals(moving.latitude, end.latitude, 1.0)
    }

    @Test
    fun aRestartedActivityShowsTheSamePlace() {
        open()
        fling()
        val before = settled()
        val old = read { it }
        scenario.recreate()
        rule.waitUntil(20_000) { read { it.host.ready } }

        assertNotSame(old, read { it })
        val after = settled()
        assertEquals(before.latitude, after.latitude, 0.01)
        assertEquals(before.longitude, after.longitude, 0.01)
    }

    @Test
    fun opensOffline() {
        network(on = false)
        scenario = ActivityScenario.launch(MainActivity::class.java)
        var cleared = false
        val first = read { it.also { activity -> activity.host.clearTileCache { cleared = true } } }
        rule.waitUntil(10_000) { cleared }
        scenario.recreate()

        rule.waitUntil(5_000) { read { it.host.ready } }
        assertNotSame(first, read { it })
        rule.onNodeWithTag("map-credit").assertIsDisplayed()
        assertFalse("still without a network", online())
    }

    private companion object {
        const val NETWORK_SECONDS = 30L
    }
}
