package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Source
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import kotlinx.coroutines.flow.Flow

/** Everything about events that comes from our API. */
public interface EventRepository {
    /** The events in [viewport] that match [query]; the server clusters them below [MapViewport.DETAIL_ZOOM]. */
    public suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot>

    public suspend fun sources(): Outcome<List<Source>>

    /**
     * Changes to every event, wherever it is, resumed after [cursor]. One connection: it ends when the server closes
     * it, and fails with [StreamUnavailable] when the server refuses it for now or another [IOException] when it
     * breaks. Connecting again is the collector's work.
     */
    public fun changes(cursor: String?): Flow<LiveUpdate>
}
