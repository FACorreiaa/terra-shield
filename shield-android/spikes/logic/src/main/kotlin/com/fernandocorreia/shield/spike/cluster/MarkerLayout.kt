package com.fernandocorreia.shield.spike.cluster

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.atan
import kotlin.math.exp
import kotlin.math.floor
import kotlin.math.ln
import kotlin.math.pow
import kotlin.math.sin

enum class Severity { Minor, Moderate, Severe, Extreme }

enum class Group { Hazard, Conflict, Ash }

data class MapPoint(
    val id: String,
    val latitude: Double,
    val longitude: Double,
    val severity: Severity,
    val group: Group,
    val resolved: Boolean = false,
)

data class MarkerCluster(val latitude: Double, val longitude: Double, val group: Group, val members: List<MapPoint>)

/** Every input point is in exactly one place: a cluster's members, [markers] or [hidden]. */
data class MarkerLayout(val clusters: List<MarkerCluster>, val markers: List<MapPoint>, val hidden: List<MapPoint>)

/** MapLibre's zoom from which the server sends single events and the app clusters them (the API's zoom 6). */
private const val LOCAL_CLUSTERING_ZOOM = 5.0
private const val TILE_SIZE = 512.0
private const val MAX_LATITUDE = 85.0511287798066

/**
 * Decides what the map draws, as MapKit does for the iPhone app (MapAnnotations.swift): near hazards join a cluster,
 * near conflicts join another, and of the markers left the more important hides the ones it covers.
 *
 * [zoom] is MapLibre's (512 px tiles); the radii are in dp.
 */
fun layoutMarkers(
    points: List<MapPoint>,
    zoom: Double,
    selectedId: String?,
    clusterRadius: Double = 40.0,
    collisionRadius: Double = 28.0,
): MarkerLayout {
    val world = TILE_SIZE * 2.0.pow(zoom)
    val placed = points.map { Placed(it, projectX(it.longitude) * world, projectY(it.latitude) * world) }
    val clusters =
        if (zoom < LOCAL_CLUSTERING_ZOOM) emptyList()
        else Group.entries.flatMap { group -> clusters(placed.filter { it.joins(group, selectedId) }, world, clusterRadius) }

    // Clusters are always shown, so they are in place before any marker is tried.
    val taken = Grid<Spot>(world, collisionRadius)
    clusters.forEach { taken.add(Spot(it.x, it.y)) }

    val clustered = clusters.flatMapTo(HashSet()) { cluster -> cluster.members.map { it.point.id } }
    val markers = mutableListOf<MapPoint>()
    val hidden = mutableListOf<MapPoint>()
    placed
        .filter { it.point.id !in clustered }
        .sortedWith(compareByDescending<Placed> { it.point.priority(selectedId) }.thenBy { it.point.id })
        .forEach { marker ->
            val point = marker.point
            if (point.priority(selectedId) < ALWAYS_SHOWN && taken.near(marker, collisionRadius).any()) {
                hidden += point
            } else {
                markers += point
                if (point.group != Group.Ash) taken.add(Spot(marker.x, marker.y))
            }
        }
    return MarkerLayout(clusters.map { it.toCluster(world) }, markers, hidden)
}

private interface Positioned {
    val x: Double
    val y: Double
}

private class Placed(val point: MapPoint, override val x: Double, override val y: Double) : Positioned {
    fun joins(group: Group, selectedId: String?) =
        point.group == group && group != Group.Ash && !point.resolved && point.id != selectedId
}

private class Spot(override val x: Double, override val y: Double) : Positioned

private class PlacedCluster(val members: List<Placed>, override val x: Double, override val y: Double) : Positioned {
    fun toCluster(world: Double) =
        MarkerCluster(latitudeOf(y / world), longitudeOf(x / world), members.first().point.group, members.map { it.point })
}

private const val ALWAYS_SHOWN = 1_000
private const val HAZARD = 100
private const val CONFLICT = 10

/** The order in which markers claim their place: MapKit's display priorities in the iPhone app. */
private fun MapPoint.priority(selectedId: String?): Int =
    when {
        id == selectedId -> ALWAYS_SHOWN + 1
        group == Group.Ash -> ALWAYS_SHOWN
        resolved -> 0
        group == Group.Conflict -> CONFLICT + severity.ordinal
        severity == Severity.Extreme -> ALWAYS_SHOWN
        else -> HAZARD + severity.ordinal
    }

/** The most severe point left gathers its free neighbours; two or more make a cluster at the middle of them. */
private fun clusters(points: List<Placed>, world: Double, radius: Double): List<PlacedCluster> {
    val grid = Grid<Placed>(world, radius)
    points.forEach(grid::add)
    val used = HashSet<Placed>()
    return points
        .sortedWith(compareByDescending<Placed> { it.point.severity }.thenBy { it.point.id })
        .mapNotNull { seed ->
            if (seed in used) return@mapNotNull null
            val members = grid.near(seed, radius).filter { it !in used }.sortedBy { it.point.id }.toList()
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

    fun near(center: Positioned, radius: Double): Sequence<T> {
        val columnsAround = (-1..1).map { (column(center.x) + it).mod(columns) }.distinct()
        return columnsAround
            .asSequence()
            .flatMap { column -> (-1..1).asSequence().map { key(column, row(center.y) + it) } }
            .flatMap { buckets[it].orEmpty() }
            .filter {
                val dx = shortestWay(center.x, it.x, world)
                val dy = it.y - center.y
                dx * dx + dy * dy <= radius * radius
            }
    }

    private fun column(x: Double) = floor(x / size).toInt().mod(columns)

    private fun row(y: Double) = floor(y / size).toInt()

    private fun key(column: Int, row: Int) = column.toLong() shl Int.SIZE_BITS or (row.toLong() and 0xFFFFFFFFL)
}

/** From [from] to [to] along a parallel, crossing ±180° when that is shorter. */
private fun shortestWay(from: Double, to: Double, world: Double): Double {
    val straight = to - from
    return if (abs(straight) <= world / 2) straight else straight - world * if (straight > 0) 1 else -1
}

private fun projectX(longitude: Double) = (longitude / 360 + 0.5).mod(1.0)

private fun projectY(latitude: Double): Double {
    val sine = sin(latitude.coerceIn(-MAX_LATITUDE, MAX_LATITUDE) * PI / 180)
    return 0.5 - ln((1 + sine) / (1 - sine)) / (4 * PI)
}

private fun longitudeOf(x: Double) = x * 360 - 180

private fun latitudeOf(y: Double) = 90 - 360 * atan(exp((y - 0.5) * 2 * PI)) / PI
