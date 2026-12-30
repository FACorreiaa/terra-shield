package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventGeometry
import org.maplibre.geojson.Feature
import org.maplibre.geojson.MultiPolygon

private object Fixtures

/** Hurricane Dora's cone, which crosses the date line. The answer happens to read as a GeoJSON feature. */
internal fun doraCone(): EventGeometry.Polygons {
    val file = checkNotNull(Fixtures::class.java.classLoader?.getResource("event-detail-dora.json"))
    val cone = Feature.fromJson(file.readText()).geometry() as MultiPolygon
    return EventGeometry.Polygons(
        cone.coordinates().map { rings -> rings.map { ring -> ring.map { Coordinate(it.latitude(), it.longitude()) } } }
    )
}

/** Where the same report expects her. */
internal val DORA_TRACK: List<Coordinate> =
    listOf(
        Coordinate(12.1, -169.8),
        Coordinate(12.6, -172.4),
        Coordinate(13.7, -175.8),
        Coordinate(14.9, -178.8),
        Coordinate(16.1, 178.2),
        Coordinate(16.9, 175.5),
        Coordinate(17.4, 173.1),
        Coordinate(18.3, 168.3),
        Coordinate(20.0, 164.0),
    )
