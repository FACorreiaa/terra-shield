package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.model.ClusterDto
import com.fernandocorreia.shield.core.api.model.EventCountryDto
import com.fernandocorreia.shield.core.api.model.EventDto
import com.fernandocorreia.shield.core.api.model.EventKindDto
import com.fernandocorreia.shield.core.api.model.EventListDto
import com.fernandocorreia.shield.core.api.model.EventStatusDto
import com.fernandocorreia.shield.core.api.model.SeverityDto
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventCountry
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.fromWire

// What the API sends, in our own types. A record we can't read is left out, so it never costs the person the others.

internal fun EventListDto.toSnapshot(log: (String) -> Unit): MapSnapshot =
    MapSnapshot(
        events = events.mapNotNull { it.toEvent(log) },
        clusters = clusters.mapNotNull { it.toCluster().orLeftOut(log) { "cluster of ${it.count}" } },
        truncated = truncated,
        generatedAt = generatedAt,
    )

/** Null when the id can't be read: nothing could then select, change or remove this event. */
internal fun EventDto.toEvent(log: (String) -> Unit): HazardEvent? {
    return HazardEvent(
        id = uuid(id).orLeftOut(log) { "event $id" } ?: return null,
        source = source,
        type = HazardType.fromWire(type),
        kind = kind.toKind(),
        status = status.toStatus(),
        severity = severity.toSeverity(),
        sourceSeverity = sourceSeverity,
        severityProvisional = severityProvisional ?: false,
        title = title,
        summary = summary,
        centroid = Coordinate(centroid.latitude, centroid.longitude),
        countries = countries.mapNotNull { it.toCountry().orLeftOut(log) { "country ${it.iso2}" } },
        startedAt = startedAt,
        observedAt = observedAt,
        updatedAt = updatedAt,
        endedAt = endedAt,
        fetchedAt = fetchedAt,
        url = url?.let(::address),
        attrs = attrs,
    )
}

private fun ClusterDto.toCluster(): EventCluster? {
    val box = box(bbox) ?: return null
    return EventCluster(
        centroid = Coordinate(centroid.latitude, centroid.longitude),
        count = count,
        maxSeverity = maxSeverity.toSeverity(),
        types = types.entries.groupingBy { HazardType.fromWire(it.key) }.fold(0) { sum, (_, count) -> sum + count },
        // An unknown level has no colour, and any other would be a guess. The marker still shows maxSeverity.
        severities = Severity.entries.mapNotNull { level -> severities[level.wire]?.let { level to it } }.toMap(),
        box = box,
    )
}

/** `[west, south, east, north]`, the order of [GeoBox]. */
private fun box(corners: List<Double>): GeoBox? =
    if (corners.size == BOX_NUMBERS) GeoBox(corners[0], corners[1], corners[2], corners.last()) else null

private const val BOX_NUMBERS = 4

/** Null for a relation this build doesn't know: "in" would be a guess. */
private fun EventCountryDto.toCountry(): EventCountry? {
    val relation =
        when (relation) {
            EventCountryDto.Relation.WITHIN -> EventCountry.Relation.Within
            EventCountryDto.Relation.NEARBY -> EventCountry.Relation.Nearby
            EventCountryDto.Relation.UNKNOWN -> return null
        }
    return EventCountry(iso2 = iso2, relation = relation, distanceKm = distanceKm)
}

internal fun EventStatusDto.toStatus() =
    if (this == EventStatusDto.RESOLVED) EventStatus.Resolved else EventStatus.Active

internal fun EventKindDto.toKind() = EventKind.entries.find { it.wire == value } ?: EventKind.Observed

private fun SeverityDto.toSeverity() = Severity.entries.find { it.wire == value } ?: Severity.Minor
