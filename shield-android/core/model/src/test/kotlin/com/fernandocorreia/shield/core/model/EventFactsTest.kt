package com.fernandocorreia.shield.core.model

import java.time.Instant
import kotlin.time.Duration.Companion.hours
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class EventFactsTest {
    private fun HazardEvent.figures() = keyFigures.map { it.label to it.value }

    @Test
    fun `wind speed names the deciding number`() {
        val event =
            detailEvent(
                attrs =
                    """{"severityBasis": "wind", "severityValue": 240.7392, "severityUnit": "km/h",
                        "alertLevel": "Green"}"""
            )
        assertEquals("Rated by wind speed · 241 km/h", event.severityRating)
        assertEquals("GDACS’s own alert is Green.", event.severityNote)
    }

    @Test
    fun `burned area names the deciding number`() {
        val event =
            detailEvent(
                type = HazardType.Wildfire,
                attrs =
                    """{"severityBasis": "area", "severityValue": 48484, "severityUnit": "ha",
                        "alertLevel": "Green"}""",
            )
        assertEquals("Rated by burned area · 48,484 ha", event.severityRating)
        assertEquals("GDACS’s own alert is Green.", event.severityNote)
        assertEquals("Rated by burned area", event.with("severityUnit" to JsonPrimitive("")).severityRating)
    }

    @Test
    fun `the alert deciding needs no label`() {
        val event = detailEvent(attrs = """{"severityBasis": "alert", "alertLevel": "Orange"}""")
        assertNull(event.severityRating)
        assertNull(event.severityNote)
    }

    @Test
    fun `a prescribed burn wins over the provisional words`() {
        val event =
            detailEvent(
                type = HazardType.Wildfire,
                severity = Severity.Minor,
                provisional = true,
                attrs = """{"prescribed": true, "magnitudeValue": 1401.8, "magnitudeUnit": "acres"}""",
            )
        assertEquals("Prescribed burn", event.severityRating)
        assertEquals("A planned, controlled fire, shown as minor whatever its size.", event.severityNote)
        assertFalse(event.showsProvisional)
    }

    @Test
    fun `provisional words follow the design`() {
        val fire =
            detailEvent(
                type = HazardType.Wildfire,
                provisional = true,
                attrs = """{"magnitudeValue": 2378.77, "magnitudeUnit": "acres"}""",
            )
        assertNull(fire.severityRating)
        assertTrue(fire.showsProvisional)
        assertEquals("Estimated from burned area; the source publishes no severity.", fire.severityNote)
        assertEquals(
            "The source publishes no scale; shown as minor until an official source rates it.",
            detailEvent(type = HazardType.Volcano, provisional = true).severityNote,
        )
    }

    @Test
    fun `an earthquake leads with its magnitude`() {
        val event =
            detailEvent(
                type = HazardType.Earthquake,
                attrs =
                    """{"mag": 6.1, "magType": "mww", "depthKm": 10, "pagerAlert": "green", "tsunami": true,
                        "reviewStatus": "reviewed"}""",
            )
        assertEquals(
            listOf(
                "Magnitude" to "6.1 mww",
                "Depth" to "10 km",
                "PAGER" to "Green",
                "Tsunami" to "Possible (USGS flag)",
                "Review" to "Reviewed",
            ),
            event.figures(),
        )
        assertEquals(listOf("Magnitude"), event.keyFigures.filter { it.isLead }.map { it.label })
    }

    @Test
    fun `a cyclone shows its wind in the source's unit`() {
        val event =
            detailEvent(
                attrs =
                    """{"severityValue": 83.3328, "severityUnit": "km/h", "vulnerability": "High",
                        "populationText": "28 million in Tropical Storm"}"""
            )
        assertEquals(
            listOf(
                "Max wind" to "83 km/h",
                "Population" to "28 million in Tropical Storm",
                "Vulnerability" to "High",
            ),
            event.figures(),
        )
    }

    @Test
    fun `wildfires show their burned area`() {
        fun fire(attrs: String) = detailEvent(type = HazardType.Wildfire, attrs = attrs).keyFigures
        assertEquals("2,379 acres", fire("""{"magnitudeValue": 2378.77, "magnitudeUnit": "acres"}""").single().value)
        assertEquals("5,000 ha", fire("""{"magnitudeValue": 5000, "magnitudeUnit": "hectare"}""").single().value)
        assertEquals(
            listOf(KeyFigure("Burned area", "48,484 ha", isLead = true)),
            fire("""{"severityValue": 48484, "severityUnit": "ha"}"""),
        )
    }

    @Test
    fun `a value without a known meaning is not shown`() {
        val flood = detailEvent(type = HazardType.Flood, attrs = """{"severityValue": 0, "severityUnit": ""}""")
        assertEquals(emptyList<KeyFigure>(), flood.keyFigures)
        assertEquals(emptyList<KeyFigure>(), detailEvent(attrs = """{"severityValue": 120}""").keyFigures)
    }

    @Test
    fun `warnings show the CAP axes apart`() {
        val event =
            detailEvent(
                type = HazardType.Wind,
                kind = EventKind.Warning,
                attrs =
                    """{"urgency": "Immediate", "certainty": "Likely", "sender": "Deutscher Wetterdienst",
                        "areas": ["Kreis Harz", "Goslar"]}""",
            )
        assertEquals(listOf("Urgency", "Certainty", "Issued by", "Areas"), event.keyFigures.map { it.label })
        assertEquals("Kreis Harz, Goslar", event.keyFigures.last().value)
    }

    @Test
    fun `warnings end when they expire`() {
        val event =
            detailEvent(kind = EventKind.Warning, attrs = """{"expiresAt": "2026-11-16T18:00:00Z"}""")
                .copy(startedAt = DETAIL_NOW - 1.hours)
        val times = event.detailTimes(DETAIL_NOW)
        assertEquals(listOf("Started", "Observed", "Updated", "Expires"), times.map { it.label })
        assertEquals(Instant.ofEpochSecond(1_794_852_000), times.last().date)
        val ended = detailEvent().copy(endedAt = DETAIL_NOW).detailTimes(DETAIL_NOW)
        assertEquals(listOf("Observed", "Updated", "Ended"), ended.map { it.label })
    }

    @Test
    fun `a time equal to the one before it is said once`() {
        val times = detailEvent().copy(startedAt = DETAIL_NOW).detailTimes(DETAIL_NOW)
        assertEquals(listOf("Started", "Updated"), times.map { it.label })
    }

    @Test
    fun `a warning that has not begun starts`() {
        val event = detailEvent(kind = EventKind.Warning).copy(startedAt = DETAIL_NOW + 7.hours)
        assertEquals("Starts", event.detailTimes(DETAIL_NOW).first().label)
        assertEquals("Started", event.detailTimes(DETAIL_NOW + 8.hours).first().label)
    }

    @Test
    fun `a country is named in English, and an unknown code stays as it is`() {
        assertEquals("Chile", countryName("CL"))
        assertEquals("not a code", countryName("not a code"))
    }

    @Test
    fun `an arrival's line uses the magnitude, or else the lead figure`() {
        val quake =
            detailEvent(type = HazardType.Earthquake, attrs = """{"mag": 6.1, "magType": "mww"}""")
                .copy(countries = listOf(EventCountry("CL", EventCountry.Relation.Nearby)))
        assertEquals("New · Severe earthquake · M6.1 · Chile", quake.arrivalLine)
        val fire =
            detailEvent(
                type = HazardType.Wildfire,
                severity = Severity.Extreme,
                attrs = """{"magnitudeValue": 48484, "magnitudeUnit": "hectares"}""",
            )
        assertEquals("New · Extreme wildfire · 48,484 ha", fire.arrivalLine)
    }
}

class TsunamiFactsTest {
    private fun forecast(band: String = "1–3 m", provisional: Boolean = false) =
        detailEvent(
            source = "tsunami",
            type = HazardType.Tsunami,
            kind = EventKind.Forecast,
            provisional = provisional,
            attrs =
                """{"center": "PTWC", "bulletin": 3, "geometry": "epicenter", "magnitude": 8.8,
                    "magnitudeType": "Mww", "guidance": true,
                    "forecast": [
                      {"band": "$band", "severity": "severe", "places": ["Japan", "Russia"]},
                      {"band": "0.3–1 m", "severity": "moderate", "places": ["Hawaii"]}],
                    "unmatchedPlaces": ["Wake Island"]}""",
        )

    private val warning =
        detailEvent(
            source = "tsunami",
            type = HazardType.Tsunami,
            kind = EventKind.Warning,
            severity = Severity.Extreme,
            attrs =
                """{"center": "NTWC", "bulletin": 2, "geometry": "zones", "magnitude": 8.8,
                    "areas": ["Chignik Bay, Alaska to Samalga Pass, Alaska", "Samalga Pass, Alaska to Attu, Alaska"],
                    "zonesUnresolved": ["PZZ530", "BCZ921"]}""",
        )

    @Test
    fun `a forecast is guidance, not a warning`() {
        assertEquals("Guidance for national authorities, not a warning.", forecast().severityNote)
        assertNull(warning.severityNote)
    }

    @Test
    fun `hazardous waves before heights say the level is provisional`() =
        assertEquals(
            "Guidance for national authorities, not a warning. Rated severe until wave heights are forecast.",
            forecast(band = "hazardous waves possible", provisional = true).severityNote,
        )

    @Test
    fun `a forecast leads with its highest band, then each band's places`() {
        assertEquals(
            listOf(
                KeyFigure("Highest waves", "1–3 m", isLead = true),
                KeyFigure("1–3 m", "Japan, Russia"),
                KeyFigure("0.3–1 m", "Hawaii"),
                KeyFigure("Also listed", "Wake Island"),
                KeyFigure("Earthquake", "M8.8 Mww"),
                KeyFigure("Issued by", "Pacific Tsunami Warning Center"),
                KeyFigure("Bulletin", "No. 3"),
            ),
            forecast().keyFigures,
        )
    }

    @Test
    fun `a US warning lists its coasts and what the map cannot draw`() {
        assertEquals(
            listOf(
                // Descriptions hold commas of their own, so semicolons set them apart.
                KeyFigure(
                    "Coasts",
                    "Chignik Bay, Alaska to Samalga Pass, Alaska; Samalga Pass, Alaska to Attu, Alaska",
                ),
                // Marine zones (PZZ…) are never drawn, so they aren't counted as missing.
                KeyFigure("Not on the map", "1 zone without a shape (BCZ921)"),
                KeyFigure("Earthquake", "M8.8"),
                KeyFigure("Issued by", "National Tsunami Warning Center"),
                KeyFigure("Bulletin", "No. 2"),
            ),
            warning.keyFigures,
        )
    }

    @Test
    fun `only marine zones leave nothing to say`() {
        val zones = buildJsonArray { listOf("PZZ530", "AMZ650", "GMZ032").forEach { add(JsonPrimitive(it)) } }
        assertFalse(warning.with("zonesUnresolved" to zones).keyFigures.any { it.label == "Not on the map" })
    }

    /** PTWC gives a forecast no expiry: the one it carries is our own 12 h limit. */
    @Test
    fun `a forecast's expiry is our safety net, not the centre's`() {
        val expires = "expiresAt" to JsonPrimitive("2026-11-16T18:00:00Z")
        assertEquals("Shown until", forecast().with(expires).detailTimes(DETAIL_NOW).last().label)
        assertEquals("Expires", warning.with(expires).detailTimes(DETAIL_NOW).last().label)
    }

    @Test
    fun `an epicentre marker says where the waves are not`() {
        assertEquals(
            "Shown at the earthquake’s epicentre. The waves reach the places listed below.",
            forecast().locationNote,
        )
        assertNull(warning.locationNote)
    }
}
