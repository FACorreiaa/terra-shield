package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.Severity
import org.maplibre.geojson.Feature
import org.maplibre.geojson.FeatureCollection
import org.maplibre.geojson.Geometry
import org.maplibre.geojson.LineString
import org.maplibre.geojson.MultiPoint
import org.maplibre.geojson.Point
import org.maplibre.geojson.Polygon

/** What the selected event covers, and where a cyclone's [track] leads. [muted] once it is over or its source silent. */
public data class EventShape(
    val geometry: EventGeometry,
    val kind: EventKind,
    val severity: Severity,
    val muted: Boolean,
    val track: List<Coordinate> = emptyList(),
)

/** What a feature of the shape is. The layers pick theirs by it. */
internal enum class ShapePart {
    Area,
    Track,
    TrackPoints,
}

internal const val SHAPE_PART = "part"

/** One shape even across ±180°, where its longitudes go on past 180. A point is the marker, so it gives nothing. */
internal fun EventShape.features(): FeatureCollection {
    val areas =
        when (val geometry = geometry) {
            is EventGeometry.Point -> emptyList()
            is EventGeometry.Lines -> geometry.lines.map { LineString.fromLngLats(EventGeometry.unwrapped(it).points()) }
            is EventGeometry.Polygons -> geometry.polygons.filter { it.isNotEmpty() }.map(::polygon)
        }
    val features = areas.map { it.part(ShapePart.Area) }.toMutableList()
    if (track.size > 1) {
        val points = EventGeometry.unwrapped(track, near = geometry.firstLongitude()).points()
        features += LineString.fromLngLats(points).part(ShapePart.Track)
        features += MultiPoint.fromLngLats(points).part(ShapePart.TrackPoints)
    }
    return FeatureCollection.fromFeatures(features)
}

private fun polygon(rings: List<List<Coordinate>>): Polygon {
    val outer = EventGeometry.unwrapped(rings.first())
    val holes = rings.drop(1).map { EventGeometry.unwrapped(it, near = outer.firstOrNull()?.longitude) }
    return Polygon.fromLngLats((listOf(outer) + holes).map { it.points() })
}

private fun EventGeometry.firstLongitude(): Double? =
    when (this) {
        is EventGeometry.Point -> coordinate
        is EventGeometry.Lines -> lines.firstOrNull()?.firstOrNull()
        is EventGeometry.Polygons -> polygons.firstOrNull()?.firstOrNull()?.firstOrNull()
    }?.longitude

private fun List<Coordinate>.points() = map { Point.fromLngLat(it.longitude, it.latitude) }

private fun Geometry.part(part: ShapePart) =
    Feature.fromGeometry(this).apply { addStringProperty(SHAPE_PART, part.name) }
