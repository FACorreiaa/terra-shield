package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Source
import kotlinx.coroutines.flow.Flow

/** Everything about events that comes from our API. */
public interface EventRepository {
    /** The events in [viewport] that match [query]; the server clusters them below [MapViewport.DETAIL_ZOOM]. */
    public suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot>

    public suspend fun sources(): Outcome<List<Source>>

    /** Changes to every event, resumed after [cursor]. */
    public fun changes(cursor: String?): Flow<LiveUpdate>
}
