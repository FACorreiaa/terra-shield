package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.Source
import com.fernandocorreia.shield.core.model.sortedForDisplay
import java.time.Instant
import java.util.UUID
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toJavaDuration
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.yield

/** Long enough for a moving map to come to rest. */
private val DEBOUNCE = 350.milliseconds

/** The time a new event's marker has to be drawn as new. */
private val ARRIVAL = 5.seconds
private val TOAST = 6.seconds

/** "Created" means first stored, not just happened: a new source also brings eruptions that are weeks old. */
private val NEWS_AGE = 24.hours

/**
 * More changes than this in a second is a source's first load, or the backlog after a reconnect. Each one patched means
 * sorting and drawing everything again, so past this they become one reload.
 */
private const val BURST = 50
private val BURST_TIME = 1.seconds

/** What the map has loaded. */
internal data class SessionState(
    val snapshot: MapSnapshot? = null,
    /** The zoom and the query the snapshot was asked with: they, not the camera's, say what a server cluster holds. */
    val snapshotZoom: Int = MapViewport.World.zoom,
    val snapshotQuery: EventQuery = EventQuery(),
    val sources: Map<String, Source> = emptyMap(),
    val loading: Boolean = false,
    /** Why the last load failed. What was loaded before stays. */
    val failure: LoadFailure? = null,
    val lastLoad: Instant? = null,
    /** Events that have just arrived in view, for a few seconds. */
    val arrivals: Set<UUID> = emptySet(),
    /** The newest severe or extreme arrival in view, for a few seconds. */
    val toast: HazardEvent? = null,
) {
    /** Its source has missed three polls (DECISIONS #8): the event is faded, not hidden. */
    fun isStale(event: HazardEvent, now: Instant): Boolean = sources[event.source]?.isStale(now) ?: false
}

/**
 * Loads the events in view and keeps them current. A port of the loading half of LiveMapModel.swift. Main thread only.
 */
internal class MapSession(
    private val repository: EventRepository,
    private val scope: CoroutineScope,
    private val now: () -> Instant,
    private val query: EventQuery = EventQuery(),
) {
    private val mutableState = MutableStateFlow(SessionState())
    val state: StateFlow<SessionState> = mutableState.asStateFlow()

    private var viewport = MapViewport.World
    private var load: Job? = null
    private var toastEnd: Job? = null
    private val burst = Burst()

    /** Loads once the map has rested. */
    fun viewportChanged(viewport: MapViewport) {
        if (viewport == this.viewport && state.value.snapshot != null) return
        this.viewport = viewport
        loadAfter(DEBOUNCE)
    }

    /** Loads at once, in place of a load that waits or runs. */
    fun reload() = loadAfter(Duration.ZERO)

    /** Before [streamReady], an event the stream calls new is only one we missed. */
    fun apply(change: LiveChange, streamReady: Boolean) {
        when (change) {
            // The stream is open before this load, so no change can fall between the two.
            LiveChange.Ready,
            LiveChange.Reset -> reload()
            is LiveChange.Created -> {
                if (streamReady) noteArrival(change.event)
                upsert(change.event)
            }
            is LiveChange.Upsert -> upsert(change.event)
            is LiveChange.Removed -> remove(change.id)
        }
    }

    fun dismissToast() {
        toastEnd?.cancel()
        mutableState.update { it.copy(toast = null) }
    }

    private fun loadAfter(wait: Duration) {
        load?.cancel()
        load = scope.launch {
            // Even without a wait, so that a second reload in the same turn replaces this one before it asks.
            if (wait > Duration.ZERO) delay(wait) else yield()
            load(viewport)
        }
    }

    private suspend fun load(viewport: MapViewport) = coroutineScope {
        mutableState.update { it.copy(loading = true) }
        val sources = async { repository.sources() }
        val events = repository.snapshot(query, viewport)
        val sourceList = (sources.await() as? Outcome.Ok)?.value?.associateBy { it.id }
        // A newer load has cancelled this one: its answer is the one to show.
        ensureActive()
        mutableState.update { state ->
            val rest = state.copy(loading = false, sources = sourceList ?: state.sources)
            when (events) {
                is Outcome.Failed -> rest.copy(failure = events.failure)
                is Outcome.Ok ->
                    rest.copy(
                        snapshot = events.value,
                        snapshotZoom = viewport.zoom,
                        snapshotQuery = query,
                        failure = null,
                        lastLoad = now(),
                    )
            }
        }
    }

    private fun upsert(event: HazardEvent) {
        val snapshot = state.value.snapshot ?: return
        val inView = event.centroid in viewport.box
        when {
            !inView && !snapshot.shows(event.id) -> Unit
            !snapshot.isWhole(viewport) || burst.isOn(now()) -> loadAfter(DEBOUNCE)
            else -> {
                val others = snapshot.events.filter { it.id != event.id }
                val belongs = inView && query.matches(event, now())
                show(snapshot, if (belongs) (others + event).sortedForDisplay() else others)
            }
        }
    }

    private fun remove(id: UUID) {
        val snapshot = state.value.snapshot ?: return
        val shown = snapshot.shows(id)
        when {
            snapshot.isWhole(viewport) && !shown -> Unit
            snapshot.isWhole(viewport) && !burst.isOn(now()) -> show(snapshot, snapshot.events.filter { it.id != id })
            // It may be in a cluster, or make room for an event that was cut.
            shown || snapshot.clusters.isNotEmpty() || snapshot.truncated -> loadAfter(DEBOUNCE)
        }
    }

    private fun show(snapshot: MapSnapshot, events: List<HazardEvent>) = mutableState.update {
        it.copy(snapshot = snapshot.copy(events = events))
    }

    private fun noteArrival(event: HazardEvent) {
        val time = now()
        val isNews = event.updatedAt >= time.minus(NEWS_AGE.toJavaDuration())
        if (!isNews || event.centroid !in viewport.box || !query.matches(event, time)) return
        mutableState.update { it.copy(arrivals = it.arrivals + event.id) }
        scope.launch {
            delay(ARRIVAL)
            mutableState.update { it.copy(arrivals = it.arrivals - event.id) }
        }
        if (event.severity >= Severity.Severe) toast(event)
    }

    private fun toast(event: HazardEvent) {
        toastEnd?.cancel()
        mutableState.update { it.copy(toast = event) }
        toastEnd = scope.launch {
            delay(TOAST)
            mutableState.update { it.copy(toast = null) }
        }
    }
}

private fun MapSnapshot.shows(id: UUID) = events.any { it.id == id }

/**
 * Only the whole list of events in view can be changed here. Below zoom 6 the server alone knows which cluster an event
 * joins, and when the list was cut, whether an event is among those it sends.
 */
private fun MapSnapshot.isWhole(viewport: MapViewport) = viewport.zoom >= MapViewport.DETAIL_ZOOM && !truncated

private class Burst {
    private var end = Instant.MIN
    private var count = 0

    /** Counts a change that is about to be drawn. */
    fun isOn(time: Instant): Boolean {
        if (time > end) {
            end = time.plus(BURST_TIME.toJavaDuration())
            count = 0
        }
        count++
        return count > BURST
    }
}
