package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import java.time.Instant
import java.util.UUID
import kotlin.random.Random
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/** As often as the fastest source is read. A stream that died unnoticed can then never freeze the map. */
internal val POLL = 60.seconds

/** Long enough to turn the phone, or to answer a permission question. */
private val GRACE = 5.seconds

/** Everything the live map knows, without a screen. Main thread only. */
internal class MonitorModel(
    repository: EventRepository,
    private val scope: CoroutineScope,
    now: () -> Instant,
    random: Random,
) {
    private val session = MapSession(repository, scope, now)
    private val connection = LiveConnection(repository, now, random)
    private val selection = Selection(repository, scope)

    val state: StateFlow<MonitorState> =
        combine(session.state, connection.state, selection.panel, ::MonitorState)
            .stateIn(
                scope,
                SharingStarted.Eagerly,
                MonitorState(session.state.value, connection.state.value, selection.panel.value),
            )

    private var following: Job? = null
    private var stopping: Job? = null

    /** What the map held at the last look. */
    private var listed: Set<UUID> = emptySet()

    init {
        scope.launch {
            session.state.map { it.snapshot?.events.orEmpty() }.distinctUntilChanged().collect(::followOpenEvent)
        }
    }

    fun onAction(action: MonitorAction) {
        when (action) {
            is MonitorAction.ViewportChanged -> session.viewportChanged(action.viewport)
            is MonitorAction.EventTapped -> event(action.id)?.let(selection::select)
            is MonitorAction.RelatedTapped -> selection.open(action.event)
            is MonitorAction.ServerClusterTapped ->
                with(session.state.value) { selection.openCluster(action.cluster, snapshotZoom, snapshotQuery) }
            is MonitorAction.MapClusterTapped -> {
                val ids = action.ids.toSet()
                val events = session.state.value.snapshot?.events.orEmpty().filter { it.id in ids }
                if (events.isNotEmpty()) selection.openCluster(events)
            }
            // Of what is open, only the event is on the map.
            MonitorAction.EmptyMapTapped -> if (selection.panel.value is Panel.Detail) selection.close()
            MonitorAction.ClosePanel -> selection.close()
            MonitorAction.ReloadMap -> session.reload()
            MonitorAction.RetryPanel -> selection.retry()
            MonitorAction.ToastDismissed -> session.dismissToast()
            is MonitorAction.TitleFocused -> selection.titleFocused(action.id)
        }
    }

    /** Out of sight, the stream and the polling stop after a few seconds: they would only cost battery. */
    fun setVisible(visible: Boolean) {
        if (!visible) {
            if (stopping == null)
                stopping = scope.launch {
                    delay(GRACE)
                    following?.cancel()
                    following = null
                }
            return
        }
        stopping?.cancel()
        stopping = null
        if (following == null) following = scope.launch { follow() }
    }

    private suspend fun follow() = coroutineScope {
        // Not at first: the map hasn't said what it shows.
        if (session.state.value.snapshot != null) session.reload()
        launch { connection.follow(::changed) }
        while (true) {
            delay(POLL)
            session.reload()
        }
    }

    private fun changed(change: LiveChange) {
        // The open event first: once the map changes, [followOpenEvent] runs at once and would ask for it again.
        selection.apply(change)
        session.apply(change, streamReady = connection.state.value.ready)
    }

    /**
     * Without a stream the polls are the only news of the open event. A newer copy is as good as a live change. An
     * event that leaves the list was withdrawn, or is only out of view: the server knows which.
     */
    private fun followOpenEvent(events: List<HazardEvent>) {
        val before = listed
        listed = events.mapTo(mutableSetOf()) { it.id }
        val shown = (selection.panel.value as? Panel.Detail)?.detail ?: return
        val copy = events.find { it.id == shown.event.id }
        when {
            copy != null -> if (copy.fetchedAt > shown.event.fetchedAt) selection.apply(LiveChange.Upsert(copy))
            shown !is DetailState.Gone && shown.event.id in before -> selection.loadDetail()
        }
    }

    /** The map's copy first, because it is the freshest. An event in a list or a toast may not be on the map. */
    private fun event(id: UUID): HazardEvent? {
        val list = (selection.panel.value as? Panel.Area)?.area?.events.orEmpty()
        val loaded = session.state.value
        return (loaded.snapshot?.events.orEmpty() + list + listOfNotNull(loaded.toast)).find { it.id == id }
    }
}
