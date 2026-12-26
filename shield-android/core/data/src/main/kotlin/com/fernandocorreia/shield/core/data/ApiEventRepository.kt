package com.fernandocorreia.shield.core.data

import android.util.Log
import com.fernandocorreia.shield.core.api.endpoint.EventsApi
import com.fernandocorreia.shield.core.api.endpoint.SourcesApi
import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.Source
import com.fernandocorreia.shield.core.network.EventStream
import com.fernandocorreia.shield.core.network.apiCall
import com.fernandocorreia.shield.core.network.apiCallOrNull
import java.time.Clock
import java.time.temporal.ChronoUnit
import java.util.UUID
import javax.inject.Inject
import kotlin.time.toJavaDuration
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.withContext

internal class ApiEventRepository(
    private val events: EventsApi,
    private val sources: SourcesApi,
    private val stream: EventStream,
    private val clock: Clock,
    /** Reads the answers: a burst of changes is too much work for the thread that draws. */
    private val work: CoroutineDispatcher,
    /** Told of each record that is left out: its kind and id, never what was in it. */
    private val log: (String) -> Unit,
) : EventRepository {
    @Inject
    constructor(
        events: EventsApi,
        sources: SourcesApi,
        stream: EventStream,
        clock: Clock,
    ) : this(events, sources, stream, clock, Dispatchers.Default, { Log.w("Evenwatch", it) })

    override suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot> =
        withContext(work) {
            apiCall({ list ->
                val snapshot = list.toSnapshot(log)
                // Matching again here keeps the time window exact, and agrees with how a live change is matched.
                snapshot.copy(events = snapshot.events.filter { query.matches(it, clock.instant()) })
            }) {
                // What the server does by itself is left out.
                events.listEvents(
                    bbox = viewport.box.parameter,
                    zoom = viewport.zoom,
                    type = list(query.types.map { it.wire }).takeIf { query.types != HazardType.hazards.toSet() },
                    severity =
                        list(Severity.entries.filter { it >= query.minimumSeverity }.map { it.wire }).takeIf {
                            query.minimumSeverity != Severity.Minor
                        },
                    kind = list(query.kinds.map { it.wire }),
                    status = if (query.includeResolved) "active,resolved" else null,
                    country = query.country,
                    // An active event matches any window (ADR 36), and a time that moves every second would make every
                    // poll a new address, which the cache can't answer.
                    since =
                        query.window
                            ?.takeIf { query.includeResolved }
                            ?.let { clock.instant().minus(it.toJavaDuration()).truncatedTo(ChronoUnit.SECONDS) },
                )
            }
        }

    override suspend fun detail(id: UUID): Outcome<EventDetail?> =
        withContext(work) {
            // Without its event there is no detail: `apiCall` makes a failure of it.
            apiCallOrNull({ requireNotNull(it.toDetail(log)) }) { events.getEvent(id.toString()) }
        }

    override suspend fun sources(): Outcome<List<Source>> =
        withContext(work) { apiCall({ it.toSources(log) }) { sources.listSources() } }

    override fun changes(cursor: String?): Flow<LiveUpdate> = stream.open(cursor).map { it.toUpdate(log) }.flowOn(work)

    /** Sorted, so the same filters always make the same address. */
    private fun list(values: List<String>) = values.sorted().joinToString(",")
}
