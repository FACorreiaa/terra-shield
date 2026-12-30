package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.Severity
import java.time.Instant
import java.util.UUID

internal fun id(number: Int): UUID = UUID(0, number.toLong())

internal fun marker(
    number: Int,
    latitude: Double,
    longitude: Double,
    severity: Severity = Severity.Moderate,
    type: HazardType = HazardType.Earthquake,
    resolved: Boolean = false,
    stale: Boolean = false,
): EventMarker {
    val time = Instant.parse("2026-12-30T12:00:00Z")
    val event =
        HazardEvent(
            id = id(number),
            source = "test",
            type = type,
            kind = EventKind.Observed,
            status = if (resolved) EventStatus.Resolved else EventStatus.Active,
            severity = severity,
            sourceSeverity = null,
            title = "Event $number",
            centroid = Coordinate(latitude, longitude),
            observedAt = time,
            updatedAt = time,
            fetchedAt = time,
        )
    return EventMarker(event, stale, "event $number")
}

internal fun serverCluster(
    count: Int,
    latitude: Double,
    longitude: Double,
    severities: Map<Severity, Int> = emptyMap(),
): EventCluster =
    EventCluster(
        centroid = Coordinate(latitude, longitude),
        count = count,
        maxSeverity = severities.keys.maxOrNull() ?: Severity.Minor,
        types = emptyMap(),
        severities = severities,
        box = GeoBox(longitude - 1, latitude - 1, longitude + 1, latitude + 1),
    )

internal val LABELS = ClusterLabel { count, highest -> "$count events, $highest" }
