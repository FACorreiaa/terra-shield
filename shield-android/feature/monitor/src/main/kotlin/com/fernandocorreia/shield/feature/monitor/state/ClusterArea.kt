package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventCountry
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.sortedForDisplay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow

/** Twice what the address's four decimals can move an edge. */
private const val MARGIN = 0.0002

private const val HALF_TURN = 180.0
private const val FULL_TURN = 360.0
private const val POLE = 90.0

/** The events behind one circle on the map, as they were when it was tapped: the list doesn't follow the map. */
internal data class ClusterAreaState(
    /** What the circle said. */
    val count: Int,
    /** To zoom to. */
    val box: GeoBox,
    val events: List<HazardEvent> = emptyList(),
    /** The server sent fewer events than the box holds, and some of the circle's are missing. */
    val truncated: Boolean = false,
    val loading: Boolean = false,
    val failure: LoadFailure? = null,
) {
    /** The countries the events are in, most events first. One offshore counts for none. */
    val countryCodes: List<String>
        get() =
            events
                .flatMap { event -> event.countries.filter { it.relation == EventCountry.Relation.Within } }
                .groupingBy { it.iso2 }
                .eachCount()
                .entries
                .sortedWith(compareByDescending<Map.Entry<String, Int>> { it.value }.thenBy { it.key })
                .map { it.key }
}

/**
 * A server cluster has only its counts and its box, so its events are asked for: all those in the box, and of them the
 * ones the server merged into it. [zoom] and [query] are those the cluster came with. Each collection asks again.
 */
internal fun EventRepository.eventsIn(cluster: EventCluster, zoom: Int, query: EventQuery): Flow<ClusterAreaState> =
    flow {
        val area = ClusterAreaState(cluster.count, cluster.box)
        emit(area.copy(loading = true))
        // From this zoom the server clusters nothing.
        when (val answer = snapshot(query, MapViewport(requestBox(cluster), MapViewport.DETAIL_ZOOM))) {
            is Outcome.Failed -> emit(area.copy(failure = answer.failure))
            is Outcome.Ok -> {
                val events = answer.value.events.filter { cluster.contains(it.centroid, zoom) }.sortedForDisplay()
                emit(area.copy(events = events, truncated = answer.value.truncated && events.size < cluster.count))
            }
        }
    }

/** A cluster that the map made of its own markers. */
internal fun areaOf(events: List<HazardEvent>): ClusterAreaState {
    // Across ±180° too, the box is the small one.
    val places = EventGeometry.unwrapped(events.map { it.centroid })
    return ClusterAreaState(
        count = events.size,
        box =
            GeoBox(
                minLongitude = wrapped(places.minOf { it.longitude }),
                minLatitude = places.minOf { it.latitude },
                maxLongitude = wrapped(places.maxOf { it.longitude }),
                maxLatitude = places.maxOf { it.latitude },
            ),
        events = events.sortedForDisplay(),
    )
}

private fun wrapped(longitude: Double) =
    when {
        longitude > HALF_TURN -> longitude - FULL_TURN
        longitude < -HALF_TURN -> longitude + FULL_TURN
        else -> longitude
    }

/** The events on the edges of the box make it, and rounding the box for the address could leave them out. */
internal fun requestBox(cluster: EventCluster): GeoBox =
    with(cluster.box) {
        GeoBox(
            minLongitude = (minLongitude - MARGIN).coerceAtLeast(-HALF_TURN),
            minLatitude = (minLatitude - MARGIN).coerceAtLeast(-POLE),
            maxLongitude = (maxLongitude + MARGIN).coerceAtMost(HALF_TURN),
            maxLatitude = (maxLatitude + MARGIN).coerceAtMost(POLE),
        )
    }
