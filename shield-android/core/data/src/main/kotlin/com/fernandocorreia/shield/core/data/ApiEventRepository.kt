package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.endpoint.EventsApi
import com.fernandocorreia.shield.core.api.endpoint.SourcesApi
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
import java.time.Clock
import java.time.temporal.ChronoUnit
import javax.inject.Inject
import kotlin.time.toJavaDuration
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

internal class ApiEventRepository
@Inject
constructor(
    private val events: EventsApi,
    private val sources: SourcesApi,
    private val stream: EventStream,
    private val clock: Clock,
) : EventRepository {
    override suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot> =
        apiCall({ list ->
            val snapshot = list.toSnapshot()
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
                since =
                    query.window?.let { clock.instant().minus(it.toJavaDuration()).truncatedTo(ChronoUnit.SECONDS) },
            )
        }

    override suspend fun sources(): Outcome<List<Source>> = apiCall({ it.toSources() }) { sources.listSources() }

    override fun changes(cursor: String?): Flow<LiveUpdate> = stream.open(cursor).map { it.toUpdate() }

    /** Sorted, so the same query is always the same address and the HTTP cache finds it. */
    private fun list(values: List<String>) = values.sorted().joinToString(",")
}
