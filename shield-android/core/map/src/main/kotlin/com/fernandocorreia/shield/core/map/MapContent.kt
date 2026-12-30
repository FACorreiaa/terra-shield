package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Severity
import java.util.UUID

/** An event on the map. [label] is what TalkBack says, built by the screen. */
public data class EventMarker(val event: HazardEvent, val stale: Boolean, val label: String)

/** What TalkBack says for a cluster: the server's, and those the map makes itself. */
public fun interface ClusterLabel {
    public fun of(count: Int, highest: Severity): String
}

/** All that the map shows over its tiles. */
public data class MapContent(
    val events: List<EventMarker> = emptyList(),
    val clusters: List<EventCluster> = emptyList(),
    val selectedId: UUID? = null,
    val clusterLabel: ClusterLabel = ClusterLabel { _, _ -> "" },
)

/** What a person did on the map, or where it came to rest. */
public sealed interface MapEvent {
    public data class ViewportChanged(val viewport: MapViewport) : MapEvent

    public data class EventTapped(val id: UUID) : MapEvent

    public data class ServerClusterTapped(val cluster: EventCluster) : MapEvent

    /** A cluster that the map made of its own markers. */
    public data class ClusterTapped(val ids: List<UUID>) : MapEvent

    public data object EmptyTapped : MapEvent
}
