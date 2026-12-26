package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.RelatedEvent
import java.time.Instant
import java.util.UUID
import kotlin.time.toJavaDuration

/** All that the monitor shows. */
internal data class MonitorState(val session: SessionState, val connection: ConnectionState, val panel: Panel) {
    /** The last load, or while live the last sign of the server: a heartbeat confirms the data too. */
    fun lastUpdate(now: Instant): Instant? =
        if (connection.isLive(now)) listOfNotNull(session.lastLoad, connection.lastActivity).maxOrNull()
        else session.lastLoad

    /** Three polls have brought nothing, and the stream is silent. Before the first load there is nothing to be old. */
    fun dataIsStale(now: Instant): Boolean =
        !connection.isLive(now) && session.lastLoad != null && now > session.lastLoad.plus(STALE.toJavaDuration())

    private companion object {
        val STALE = POLL * 3
    }
}

/** What a person, or the map, did. */
internal sealed interface MonitorAction {
    data class ViewportChanged(val viewport: MapViewport) : MonitorAction

    /** On the map, in a list, or in the toast. */
    data class EventTapped(val id: UUID) : MonitorAction

    data class RelatedTapped(val event: RelatedEvent) : MonitorAction

    data class ServerClusterTapped(val cluster: EventCluster) : MonitorAction

    data class MapClusterTapped(val ids: List<UUID>) : MonitorAction

    data object EmptyMapTapped : MonitorAction

    data object ClosePanel : MonitorAction

    /** The capsule's and the event list's "Retry", whatever else is open. */
    data object ReloadMap : MonitorAction

    /** "Retry" in an open event or an open cluster's list. */
    data object RetryPanel : MonitorAction

    data object ToastDismissed : MonitorAction

    data class TitleFocused(val id: UUID) : MonitorAction
}
