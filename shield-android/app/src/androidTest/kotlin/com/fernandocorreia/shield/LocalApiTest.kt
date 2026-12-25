package com.fernandocorreia.shield

import android.os.Build
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import dagger.hilt.android.EntryPointAccessors
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

/** The real app's repository against a local API with data. Skipped unless it is asked for: see README.md. */
@RunWith(AndroidJUnit4::class)
class LocalApiTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val app = instrumentation.targetContext.applicationContext
    private val events by lazy { EntryPointAccessors.fromApplication(app, DebugEntryPoint::class.java).events }

    @Before
    fun onlyWhenAskedFor() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("localApi").toBoolean())
        // From Android 17, without this every call to the developer's machine times out.
        if (Build.VERSION.SDK_INT >= ANDROID_17) {
            instrumentation.uiAutomation.grantRuntimePermission(
                app.packageName,
                "android.permission.ACCESS_LOCAL_NETWORK",
            )
        }
    }

    private fun <T> Outcome<T>.value(): T =
        when (this) {
            is Outcome.Ok -> value
            is Outcome.Failed -> throw AssertionError(failure.message)
        }

    @Test
    fun theWorldLoads() = runBlocking {
        val world = events.snapshot(EventQuery(), MapViewport.World).value()
        assertTrue("${world.events.size} events, ${world.clusters.size} clusters", world.totalCount > 0)
    }

    @Test
    fun theSourcesLoad() = runBlocking {
        assertTrue(events.sources().value().any { it.id == "usgs" })
    }

    /** Heartbeats come every 20 s, so 50 s hold at least two. */
    @Test
    fun theStreamStaysOpen() = runBlocking {
        val updates = mutableListOf<LiveUpdate>()
        val ended = withTimeoutOrNull(50.seconds) { events.changes(null).toList(updates) }
        assertEquals("the stream ended early", null, ended)
        assertTrue("$updates", updates.any { it.change == LiveChange.Ready })
        assertTrue("$updates", updates.count { it.change == null && it.cursor != null } >= 2)
    }

    private companion object {
        const val ANDROID_17 = 37
    }
}
