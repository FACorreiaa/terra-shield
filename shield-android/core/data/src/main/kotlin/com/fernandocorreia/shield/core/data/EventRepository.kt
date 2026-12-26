package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.model.CursorRefused
import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Source
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import java.util.UUID
import kotlinx.coroutines.flow.Flow

/** Everything about events that comes from our API. */
public interface EventRepository {
    /** The events in [viewport] that match [query]; the server clusters them below [MapViewport.DETAIL_ZOOM]. */
    public suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot>

    /** Null when the server doesn't have the event (404): it was withdrawn, or never existed. */
    public suspend fun detail(id: UUID): Outcome<EventDetail?>

    public suspend fun sources(): Outcome<List<Source>>

    /**
     * Changes to every event, wherever it is, resumed after [cursor]. One connection: it ends when the server closes
     * it, and fails with [StreamUnavailable] when the server refuses it for now, [CursorRefused] when it refuses
     * [cursor], or another [IOException] when it breaks. Connecting again is the collector's work.
     */
    public fun changes(cursor: String?): Flow<LiveUpdate>
}
