package com.fernandocorreia.shield.core.map

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.unit.Dp
import com.fernandocorreia.shield.core.designsystem.marker.ClusterArt
import com.fernandocorreia.shield.core.designsystem.marker.MarkerArt
import com.fernandocorreia.shield.core.designsystem.marker.MarkerState
import com.fernandocorreia.shield.core.designsystem.marker.side
import com.fernandocorreia.shield.core.designsystem.marker.size
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.MapObstacle
import com.fernandocorreia.shield.core.model.MapPoint
import com.fernandocorreia.shield.core.model.MarkerCluster
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.SeverityShare
import com.fernandocorreia.shield.core.model.clusterRadius
import com.fernandocorreia.shield.core.model.layoutMarkers
import java.util.UUID
import kotlin.math.hypot
import kotlin.math.max

/** What is drawn at a place. Equal ones share one image. */
internal sealed interface Picture {
    val size: Dp

    data class Marker(val art: MarkerArt) : Picture {
        override val size: Dp
            get() = art.size()
    }

    data class Cluster(val art: ClusterArt) : Picture {
        override val size: Dp
            get() = art.size()
    }
}

/** One thing the map draws, says and lets a person tap. */
internal data class Placed(
    /** Stays the same while the thing does. */
    val key: String,
    val coordinate: Coordinate,
    val severity: Severity,
    val label: String,
    val tap: MapEvent,
    val picture: Picture,
    /** Half its width in dp, without what lies around it. */
    val radius: Float,
    /** The higher is drawn over the lower. */
    val order: Int,
    val isSelected: Boolean = false,
)

private const val CLUSTER_ORDER = 0
private const val QUIET_ORDER = 10
private const val HAZARD_ORDER = 20
private const val SELECTED_ORDER = 100

/** What [content] looks like at MapLibre's [zoom], the lowest first. Slow with many events: not for the main thread. */
internal fun place(content: MapContent, zoom: Double): List<Placed> {
    val markers = content.events.associateBy { it.event.id }
    val layout =
        layoutMarkers(
            points = content.events.map { it.toPoint() },
            obstacles = content.clusters.map { MapObstacle(it.centroid, clusterRadius(it.count)) },
            zoom = zoom,
            selectedId = content.selectedId,
        )
    val clusters =
        content.clusters.map { it.toPlaced(content.clusterLabel) } +
            layout.clusters.map { it.toPlaced(content.clusterLabel) }
    val events = layout.markers.mapNotNull { point -> markers[point.id]?.toPlaced(content.selectedId) }
    return (clusters + events).sortedBy { it.order }
}

private fun EventMarker.toPoint() =
    MapPoint(
        id = event.id,
        coordinate = event.centroid,
        severity = event.severity,
        group =
            when (event.type) {
                HazardType.Conflict -> MapPoint.Group.Conflict
                HazardType.VolcanicAsh -> MapPoint.Group.Ash
                else -> MapPoint.Group.Hazard
            },
        resolved = event.isResolved,
    )

private fun EventMarker.toPlaced(selectedId: UUID?): Placed {
    val selected = event.id == selectedId
    val state =
        when {
            // A finished event isn't waiting on its source.
            event.isResolved -> MarkerState.Resolved
            stale -> MarkerState.Stale
            else -> MarkerState.Live
        }
    val quiet = event.isResolved || event.type == HazardType.Conflict || event.type == HazardType.VolcanicAsh
    return Placed(
        key = event.id.toString(),
        coordinate = event.centroid,
        severity = event.severity,
        label = label,
        tap = MapEvent.EventTapped(event.id),
        picture = Picture.Marker(MarkerArt(event.type, event.severity, event.kind, state, selected)),
        radius = event.severity.side.value / 2,
        order =
            when {
                selected -> SELECTED_ORDER
                quiet -> QUIET_ORDER + event.severity.ordinal
                else -> HAZARD_ORDER + event.severity.ordinal
            },
        isSelected = selected,
    )
}

private fun EventCluster.toPlaced(label: ClusterLabel) =
    placedCluster(
        "server/$id",
        centroid,
        ClusterArt(count, maxSeverity, severityShares),
        label,
        MapEvent.ServerClusterTapped(this),
    )

private fun MarkerCluster.toPlaced(label: ClusterLabel): Placed {
    val counts = members.groupingBy { it.severity }.eachCount().toSortedMap(reverseOrder())
    val shares = counts.map { (severity, count) -> SeverityShare(severity, count.toDouble() / members.size) }
    return placedCluster(
        "map/${members.first().id}/${members.size}",
        coordinate,
        ClusterArt(members.size, counts.firstKey(), shares),
        label,
        MapEvent.ClusterTapped(members.map { it.id }),
    )
}

private fun placedCluster(key: String, coordinate: Coordinate, art: ClusterArt, label: ClusterLabel, tap: MapEvent) =
    Placed(
        key = key,
        coordinate = coordinate,
        severity = art.maxSeverity,
        label = label.of(art.count, art.maxSeverity),
        tap = tap,
        picture = Picture.Cluster(art),
        radius = clusterRadius(art.count).toFloat(),
        order = CLUSTER_ORDER,
    )

/** A finger is this wide of its aim, in dp. */
private const val REACH = 24f

/**
 * The nearest of [placed] that a tap [at] a pixel can mean, if any. [position] gives a place's pixel in one copy of the
 * world, and the copies are [worldWidth] pixels apart.
 */
internal fun hit(
    placed: List<Placed>,
    at: Offset,
    density: Float,
    worldWidth: Float,
    position: (Coordinate) -> Offset,
): Placed? =
    placed
        .map { thing ->
            val offset = position(thing.coordinate) - at
            val across = (offset.x + worldWidth / 2).mod(worldWidth) - worldWidth / 2
            thing to hypot(across, offset.y)
        }
        .filter { (thing, distance) -> distance <= max(REACH, thing.radius) * density }
        .minByOrNull { (_, distance) -> distance }
        ?.first
