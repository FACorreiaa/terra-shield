package com.fernandocorreia.shield.core.model

import java.util.UUID
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.atan
import kotlin.math.exp
import kotlin.math.floor
import kotlin.math.hypot
import kotlin.math.log10
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow

/** What the layout needs to know of an event. */
public data class MapPoint(
    val id: UUID,
    val coordinate: Coordinate,
    val severity: Severity,
    val group: Group,
    val resolved: Boolean = false,
) {
    public enum class Group {
        Hazard,
        Conflict,
        Ash,
    }
}

/** Something already drawn that markers must keep clear of: a server cluster. [radius] is in dp. */
public data class MapObstacle(val coordinate: Coordinate, val radius: Double)

public data class MarkerCluster(
    val coordinate: Coordinate,
    val group: MapPoint.Group,
    val members: List<MapPoint>,
)

/** Every point is in exactly one place: a cluster's members, [markers] or [hidden]. */
public data class MarkerLayout(
    val clusters: List<MarkerCluster>,
    val markers: List<MapPoint>,
    val hidden: List<MapPoint>,
)

private const val SMALLEST_BUBBLE = 36
private const val BUBBLE_GROWTH = 20
private const val FULL_GROWTH_COUNT = 500.0

/** Half a cluster bubble's width in dp: 18 for 2 events, up to 28 from 1,000 (the web's `clusterArt.ts`). */
public fun clusterRadius(count: Int): Double {
    val growth = min(1.0, log10(max(count, 2) / 2.0) / log10(FULL_GROWTH_COUNT))
    return (SMALLEST_BUBBLE + BUBBLE_GROWTH * growth) / 2
}

/** MapLibre's zoom from which the server sends single events and the app clusters them (the API's zoom 6). */
private const val LOCAL_CLUSTERING_ZOOM = MapViewport.DETAIL_ZOOM - 1
private const val TILE_SIZE = 512.0

/**
 * Decides what the map draws, as MapKit does on iPhone (`MapAnnotations.swift`): near hazards join a cluster, near
 * conflicts join another, and of the markers left the more important hides the ones it covers.
 *
 * [zoom] is MapLibre's, not the API's ([MapViewport.zoom]). Distances are in dp.
 */
public fun layoutMarkers(
    points: List<MapPoint>,
    obstacles: List<MapObstacle>,
    zoom: Double,
    selectedId: UUID?,
    clusterDistance: Double = 40.0,
    markerRadius: Double = 14.0,
): MarkerLayout {
    val world = TILE_SIZE * 2.0.pow(zoom)
    val placed = points.map { Placed(it, it.coordinate.x(world), it.coordinate.y(world)) }
    val clusters =
        if (zoom < LOCAL_CLUSTERING_ZOOM) emptyList()
        else
            MapPoint.Group.entries.flatMap { group ->
                clusters(placed.filter { it.joins(group, selectedId) }, world, clusterDistance)
            }

    // Clusters are always shown, so they are in place before any marker is tried.
    val bubbles =
        obstacles.map { Bubble(it.coordinate.x(world), it.coordinate.y(world), it.radius) } +
            clusters.map { Bubble(it.x, it.y, clusterRadius(it.members.size)) }
    val taken = Grid<Bubble>(world, markerRadius + max(markerRadius, bubbles.maxOfOrNull { it.radius } ?: 0.0))
    bubbles.forEach(taken::add)

    val clustered = clusters.flatMapTo(HashSet()) { cluster -> cluster.members.map { it.point.id } }
    val (markers, hidden) =
        placed
            .filter { it.point.id !in clustered }
            .sortedWith(compareByDescending<Placed> { it.point.priority(selectedId) }.thenBy { it.point.id })
            .partition { marker ->
                val shown =
                    marker.point.priority(selectedId) >= ALWAYS_SHOWN ||
                        taken.around(marker).none { (bubble, distance) -> distance < bubble.radius + markerRadius }
                if (shown && marker.point.group != MapPoint.Group.Ash) {
                    taken.add(Bubble(marker.x, marker.y, markerRadius))
                }
                shown
            }
    return MarkerLayout(clusters.map { it.toCluster(world) }, markers.map { it.point }, hidden.map { it.point })
}

private interface Positioned {
    val x: Double
    val y: Double
}

private class Placed(val point: MapPoint, override val x: Double, override val y: Double) : Positioned {
    fun joins(group: MapPoint.Group, selectedId: UUID?) =
        point.group == group && group != MapPoint.Group.Ash && !point.resolved && point.id != selectedId
}

private class Bubble(override val x: Double, override val y: Double, val radius: Double) : Positioned

private class PlacedCluster(val members: List<Placed>, val x: Double, val y: Double) {
    fun toCluster(world: Double) =
        MarkerCluster(
            Coordinate(latitudeOf(y / world), longitudeOf(x / world)),
            members.first().point.group,
            members.map { it.point },
        )
}

private const val ALWAYS_SHOWN = 1_000
private const val HAZARD = 100
private const val CONFLICT = 10

/** The order in which markers claim their place: MapKit's display priorities on iPhone. */
private fun MapPoint.priority(selectedId: UUID?): Int =
    when {
        id == selectedId -> ALWAYS_SHOWN + 1
        group == MapPoint.Group.Ash -> ALWAYS_SHOWN
        resolved -> 0
        group == MapPoint.Group.Conflict -> CONFLICT + severity.ordinal
        severity == Severity.Extreme -> ALWAYS_SHOWN
        else -> HAZARD + severity.ordinal
    }

/** The most severe point left gathers its free neighbours; two or more make a cluster at the middle of them. */
private fun clusters(points: List<Placed>, world: Double, distance: Double): List<PlacedCluster> {
    val grid = Grid<Placed>(world, distance)
    points.forEach(grid::add)
    val used = HashSet<Placed>()
    return points.sortedWith(compareByDescending<Placed> { it.point.severity }.thenBy { it.point.id }).mapNotNull { seed
        ->
        if (seed in used) return@mapNotNull null
        val members =
            grid
                .around(seed)
                .filter { (point, away) -> away <= distance && point !in used }
                .map { it.first }
                .sortedBy { it.point.id }
                .toList()
        if (members.size < 2) return@mapNotNull null
        used += members
        val x = seed.x + members.sumOf { shortestWay(seed.x, it.x, world) } / members.size
        PlacedCluster(members, x.mod(world), members.sumOf { it.y } / members.size)
    }
}

/** Buckets at least [reach] wide, so everything within reach is in the nine around a position. Wraps at ±180°. */
private class Grid<T : Positioned>(private val world: Double, reach: Double) {
    private val columns = floor(world / reach).toInt().coerceAtLeast(1)
    private val size = world / columns
    private val buckets = HashMap<Long, MutableList<T>>()

    fun add(item: T) {
        buckets.getOrPut(key(column(item.x), row(item.y))) { mutableListOf() }.add(item)
    }

    /** What is near [center], and some that isn't, each with its distance. */
    fun around(center: Positioned): Sequence<Pair<T, Double>> {
        val columnsAround = (-1..1).map { (column(center.x) + it).mod(columns) }.distinct()
        return columnsAround
            .asSequence()
            .flatMap { column -> (-1..1).asSequence().map { key(column, row(center.y) + it) } }
            .flatMap { buckets[it].orEmpty() }
            .map { it to hypot(shortestWay(center.x, it.x, world), it.y - center.y) }
    }

    private fun column(x: Double) = floor(x / size).toInt().mod(columns)

    private fun row(y: Double) = floor(y / size).toInt()

    private fun key(column: Int, row: Int) = column.toLong() shl Int.SIZE_BITS or row.toUInt().toLong()
}

/** From [from] to [to] along a parallel, crossing ±180° when that is shorter. */
private fun shortestWay(from: Double, to: Double, world: Double): Double {
    val straight = to - from
    return if (abs(straight) <= world / 2) straight else straight - world * if (straight > 0) 1 else -1
}

private fun Coordinate.x(world: Double) = mercatorX(longitude).mod(1.0) * world

private fun Coordinate.y(world: Double) = mercatorY(latitude) * world

private const val FULL_TURN = 360
private const val HALF_TURN = 180

private fun longitudeOf(x: Double) = x * FULL_TURN - HALF_TURN

private fun latitudeOf(y: Double) = HALF_TURN / 2 - FULL_TURN * atan(exp((y - 1.0 / 2) * 2 * PI)) / PI
