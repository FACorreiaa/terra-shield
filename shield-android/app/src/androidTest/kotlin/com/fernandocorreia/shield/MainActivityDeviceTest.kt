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

    @Test
    fun oneMapViewSurvivesASizeChange() {
        scenario = ActivityScenario.launch(MainActivity::class.java)
        rule.waitUntil(20_000) { read { it.host.ready } }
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
