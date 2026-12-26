@file:OptIn(ExperimentalCoroutinesApi::class)

package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.Source
import java.net.URI
import java.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

private val DEBOUNCE = 350.milliseconds

/** From LiveMapModelTests.swift and LiveStreamTests.swift. */
class MapSessionTest {
    private val repository = FakeEventRepository()

    private fun TestScope.session(query: EventQuery = EventQuery()) =
        MapSession(repository, backgroundScope, { now() }, query)

    private fun TestScope.wait(time: kotlin.time.Duration) {
        advanceTimeBy(time)
        runCurrent()
    }

    /** A session that shows [events], in [box] at [zoom]. */
    private fun TestScope.loaded(
        vararg events: HazardEvent,
        zoom: Int = 9,
        box: GeoBox = GeoBox.World,
        query: EventQuery = EventQuery(),
        truncated: Boolean = false,
    ): MapSession {
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(*events, truncated = truncated)) }
        val session = session(query)
        session.viewportChanged(MapViewport(box, zoom))
        wait(DEBOUNCE)
        assertEquals(1, repository.snapshotCalls)
        return session
    }

    private val MapSession.shown: List<HazardEvent>
        get() = checkNotNull(state.value.snapshot).events

    private fun MapSession.upsert(event: HazardEvent) = apply(LiveChange.Upsert(event), streamReady = true)

    private fun MapSession.created(event: HazardEvent) = apply(LiveChange.Created(event), streamReady = true)

    // Loading

    @Test
    fun `a moving map is one request`() = runTest {
        repository.onSnapshot = { _, viewport -> Outcome.Ok(snapshot(event(viewport.zoom))) }
        val session = session()
        for (zoom in 2..4) {
            session.viewportChanged(MapViewport(GeoBox.World, zoom))
            wait(100.milliseconds)
        }
        wait(249.milliseconds)
        assertEquals(0, repository.snapshotCalls)
        wait(1.milliseconds)
        assertEquals(listOf(4), repository.asked.map { it.second.zoom })
        val state = session.state.value
        assertEquals(listOf(event(4)), session.shown)
        assertEquals(4, state.snapshotZoom)
        assertEquals(EventQuery(), state.snapshotQuery)
        assertEquals(now(), state.lastLoad)
        assertFalse(state.loading)
        assertNull(state.failure)
    }

    @Test
    fun `the same view is not loaded again`() = runTest {
        val session = loaded(event(1))
        session.viewportChanged(MapViewport(GeoBox.World, 9))
        wait(1.seconds)
        assertEquals(1, repository.snapshotCalls)
    }

    /** The slow one finishes even though it was cancelled, as an answer already on its way does. */
    @Test
    fun `a slow answer for a view that was left never replaces the newer one`() = runTest {
        repository.onSnapshot = { _, viewport ->
            if (viewport.zoom == 2) withContext(NonCancellable) { delay(3.seconds) }
            Outcome.Ok(snapshot(event(viewport.zoom)))
        }
        val session = session()
        session.viewportChanged(MapViewport(GeoBox.World, 2))
        wait(DEBOUNCE)
        session.viewportChanged(MapViewport(GeoBox.World, 3))
        wait(DEBOUNCE)
        assertEquals(listOf(event(3)), session.shown)
        wait(5.seconds)
        assertEquals(listOf(event(3)), session.shown)
        assertEquals(3, session.state.value.snapshotZoom)
    }

    @Test
    fun `an answer to a replaced load changes nothing, even when the newer load fails`() = runTest {
        val session = loaded(event(1))
        repository.onSnapshot = { _, _ ->
            withContext(NonCancellable) { delay(1.seconds) }
            Outcome.Ok(snapshot(event(2)))
        }
        session.reload()
        runCurrent()
        repository.onSnapshot = { _, _ -> Outcome.Failed(LoadFailure.Offline) }
        session.reload()
        wait(5.seconds)
        assertEquals(3, repository.snapshotCalls)
        assertEquals(listOf(event(1)), session.shown)
        assertEquals(LoadFailure.Offline, session.state.value.failure)
    }

    @Test
    fun `a failure keeps the last good data and says why`() = runTest {
        val session = loaded(event(1), event(2))
        val good = session.state.value.lastLoad

        repository.onSnapshot = { _, _ -> Outcome.Failed(LoadFailure.Offline) }
        wait(10.seconds)
        session.reload()
        runCurrent()
        assertEquals(LoadFailure.Offline, session.state.value.failure)
        assertEquals(2, session.shown.size)
        assertEquals(good, session.state.value.lastLoad)
        assertFalse(session.state.value.loading)

        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(event(1))) }
        session.reload()
        runCurrent()
        assertNull(session.state.value.failure)
        assertEquals(now(), session.state.value.lastLoad)
    }

    @Test
    fun `reloads in the same turn are one request`() = runTest {
        val session = loaded(event(1))
        repeat(3) { session.reload() }
        runCurrent()
        assertEquals(2, repository.snapshotCalls)
    }

    @Test
    fun `it says when it is loading`() = runTest {
        repository.onSnapshot = { _, _ ->
            delay(1.seconds)
            Outcome.Ok(snapshot())
        }
        val session = session()
        assertFalse(session.state.value.loading)
        session.reload()
        runCurrent()
        assertTrue(session.state.value.loading)
        wait(1.seconds)
        assertFalse(session.state.value.loading)
    }

    private fun source(id: String, stale: Boolean) =
        Source(id, id, URI("https://example.org/"), "", "", pollIntervalSeconds = 60, stale = stale)

    @Test
    fun `a stale source fades its events, and a failed answer keeps the sources`() = runTest {
        repository.onSources = { Outcome.Ok(listOf(source("eonet", stale = true), source("usgs", stale = false))) }
        val session = loaded(event(1, source = "eonet"), event(2, source = "usgs"), event(3, source = "new"))
        fun stale() = session.shown.filter { session.state.value.isStale(it, now()) }.map { it.source }
        assertEquals(listOf("eonet"), stale())

        repository.onSources = { Outcome.Failed(LoadFailure.Offline) }
        session.reload()
        runCurrent()
        assertEquals(listOf("eonet"), stale())
        assertNull(session.state.value.failure)
    }

    // Live changes

    @Test
    fun `from zoom six changes are patched in place`() = runTest {
        val session = loaded(event(1), event(2))
        session.upsert(event(1).copy(title = "Revised"))
        assertEquals(listOf("Revised"), session.shown.filter { it.id == uuid(1) }.map { it.title })

        session.upsert(event(3))
        assertEquals(setOf(uuid(1), uuid(2), uuid(3)), session.shown.map { it.id }.toSet())

        session.apply(LiveChange.Removed(uuid(3)), streamReady = true)
        assertEquals(setOf(uuid(1), uuid(2)), session.shown.map { it.id }.toSet())

        wait(5.seconds)
        assertEquals(1, repository.snapshotCalls)
    }

    @Test
    fun `an event that resolves leaves, or goes last, as the filter says`() = runTest {
        val resolved = event(1, Severity.Extreme).copy(status = EventStatus.Resolved)
        val active = loaded(event(1, Severity.Extreme), event(2))
        active.upsert(resolved)
        assertEquals(listOf(uuid(2)), active.shown.map { it.id })

        repository.asked.clear()
        val all = loaded(event(1, Severity.Extreme), event(2), query = EventQuery(includeResolved = true))
        all.upsert(resolved)
        assertEquals(listOf(uuid(2), uuid(1)), all.shown.map { it.id })
    }

    @Test
    fun `a change out of view or filtered out leaves the map alone`() = runTest {
        val session = loaded(event(1), box = Europe, query = EventQuery(includeResolved = true))
        session.upsert(event(2, at = Sydney))
        val threeDaysAgo = START - Duration.ofDays(3)
        session.upsert(event(3).copy(status = EventStatus.Resolved, endedAt = threeDaysAgo))
        assertEquals(listOf(event(1)), session.shown)
    }

    /** An eruption that began years ago is still going on, so the map keeps it (ADR 36). */
    @Test
    fun `a change to a long running event is shown`() = runTest {
        val session = loaded(event(1), box = Europe)
        val old = event(2).copy(updatedAt = START - Duration.ofDays(24 * 365))
        session.upsert(old)
        assertTrue(old in session.shown)
    }

    @Test
    fun `below zoom six a change in view reloads, because of clusters`() = runTest {
        val cluster =
            EventCluster(
                centroid = Paris,
                count = 12,
                maxSeverity = Severity.Moderate,
                types = mapOf(HazardType.Wildfire to 12),
                box = Europe,
            )
        for (clusters in listOf(listOf(cluster), emptyList())) {
            repository.asked.clear()
            val session = loaded(event(1), zoom = 3)
            repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(event(1)).copy(clusters = clusters)) }
            session.upsert(event(2))
            assertEquals(listOf(event(1)), session.shown)
            wait(DEBOUNCE)
            assertEquals(2, repository.snapshotCalls)
            // It may have been one of the cluster's, which only the server knows.
            session.apply(LiveChange.Removed(uuid(9)), streamReady = true)
            wait(DEBOUNCE)
            assertEquals(if (clusters.isEmpty()) 2 else 3, repository.snapshotCalls)
        }
    }

    @Test
    fun `a cut answer reloads instead of adding what the server left out`() = runTest {
        val session = loaded(event(1), truncated = true)
        session.upsert(event(2))
        assertEquals(listOf(event(1)), session.shown)
        wait(DEBOUNCE)
        assertEquals(2, repository.snapshotCalls)
        // One that left makes room for one that was cut.
        session.apply(LiveChange.Removed(uuid(9)), streamReady = true)
        wait(DEBOUNCE)
        assertEquals(3, repository.snapshotCalls)
    }

    @Test
    fun `a shown event that stops matching is removed`() = runTest {
        val session = loaded(event(1), event(2), query = EventQuery(minimumSeverity = Severity.Moderate))
        session.upsert(event(1, Severity.Minor))
        assertEquals(listOf(event(2)), session.shown)
        session.upsert(event(3, Severity.Minor))
        assertEquals(listOf(event(2)), session.shown)
    }

    @Test
    fun `a shown event that moves out of view is removed`() = runTest {
        val session = loaded(event(1), event(2), box = Europe)
        session.upsert(event(1, at = Sydney))
        assertEquals(listOf(event(2)), session.shown)
    }

    @Test
    fun `ready and reset reload`() = runTest {
        val session = loaded(event(1))
        session.apply(LiveChange.Ready, streamReady = true)
        runCurrent()
        assertEquals(2, repository.snapshotCalls)
        session.apply(LiveChange.Reset, streamReady = true)
        runCurrent()
        assertEquals(3, repository.snapshotCalls)
    }

    @Test
    fun `a burst becomes one reload`() = runTest {
        val session = loaded()
        repeat(51) { session.upsert(event(it)) } // all in the same second
        assertEquals(50, session.shown.size)
        wait(DEBOUNCE)
        assertEquals(2, repository.snapshotCalls) // the first load, and one for the burst
        wait(1.seconds)
        session.upsert(event(60))
        assertTrue(event(60) in session.shown)
    }

    // Arrivals (DESIGN.md §10.1)

    @Test
    fun `a severe arrival in view is drawn as new and announced`() = runTest {
        val session = loaded()
        val quake = event(1, Severity.Severe)
        session.created(quake)
        assertEquals(listOf(quake), session.shown)
        assertEquals(setOf(uuid(1)), session.state.value.arrivals)
        assertEquals(quake, session.state.value.toast)
    }

    @Test
    fun `below severe it is not announced`() = runTest {
        val session = loaded()
        session.created(event(1, Severity.Moderate))
        assertEquals(setOf(uuid(1)), session.state.value.arrivals)
        assertNull(session.state.value.toast)
    }

    @Test
    fun `out of view, an update, or the backlog before ready is no arrival`() = runTest {
        val session = loaded(box = Europe)
        session.created(event(1, Severity.Extreme, at = Sydney))
        session.upsert(event(2, Severity.Extreme))
        session.apply(LiveChange.Created(event(3, Severity.Extreme)), streamReady = false)
        assertEquals(setOf(uuid(2), uuid(3)), session.shown.map { it.id }.toSet())
        assertEquals(emptySet<Any>(), session.state.value.arrivals)
        assertNull(session.state.value.toast)
    }

    /** The server says "created" for all it stores first, so a new source brings eruptions weeks old. */
    @Test
    fun `an old event stored for the first time is not new`() = runTest {
        val session = loaded()
        val old = event(1, Severity.Severe).copy(updatedAt = START - Duration.ofHours(25))
        session.created(old)
        assertEquals(listOf(old), session.shown)
        assertEquals(emptySet<Any>(), session.state.value.arrivals)
        assertNull(session.state.value.toast)
        session.created(old.copy(updatedAt = START - Duration.ofHours(23)))
        assertNotNull(session.state.value.toast)
    }

    @Test
    fun `an arrival is forgotten after five seconds and its toast after six`() = runTest {
        val session = loaded()
        session.created(event(1, Severity.Severe))
        wait(4_999.milliseconds)
        assertEquals(setOf(uuid(1)), session.state.value.arrivals)
        wait(1.milliseconds)
        assertEquals(emptySet<Any>(), session.state.value.arrivals)
        assertNotNull(session.state.value.toast)
        wait(1.seconds)
        assertNull(session.state.value.toast)
    }

    @Test
    fun `a newer toast has its own six seconds, and one can be dismissed`() = runTest {
        val session = loaded()
        session.created(event(1, Severity.Severe))
        wait(4.seconds)
        session.created(event(2, Severity.Extreme))
        wait(3.seconds)
        assertEquals(uuid(2), session.state.value.toast?.id)
        session.dismissToast()
        assertNull(session.state.value.toast)
    }
}
