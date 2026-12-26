package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.RelatedEvent
import java.util.UUID
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.launch

/**
 * The open event, and under it the open cluster's list. A port of the selection half of LiveMapModel.swift. Main thread
 * only.
 */
@Suppress("TooManyFunctions") // Opening one thing closes another, so they change together.
internal class Selection(private val repository: EventRepository, private val scope: CoroutineScope) {
    private val mutablePanel = MutableStateFlow<Panel>(Panel.Events)
    val panel: StateFlow<Panel> = mutablePanel.asStateFlow()

    private var detail: Panel.Detail? = null
        set(value) {
            field = value
            publish()
        }

    private var area: ClusterAreaState? = null
        set(value) {
            field = value
            publish()
        }

    private var detailLoad: Job? = null
    private var relatedLoad: Job? = null
    private var relatedTapped: RelatedEvent? = null
    private var areaLoad: Job? = null
    private var areaSource: Flow<ClusterAreaState>? = null

    private fun publish() {
        mutablePanel.value = detail ?: area?.let(Panel::Area) ?: Panel.Events
    }

    fun select(event: HazardEvent) {
        if (event.id == detail?.id) return
        show(DetailState.Loading(event), focusTitle = false)
        loadDetail()
    }

    private fun show(state: DetailState?, focusTitle: Boolean) {
        detailLoad?.cancel()
        relatedLoad?.cancel()
        detail = state?.let { Panel.Detail(it.event.id, it, opening = null, focusTitle = focusTitle) }
    }

    /** Asks for the open event again. What is shown stays until the answer comes. */
    fun loadDetail() {
        val id = detail?.id ?: return
        detailLoad?.cancel()
        detailLoad = scope.launch {
            val answer = repository.detail(id)
            ensureActive()
            detail = detail?.let { it.copy(detail = it.detail.after(answer)) }
        }
    }

    /**
     * Another source's report, in place of the one shown once it has loaded: a link has no severity and no place to
     * show meanwhile.
     */
    fun open(related: RelatedEvent) {
        if (related.id == detail?.id) return
        relatedLoad?.cancel()
        relatedTapped = related
        fun say(outcome: RelatedOpening.Outcome) {
            detail = detail?.copy(opening = RelatedOpening(related.id, outcome))
        }
        say(RelatedOpening.Outcome.Loading)
        relatedLoad = scope.launch {
            val answer = repository.detail(related.id)
            ensureActive()
            when (answer) {
                is Outcome.Failed -> say(RelatedOpening.Outcome.Failed)
                is Outcome.Ok ->
                    answer.value?.let { show(DetailState.Loaded(it), focusTitle = true) }
                        ?: say(RelatedOpening.Outcome.Gone)
            }
        }
    }

    /** The server's cluster, from an answer asked for at [zoom] with [query]. */
    fun openCluster(cluster: EventCluster, zoom: Int, query: EventQuery) =
        openArea(repository.eventsIn(cluster, zoom, query))

    /** The map's own cluster: its events are known. */
    fun openCluster(events: List<HazardEvent>) = openArea(flowOf(areaOf(events)))

    private fun openArea(source: Flow<ClusterAreaState>) {
        show(null, focusTitle = false)
        areaSource = source
        loadArea()
    }

    private fun loadArea() {
        areaLoad?.cancel()
        // At once, so the panel never shows something else in between.
        areaLoad =
            scope.launch(start = CoroutineStart.UNDISPATCHED) {
                areaSource?.collect {
                    ensureActive()
                    area = it
                }
            }
    }

    /** Loads again what is shown, if it failed. */
    fun retry() {
        val shown = detail
        when {
            shown == null -> if (area?.failure != null) loadArea()
            shown.detail is DetailState.Failed -> {
                detail = shown.copy(detail = DetailState.Loading(shown.detail.event))
                loadDetail()
            }
        }
    }

    fun apply(change: LiveChange) {
        when (change) {
            is LiveChange.Created -> refresh(change.event)
            is LiveChange.Upsert -> refresh(change.event)
            is LiveChange.Removed -> withdraw(change.id)
            // Too much was missed to say what happened to it.
            LiveChange.Reset -> loadDetail()
            LiveChange.Ready -> Unit
        }
    }

    private fun refresh(event: HazardEvent) {
        val shown = detail ?: return
        if (shown.id == event.id) {
            detail = shown.copy(detail = shown.detail.with(event))
            loadDetail()
        }
        // The answer on its way may be from before this change.
        if (shown.isOpening(event.id)) relatedTapped?.let(::open)
    }

    /** An open event stays open and says that it is gone: closing it would hide why its marker went. */
    private fun withdraw(id: UUID) {
        val shown = detail ?: return
        if (shown.id == id) {
            detailLoad?.cancel()
            detail = shown.copy(detail = shown.detail.gone())
        }
        if (shown.isOpening(id)) {
            relatedLoad?.cancel()
            detail = detail?.copy(opening = RelatedOpening(id, RelatedOpening.Outcome.Gone))
        }
    }

    private fun Panel.Detail.isOpening(id: UUID) = opening == RelatedOpening(id, RelatedOpening.Outcome.Loading)

    /** TalkBack is on the title of [id]. A late call for the event before changes nothing. */
    fun titleFocused(id: UUID) {
        detail = detail?.let { if (it.id == id) it.copy(focusTitle = false) else it }
    }

    /** The event first, then the list under it. */
    fun close() {
        if (detail != null) return show(null, focusTitle = false)
        areaLoad?.cancel()
        area = null
    }
}
