@file:OptIn(ExperimentalCoroutinesApi::class)

package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.Source
import java.time.Instant
import java.util.UUID
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.test.TestScope

/** Answers as the test says, and keeps what it was asked. */
internal class FakeEventRepository : EventRepository {
    val asked = mutableListOf<Pair<EventQuery, MapViewport>>()
    val details = mutableListOf<UUID>()
    val cursors = mutableListOf<String?>()
    var sourceCalls = 0

    /** How many streams are open now. */
    var open = 0

    var onSnapshot: suspend (EventQuery, MapViewport) -> Outcome<MapSnapshot> = { _, _ -> Outcome.Ok(snapshot()) }
    var onDetail: suspend (UUID) -> Outcome<EventDetail?> = { Outcome.Ok(null) }
    var onSources: suspend () -> Outcome<List<Source>> = { Outcome.Ok(emptyList()) }

    /** Silent, and open until it is cancelled. */
    var onChanges: (String?) -> Flow<LiveUpdate> = { flow { awaitCancellation() } }

    val snapshotCalls
        get() = asked.size

    override suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot> {
        asked += query to viewport
        return onSnapshot(query, viewport)
    }

    override suspend fun detail(id: UUID): Outcome<EventDetail?> {
        details += id
        return onDetail(id)
    }

    override suspend fun sources(): Outcome<List<Source>> {
        sourceCalls++
        return onSources()
    }

    override fun changes(cursor: String?): Flow<LiveUpdate> {
        cursors += cursor
        val updates = onChanges(cursor)
        return flow {
            open++
            try {
                updates.collect { emit(it) }
            } finally {
                open--
            }
        }
    }
}

internal val START: Instant = Instant.parse("2026-11-16T14:20:00Z")

/** The test's own clock: it moves only when the test says so. */
internal fun TestScope.now(): Instant = START.plusMillis(testScheduler.currentTime)

internal fun snapshot(vararg events: HazardEvent, truncated: Boolean = false) =
    MapSnapshot(events.toList(), clusters = emptyList(), truncated = truncated, generatedAt = START)

internal fun uuid(n: Int): UUID = UUID.fromString("00000000-0000-4000-8000-%012d".format(n))

internal val Europe = GeoBox(-25.0, 34.0, 45.0, 72.0)
internal val Paris = Coordinate(48.0, 2.0)
internal val Sydney = Coordinate(-33.0, 151.0)

internal fun event(
    n: Int,
    severity: Severity = Severity.Moderate,
    at: Coordinate = Paris,
    source: String = "usgs",
    type: HazardType = HazardType.Wildfire,
) =
    HazardEvent(
        id = uuid(n),
        source = source,
        type = type,
        kind = EventKind.Observed,
        severity = severity,
        sourceSeverity = null,
        title = "Event $n",
        centroid = at,
        observedAt = START,
        updatedAt = START,
        fetchedAt = START,
    )
