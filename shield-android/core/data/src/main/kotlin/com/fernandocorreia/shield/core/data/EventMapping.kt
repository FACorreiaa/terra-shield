package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.model.ClusterDto
import com.fernandocorreia.shield.core.api.model.EventCountryDto
import com.fernandocorreia.shield.core.api.model.EventDto
import com.fernandocorreia.shield.core.api.model.EventKindDto
import com.fernandocorreia.shield.core.api.model.EventListDto
import com.fernandocorreia.shield.core.api.model.EventStatusDto
import com.fernandocorreia.shield.core.api.model.ListSources200ResponseDto
import com.fernandocorreia.shield.core.api.model.SeverityDto
import com.fernandocorreia.shield.core.api.model.SourceDto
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
import com.fernandocorreia.shield.core.model.Source
import com.fernandocorreia.shield.core.model.fromWire
import java.net.URI
import java.net.URISyntaxException
import java.util.UUID

// What the API sends, in our own types. A record we can't read is left out, so it never costs the person the others.

internal fun EventListDto.toSnapshot(): MapSnapshot =
    MapSnapshot(
        events = events.mapNotNull { it.toEvent() },
        clusters = clusters.mapNotNull { it.toCluster() },
        truncated = truncated,
        generatedAt = generatedAt,
    )

/** Null when the id can't be read: nothing could then select, change or remove this event. */
internal fun EventDto.toEvent(): HazardEvent? {
    return HazardEvent(
        id = uuid(id) ?: return null,
        source = source,
        type = HazardType.fromWire(type),
        kind = kind.toKind(),
        status = if (status == EventStatusDto.RESOLVED) EventStatus.Resolved else EventStatus.Active,
        severity = severity.toSeverity(),
        sourceSeverity = sourceSeverity,
        severityProvisional = severityProvisional ?: false,
        title = title,
        summary = summary,
        centroid = Coordinate(centroid.latitude, centroid.longitude),
        countries = countries.map { it.toCountry() },
        startedAt = startedAt,
        observedAt = observedAt,
        updatedAt = updatedAt,
        endedAt = endedAt,
        fetchedAt = fetchedAt,
        url = url?.let(::address),
        attrs = attrs,
    )
}

internal fun ListSources200ResponseDto.toSources(): List<Source> = sources.mapNotNull { it.toSource() }

private fun SourceDto.toSource(): Source? {
    return Source(
        id = id,
        name = name,
        url = address(url) ?: return null,
        license = license,
        attribution = attribution,
        pollIntervalSeconds = pollIntervalSeconds,
        enabled = enabled,
        lastSuccessAt = lastSuccessAt,
        lastErrorAt = lastErrorAt,
        stale = stale,
        coverage = coverage,
        termsUrl = termsUrl?.let(::address),
        cadence = cadence,
        onDemand = onDemand ?: false,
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

private fun EventCountryDto.toCountry() =
    EventCountry(
        iso2 = iso2,
        relation =
            if (relation == EventCountryDto.Relation.NEARBY) EventCountry.Relation.Nearby
            else EventCountry.Relation.Within,
        distanceKm = distanceKm,
    )

private fun EventKindDto.toKind() = EventKind.entries.find { it.wire == value } ?: EventKind.Observed

private fun SeverityDto.toSeverity() = Severity.entries.find { it.wire == value } ?: Severity.Minor

internal fun uuid(text: String): UUID? =
    try {
        UUID.fromString(text)
    } catch (_: IllegalArgumentException) {
        null
    }

private fun address(text: String): URI? =
    try {
        URI(text)
    } catch (_: URISyntaxException) {
        null
    }
