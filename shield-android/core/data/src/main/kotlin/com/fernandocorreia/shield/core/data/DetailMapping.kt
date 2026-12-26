package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.model.EventDetailDto
import com.fernandocorreia.shield.core.api.model.EventDto
import com.fernandocorreia.shield.core.api.model.GeometryDto
import com.fernandocorreia.shield.core.api.model.RelatedEventDto
import com.fernandocorreia.shield.core.api.model.RevisionDto
import com.fernandocorreia.shield.core.model.Change
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventRevision
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.RelatedEvent
import com.fernandocorreia.shield.core.model.fromWire
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.doubleOrNull

/** Null when the event itself can't be read. A shape that can't is a point at the centre, where the marker is. */
internal fun EventDetailDto.toDetail(log: (String) -> Unit): EventDetail? {
    val event = toEventDto().toEvent(log) ?: return null
    return EventDetail(
        event = event,
        geometry = geometry.toGeometry() ?: EventGeometry.Point(event.centroid),
        source = sourceInfo.toSource(log),
        revisions = revisions.mapNotNull { it.toRevision().orLeftOut(log) { "revision ${it.at}" } },
        related = related.mapNotNull { it.toRelated().orLeftOut(log) { "related event ${it.id}" } },
    )
}

/** The same fields as in a list: the generator doesn't say that one extends the other. */
private fun EventDetailDto.toEventDto() =
    EventDto(
        id = id,
        source = source,
        type = type,
        kind = kind,
        status = status,
        severity = severity,
        title = title,
        centroid = centroid,
        countries = countries,
        observedAt = observedAt,
        updatedAt = updatedAt,
        fetchedAt = fetchedAt,
        attrs = attrs,
        sourceSeverity = sourceSeverity,
        severityProvisional = severityProvisional,
        summary = summary,
        startedAt = startedAt,
        endedAt = endedAt,
        url = url,
    )

/** Null when nothing in it is a change this build knows. */
private fun RevisionDto.toRevision(): EventRevision? =
    Change.parse(changes).takeIf { it.isNotEmpty() }?.let { EventRevision(at, it) }

private fun RelatedEventDto.toRelated(): RelatedEvent? =
    uuid(id)?.let {
        RelatedEvent(
            id = it,
            source = source,
            type = HazardType.fromWire(type),
            kind = kind.toKind(),
            status = status.toStatus(),
            title = title,
        )
    }

/** Null when the numbers don't have the shape that the type promises: never a half-drawn one. */
private fun GeometryDto.toGeometry(): EventGeometry? =
    when (type) {
        GeometryDto.Type.POINT -> position(coordinates)?.let(EventGeometry::Point)
        GeometryDto.Type.LINE_STRING -> line(coordinates)?.let { EventGeometry.Lines(listOf(it)) }
        GeometryDto.Type.MULTI_LINE_STRING -> all(coordinates, ::line)?.let(EventGeometry::Lines)
        GeometryDto.Type.POLYGON -> all(coordinates, ::line)?.let { EventGeometry.Polygons(listOf(it)) }
        GeometryDto.Type.MULTI_POLYGON ->
            all(coordinates) { polygon -> all(polygon, ::line) }?.let(EventGeometry::Polygons)
        // A set of points has no area: the marker stands for it.
        GeometryDto.Type.MULTI_POINT,
        GeometryDto.Type.UNKNOWN -> null
    }

/** `[longitude, latitude]`, and perhaps a height. */
private fun position(json: JsonElement?): Coordinate? {
    val numbers = json as? JsonArray
    val longitude = numbers?.getOrNull(0)?.number()
    val latitude = numbers?.getOrNull(1)?.number()
    return if (longitude == null || latitude == null) null else Coordinate(latitude, longitude)
}

private fun JsonElement.number(): Double? = (this as? JsonPrimitive)?.takeUnless { it.isString }?.doubleOrNull

/** At least two positions. */
private fun line(json: JsonElement?): List<Coordinate>? = all(json, ::position)?.takeIf { it.size > 1 }

/** Every one of them, or none. */
private fun <T : Any> all(json: JsonElement?, read: (JsonElement) -> T?): List<T>? =
    (json as? JsonArray)
        ?.takeIf { it.isNotEmpty() }
        ?.let { items ->
            items.mapNotNull(read).takeIf { it.size == items.size }
        }
