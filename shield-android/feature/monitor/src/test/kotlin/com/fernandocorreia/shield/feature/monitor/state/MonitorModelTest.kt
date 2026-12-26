@file:OptIn(ExperimentalCoroutinesApi::class)

package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.RelatedEvent
import com.fernandocorreia.shield.core.model.Severity
import java.util.UUID
import kotlin.coroutines.CoroutineContext
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Delay
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.InternalCoroutinesApi
import kotlinx.coroutines.Runnable
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

/** As `Dispatchers.Main.immediate`: what starts on the main thread runs at once, in the middle of what started it. */
@OptIn(InternalCoroutinesApi::class)
private class MainThread(private val test: TestDispatcher) : CoroutineDispatcher(), Delay by test {
    private var running = false

    override fun isDispatchNeeded(context: CoroutineContext) = !running

    override fun dispatch(context: CoroutineContext, block: Runnable) =
        test.dispatch(context) {
            running = true
            try {
                block.run()
            } finally {
                running = false
            }
        }
}

class MonitorModelTest {
    private val repository = FakeEventRepository()
    private val stream = Channel<LiveUpdate>(Channel.UNLIMITED)

    init {
        repository.onChanges = { stream.receiveAsFlow() }
    }

    private fun TestScope.wait(time: Duration) {
        advanceTimeBy(time)
        runCurrent()
    }

    private fun TestScope.model(scope: CoroutineScope = backgroundScope) =
        MonitorModel(repository, scope, { now() }, Random(1))

    /** On screen, live, and with [events] loaded. */
    private fun TestScope.live(vararg events: HazardEvent, scope: CoroutineScope = backgroundScope): MonitorModel {
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(*events)) }
        val model = model(scope)
        model.setVisible(true)
        model.onAction(MonitorAction.ViewportChanged(MapViewport(GeoBox.World, 9)))
        send(LiveChange.Ready, "1")
        wait(1.seconds)
        repository.asked.clear()
        repository.sourceCalls = 0
        return model
    }

    private fun TestScope.send(change: LiveChange?, cursor: String? = null) {
        stream.trySend(LiveUpdate(change, cursor))
        runCurrent()
    }

    private val MonitorModel.shown
        get() = checkNotNull(state.value.session.snapshot).events

    private fun MonitorModel.openEvent(): Panel.Detail = state.value.panel as Panel.Detail

    @Test
    fun `a change reaches the map and the open event`() = runTest {
        val model = live(event(1), event(2))
        repository.onDetail = { Outcome.Ok(EventDetail(event(1), EventGeometry.Point(Paris))) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        repository.onDetail = { Outcome.Failed(LoadFailure.Offline) }
        val changed = event(1).copy(title = "Revised")
        send(LiveChange.Upsert(changed))
        assertTrue(changed in model.shown)
        assertEquals(changed, model.openEvent().detail.event)
        send(LiveChange.Removed(uuid(1)))
        assertEquals(listOf(event(2)), model.shown)
        assertTrue(model.openEvent().detail is DetailState.Gone)
    }

    @Test
    fun `an event is new only once the stream is live`() = runTest {
        val model = model()
        model.setVisible(true)
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot()) }
        model.onAction(MonitorAction.ViewportChanged(MapViewport(GeoBox.World, 9)))
        wait(1.seconds)
        send(LiveChange.Created(event(1, Severity.Severe)))
        assertNull(model.state.value.session.toast)
        send(LiveChange.Ready)
        send(LiveChange.Created(event(2, Severity.Severe)))
        assertEquals(uuid(2), model.state.value.session.toast?.id)
        model.onAction(MonitorAction.ToastDismissed)
        runCurrent()
        assertNull(model.state.value.session.toast)
    }

    @Test
    fun `ready and reset each cause one reload`() = runTest {
        live(event(1))
        send(LiveChange.Reset)
        assertEquals(1, repository.snapshotCalls)
        send(LiveChange.Ready)
        assertEquals(2, repository.snapshotCalls)
    }

    @Test
    fun `while visible everything is loaded again each minute`() = runTest {
        live(event(1))
        wait(60.seconds)
        assertEquals(1 to 1, repository.snapshotCalls to repository.sourceCalls)
        wait(120.seconds)
        assertEquals(3 to 3, repository.snapshotCalls to repository.sourceCalls)
    }

    /** What a poll brings is as good as a live change: without a stream it is the only news of the open event. */
    @Test
    fun `a newer copy from a poll reaches the open event`() = runTest {
        val model = live(event(1))
        repository.onDetail = { Outcome.Ok(EventDetail(event(1), EventGeometry.Point(Paris))) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        wait(60.seconds)
        assertEquals(1, repository.details.size)

        val newer = event(1).copy(status = EventStatus.Active, title = "Revised", fetchedAt = START.plusSeconds(90))
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(newer)) }
        repository.onDetail = { Outcome.Failed(LoadFailure.Offline) }
        wait(60.seconds)
        assertEquals(newer, model.openEvent().detail.event)
        assertEquals(2, repository.details.size)

        // An answer from before what is shown changes nothing.
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(event(1))) }
        wait(60.seconds)
        assertEquals(newer, model.openEvent().detail.event)
    }

    /** Where only the polls get through, leaving the list is the one sign that an event was withdrawn. */
    @Test
    fun `an open event that leaves the list is asked for once`() = runTest {
        val model = live(event(1), event(2))
        repository.onDetail = { Outcome.Ok(EventDetail(event(1), EventGeometry.Point(Paris))) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        wait(60.seconds)
        assertEquals(1, repository.details.size)
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(event(2))) }
        repository.onDetail = { Outcome.Ok(null) }
        wait(60.seconds)
        assertTrue(model.openEvent().detail is DetailState.Gone)
        assertEquals(event(1), model.openEvent().detail.event)
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot()) }
        wait(60.seconds)
        assertEquals(2, repository.details.size)
    }

    @Test
    fun `an open event that is only out of view stays as it is`() = runTest {
        val model = live(event(1))
        repository.onDetail = { Outcome.Ok(EventDetail(event(1), EventGeometry.Point(Paris))) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot()) }
        model.onAction(MonitorAction.ViewportChanged(MapViewport(Europe, 9)))
        wait(1.seconds)
        assertEquals(2, repository.details.size)
        assertTrue(model.openEvent().detail is DetailState.Loaded)
    }

    @Test
    fun `on the main thread a live change asks for the open event only once`() = runTest {
        val main = CoroutineScope(backgroundScope.coroutineContext + MainThread(StandardTestDispatcher(testScheduler)))
        val model = live(event(1), scope = main)
        repository.onDetail = { Outcome.Ok(EventDetail(event(1), EventGeometry.Point(Paris))) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        val changed = event(1).copy(title = "Revised", fetchedAt = START.plusSeconds(90))
        repository.onDetail = { Outcome.Ok(EventDetail(changed, EventGeometry.Point(Paris))) }
        send(LiveChange.Upsert(changed))
        assertEquals(2, repository.details.size)
        send(LiveChange.Removed(uuid(1)))
        assertEquals(2, repository.details.size)
        assertTrue(model.openEvent().detail is DetailState.Gone)
    }

    // The phone put away

    @Test
    fun `out of sight for less than five seconds keeps the connection`() = runTest {
        val model = live(event(1))
        model.setVisible(false)
        wait(4.seconds)
        model.setVisible(true)
        wait(30.seconds)
        assertEquals(1, repository.open)
        assertEquals(1, repository.cursors.size)
        assertTrue(model.state.value.connection.ready)
        assertEquals(0, repository.snapshotCalls)
    }

    @Test
    fun `put away, everything stops after five seconds`() = runTest {
        val model = live(event(1))
        model.setVisible(false)
        wait(3.seconds)
        model.setVisible(false) // said twice, it is still five seconds
        assertEquals(1, repository.open)
        wait(2.seconds)
        assertEquals(0, repository.open)
        assertFalse(model.state.value.connection.ready)
        wait(10.minutes)
        assertEquals(0, repository.snapshotCalls)
        assertEquals(1, repository.cursors.size)
    }

    @Test
    fun `taken out again it goes on from its cursor and never empties`() = runTest {
        val model = live(event(1))
        val seen = mutableListOf<MonitorState>()
        backgroundScope.launch { model.state.collect { seen += it } }
        send(null, "42")
        model.setVisible(false)
        wait(60.seconds)
        assertEquals(0, repository.snapshotCalls)
        model.setVisible(true)
        runCurrent()
        assertEquals(listOf(null, "42"), repository.cursors)
        assertEquals(1, repository.snapshotCalls)
        assertTrue(seen.isNotEmpty() && seen.none { it.session.snapshot == null })
        assertEquals(1, repository.open)
    }

    @Test
    fun `nothing is asked before the map says what it shows`() = runTest {
        val model = model()
        model.setVisible(true)
        runCurrent()
        assertEquals(0, repository.snapshotCalls)
        assertEquals(1, repository.open)
    }

    // The age of what is shown

    @Test
    fun `while live a heartbeat is an update too`() = runTest {
        val model = live(event(1))
        fun age() = now().epochSecond - checkNotNull(model.state.value.lastUpdate(now())).epochSecond
        repository.onSnapshot = { _, _ -> Outcome.Failed(LoadFailure.Offline) }
        wait(30.seconds)
        assertEquals(31, age())
        send(null, "2")
        assertEquals(0, age())
        wait(44.seconds)
        assertEquals(44, age())
        wait(1.seconds) // silent for 45 s: only the load counts now
        assertEquals(76, age())
        assertFalse(model.state.value.dataIsStale(now()))
        wait(105.seconds)
        assertEquals(181, age())
        assertTrue(model.state.value.dataIsStale(now()))
        send(null, "3")
        assertFalse(model.state.value.dataIsStale(now()))
    }

    @Test
    fun `nothing loaded yet is not stale`() = runTest {
        val model = model()
        assertNull(model.state.value.lastUpdate(now()))
        assertFalse(model.state.value.dataIsStale(now()))
    }

    // Taps

    @Test
    fun `a tapped event opens, from the map, a list or its toast`() = runTest {
        val cluster =
            EventCluster(Paris, 1, Severity.Severe, mapOf(HazardType.Wind to 1), box = GeoBox(1.0, 47.0, 3.0, 49.0))
        val model = live(event(1))
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(event(5))) }
        model.onAction(MonitorAction.ServerClusterTapped(cluster))
        runCurrent()
        assertEquals(9, model.state.value.session.snapshotZoom)
        assertEquals(listOf(event(5)), (model.state.value.panel as Panel.Area).area.events)
        model.onAction(MonitorAction.EventTapped(uuid(5)))
        runCurrent()
        assertEquals(uuid(5), model.openEvent().id)
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        assertEquals(uuid(1), model.openEvent().id)

        val far = event(7, Severity.Extreme)
        send(LiveChange.Created(far))
        send(LiveChange.Removed(uuid(7)))
        model.onAction(MonitorAction.EventTapped(uuid(7)))
        runCurrent()
        assertEquals(uuid(7), model.openEvent().id)
        model.onAction(MonitorAction.EventTapped(UUID.randomUUID()))
        runCurrent()
        assertEquals(uuid(7), model.openEvent().id)
    }

    @Test
    fun `a cluster of the map's own opens the events that are still there`() = runTest {
        val model = live(event(1), event(2))
        model.onAction(MonitorAction.MapClusterTapped(listOf(uuid(8), uuid(9))))
        runCurrent()
        assertEquals(Panel.Events, model.state.value.panel)
        model.onAction(MonitorAction.MapClusterTapped(listOf(uuid(2), uuid(9))))
        runCurrent()
        assertEquals(listOf(event(2)), (model.state.value.panel as Panel.Area).area.events)
    }

    /** As on iPhone, only the event is put away: a list stays until it is closed. */
    @Test
    fun `a tap on the empty map closes the event, not the list`() = runTest {
        val model = live(event(1), event(2))
        model.onAction(MonitorAction.MapClusterTapped(listOf(uuid(1), uuid(2))))
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        assertNotNull(model.openEvent())
        repeat(2) { model.onAction(MonitorAction.EmptyMapTapped) }
        runCurrent()
        assertTrue(model.state.value.panel is Panel.Area)
        model.onAction(MonitorAction.ClosePanel)
        runCurrent()
        assertEquals(Panel.Events, model.state.value.panel)
    }

    /** The capsule says "Offline" above an open event too, and its button is about the map. */
    @Test
    fun `the map can be loaded again whatever is open`() = runTest {
        val model = live(event(1), event(2))
        repository.onDetail = { Outcome.Failed(LoadFailure.Offline) }
        model.onAction(MonitorAction.ReloadMap)
        runCurrent()
        assertEquals(1, repository.snapshotCalls)
        model.onAction(MonitorAction.MapClusterTapped(listOf(uuid(1), uuid(2))))
        model.onAction(MonitorAction.ReloadMap)
        runCurrent()
        assertEquals(2, repository.snapshotCalls)
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        model.onAction(MonitorAction.ReloadMap)
        runCurrent()
        assertEquals(3 to 1, repository.snapshotCalls to repository.details.size)
    }

    @Test
    fun `an open event that failed is loaded again, and the map is not`() = runTest {
        val model = live(event(1))
        repository.onDetail = { Outcome.Failed(LoadFailure.Offline) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        model.onAction(MonitorAction.RetryPanel)
        runCurrent()
        assertEquals(2 to 0, repository.details.size to repository.snapshotCalls)
        model.onAction(MonitorAction.ClosePanel)
        model.onAction(MonitorAction.RetryPanel)
        runCurrent()
        assertEquals(2 to 0, repository.details.size to repository.snapshotCalls)
    }

    @Test
    fun `a related report opens, and its title is focused once`() = runTest {
        val model = live(event(1))
        repository.onDetail = { id -> Outcome.Ok(EventDetail(event(1).copy(id = id), EventGeometry.Point(Paris))) }
        model.onAction(MonitorAction.EventTapped(uuid(1)))
        runCurrent()
        val other = event(2)
        val link = RelatedEvent(other.id, other.source, other.type, other.kind, other.status, other.title)
        model.onAction(MonitorAction.RelatedTapped(link))
        runCurrent()
        assertTrue(model.openEvent().focusTitle)
        model.onAction(MonitorAction.TitleFocused(uuid(2)))
        runCurrent()
        assertFalse(model.openEvent().focusTitle)
    }
}
