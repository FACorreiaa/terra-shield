package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.util.Locale
import kotlin.math.floor

private const val HALF_TURN = 180.0
private const val FULL_TURN = 360.0

/** A box in degrees. When [minLongitude] is above [maxLongitude] it crosses ±180°, as in the API's `bbox`. */
public data class GeoBox(
    val minLongitude: Double,
    val minLatitude: Double,
    val maxLongitude: Double,
    val maxLatitude: Double,
) {
    public val crossesAntimeridian: Boolean
        get() = minLongitude > maxLongitude

    public val longitudeSpan: Double
        get() = maxLongitude - minLongitude + if (crossesAntimeridian) FULL_TURN else 0.0

    /** `minLon,minLat,maxLon,maxLat` with four decimals (about 11 m): the API's `bbox`. */
    public val parameter: String
        get() =
            listOf(minLongitude, minLatitude, maxLongitude, maxLatitude).joinToString(",") {
                String.format(Locale.ROOT, "%.4f", it)
            }

    public operator fun contains(coordinate: Coordinate): Boolean {
        val longitude = coordinate.longitude
        return coordinate.latitude in minLatitude..maxLatitude &&
            if (crossesAntimeridian) longitude >= minLongitude || longitude <= maxLongitude
            else longitude in minLongitude..maxLongitude
    }

    public companion object {
        /** Web Mercator stops here; past it a box would ask for latitudes no map can show. */
        public const val MERCATOR_LATITUDE_LIMIT: Double = 85.05112878

        public val World: GeoBox = GeoBox(-HALF_TURN, -MERCATOR_LATITUDE_LIMIT, HALF_TURN, MERCATOR_LATITUDE_LIMIT)
    }
}

/** What the map shows, as the API understands it. [zoom] counts 256 px tiles; MapLibre's counts 512 px ones. */
public data class MapViewport(val box: GeoBox, val zoom: Int) {
    public companion object {
        private const val MAX_ZOOM = 22

        /** Below this zoom the server clusters events and adds up heat detections (ADR 9). */
        public const val DETAIL_ZOOM: Int = 6

        public val World: MapViewport = MapViewport(GeoBox.World, zoom = 1)

        /** The visible region: latitude is clamped, longitude wraps, and 360° or more is the whole world. */
        public fun of(
            center: Coordinate,
            latitudeSpan: Double,
            longitudeSpan: Double,
            mapLibreZoom: Double,
        ): MapViewport {
            val wholeWorld = longitudeSpan >= FULL_TURN
            val box =
                GeoBox(
                    minLongitude = if (wholeWorld) -HALF_TURN else wrap(center.longitude - longitudeSpan / 2),
                    minLatitude = (center.latitude - latitudeSpan / 2).coerceAtLeast(-GeoBox.MERCATOR_LATITUDE_LIMIT),
                    maxLongitude = if (wholeWorld) HALF_TURN else wrap(center.longitude + longitudeSpan / 2),
                    maxLatitude = (center.latitude + latitudeSpan / 2).coerceAtMost(GeoBox.MERCATOR_LATITUDE_LIMIT),
                )
            return MapViewport(box, (floor(mapLibreZoom).toInt() + 1).coerceIn(0, MAX_ZOOM))
        }

        private fun wrap(longitude: Double): Double {
            val turned = longitude % FULL_TURN
            return when {
                turned > HALF_TURN -> turned - FULL_TURN
                turned < -HALF_TURN -> turned + FULL_TURN
                else -> turned
            }
        }
    }
}

/** Events too close to draw apart at the zoom asked for, merged by the server (ADR 9). */
public data class EventCluster(
    /** The mean of its members' places. */
    val centroid: Coordinate,
    val count: Int,
    val maxSeverity: Severity,
    val types: Map<HazardType, Int>,
    /** Empty when the server sent no split; the marker then shows [maxSeverity] only, never a guess. */
    val severities: Map<Severity, Int> = emptyMap(),
    val box: GeoBox,
) {
    /** Stable while the cluster stays the same. */
    public val id: String
        get() = "${centroid.latitude},${centroid.longitude},$count"

    /** For the ring around the marker (DESIGN.md §9), most severe first. */
    public val severityShares: List<SeverityShare>
        get() {
            val total = severities.values.sum()
            if (total <= 0) return emptyList()
            return severities.entries
                .sortedByDescending { it.key }
                .map { (severity, count) -> SeverityShare(severity, count.toDouble() / total) }
        }

    /**
     * Whether an event at [coordinate] is one of this cluster's. The server merges the events that share a cell of its
     * grid at the [zoom] it was asked for, and the mean of a cell's members lies in that cell.
     */
    public fun contains(coordinate: Coordinate, zoom: Int): Boolean =
        ServerGrid.cell(coordinate, zoom) == ServerGrid.cell(centroid, zoom)
}

public data class SeverityShare(val severity: Severity, val share: Double)

/** One answer for a viewport: single events, and clusters. */
public data class MapSnapshot(
    val events: List<HazardEvent>,
    val clusters: List<EventCluster>,
    /** More events matched than the server sent. */
    val truncated: Boolean,
    val generatedAt: Instant,
) {
    /** The events, and every event inside a cluster. */
    public val totalCount: Int
        get() = events.size + clusters.sumOf { it.count }
}
