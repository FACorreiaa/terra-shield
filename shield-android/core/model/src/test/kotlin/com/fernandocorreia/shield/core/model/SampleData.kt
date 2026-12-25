package com.fernandocorreia.shield.core.model

import java.net.URI
import java.time.Instant
import java.util.UUID
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlin.time.toJavaDuration
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/** 2027-01-15T08:00:00Z, the time most of the ported tests run at. */
internal val NOW: Instant = Instant.ofEpochSecond(1_800_000_000)

internal operator fun Instant.plus(duration: Duration): Instant = plus(duration.toJavaDuration())

internal operator fun Instant.minus(duration: Duration): Instant = minus(duration.toJavaDuration())

/** The events of `SampleData.swift`. */
internal fun sampleEvents(now: Instant = NOW): List<HazardEvent> = worstSamples(now) + otherSamples(now)

private fun worstSamples(now: Instant) =
    listOf(
        HazardEvent(
            id = sampleId(1),
            source = "gdacs",
            type = HazardType.TropicalCyclone,
            kind = EventKind.Observed,
            severity = Severity.Extreme,
            sourceSeverity = "GDACS Red",
            title = "Tropical cyclone near Lesser Antilles",
            centroid = Coordinate(16.5, -62.0),
            countries = listOf(EventCountry("GP", EventCountry.Relation.Nearby, 140.0)),
            startedAt = now - 17.hours,
            observedAt = now - 6.minutes,
            updatedAt = now - 6.minutes,
            fetchedAt = now - 5.minutes,
            url = URI("https://www.gdacs.org/"),
            attrs =
                JsonObject(
                    mapOf(
                        "category" to JsonPrimitive(4),
                        "maxWindKmh" to JsonPrimitive(215),
                        "pressureHpa" to JsonPrimitive(944),
                    )
                ),
        ),
        HazardEvent(
            id = sampleId(2),
            source = "usgs",
            type = HazardType.Earthquake,
            kind = EventKind.Observed,
            severity = Severity.Severe,
            sourceSeverity = "M6.1 mww, PAGER yellow",
            title = "M6.1 earthquake off Coquimbo",
            centroid = Coordinate(-30.2, -71.6),
            countries = listOf(EventCountry("CL", EventCountry.Relation.Nearby, 38.0)),
            observedAt = now - 12.minutes,
            updatedAt = now - 5.minutes,
            fetchedAt = now - 4.minutes,
            url = URI("https://earthquake.usgs.gov/"),
            attrs =
                JsonObject(
                    mapOf(
                        "mag" to JsonPrimitive(6.1),
                        "magType" to JsonPrimitive("mww"),
                        "depthKm" to JsonPrimitive(33),
                        "pagerAlert" to JsonPrimitive("yellow"),
                        "tsunami" to JsonPrimitive(false),
                        "feltReports" to JsonPrimitive(412),
                        "reviewStatus" to JsonPrimitive("reviewed"),
                    )
                ),
        ),
        HazardEvent(
            id = sampleId(3),
            source = "meteoalarm",
            type = HazardType.Flood,
            kind = EventKind.Warning,
            severity = Severity.Severe,
            sourceSeverity = "Level 3 · Orange",
            title = "Flood warning, Emilia-Romagna",
            centroid = Coordinate(44.5, 11.3),
            countries = listOf(EventCountry("IT", EventCountry.Relation.Within)),
            startedAt = now + 4.hours,
            observedAt = now - 30.minutes,
            updatedAt = now - 30.minutes,
            fetchedAt = now - 2.minutes,
            url = URI("https://meteoalarm.org/"),
        ),
    )

private fun otherSamples(now: Instant) =
    listOf(
        HazardEvent(
            id = sampleId(4),
            source = "eonet",
            type = HazardType.Wildfire,
            kind = EventKind.Observed,
            severity = Severity.Moderate,
            sourceSeverity = "1,240 ha burned",
            severityProvisional = true,
            title = "Wildfire near Leiria",
            centroid = Coordinate(39.75, -8.8),
            countries = listOf(EventCountry("PT", EventCountry.Relation.Within)),
            observedAt = now - 60.minutes,
            updatedAt = now - 40.minutes,
            fetchedAt = now - 15.minutes,
            url = URI("https://eonet.gsfc.nasa.gov/"),
        ),
        HazardEvent(
            id = sampleId(5),
            source = "meteoalarm",
            type = HazardType.HeavyRain,
            kind = EventKind.Forecast,
            severity = Severity.Minor,
            sourceSeverity = "Level 1 · Yellow",
            title = "Heavy rain forecast, Minho",
            centroid = Coordinate(41.7, -8.5),
            countries = listOf(EventCountry("PT", EventCountry.Relation.Within)),
            startedAt = now + 5.hours,
            observedAt = now - 90.minutes,
            updatedAt = now - 90.minutes,
            fetchedAt = now - 2.minutes,
        ),
        HazardEvent(
            id = sampleId(6),
            source = "eonet",
            type = HazardType.Volcano,
            kind = EventKind.Observed,
            severity = Severity.Minor,
            sourceSeverity = "",
            severityProvisional = true,
            title = "Volcanic activity, Reykjanes",
            centroid = Coordinate(63.9, -22.4),
            countries = listOf(EventCountry("IS", EventCountry.Relation.Within)),
            observedAt = now - 180.minutes,
            updatedAt = now - 180.minutes,
            fetchedAt = now - 180.minutes,
        ),
        HazardEvent(
            id = sampleId(7),
            source = "meteoalarm",
            type = HazardType.Wind,
            kind = EventKind.Warning,
            status = EventStatus.Resolved,
            severity = Severity.Moderate,
            sourceSeverity = "Level 2 · Yellow",
            title = "Wind warning, Liguria",
            centroid = Coordinate(44.3, 8.9),
            countries = listOf(EventCountry("IT", EventCountry.Relation.Within)),
            startedAt = now - 9.hours,
            observedAt = now - 50.minutes,
            updatedAt = now - 50.minutes,
            endedAt = now - 50.minutes,
            fetchedAt = now - 2.minutes,
        ),
    )

private fun sampleId(n: Int) = UUID.fromString("00000000-0000-4000-8000-%012d".format(n))
