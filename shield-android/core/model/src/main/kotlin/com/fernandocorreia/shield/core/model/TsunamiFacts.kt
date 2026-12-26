package com.fernandocorreia.shield.core.model

import java.util.Locale
import kotlinx.serialization.json.JsonObject

// What NOAA's tsunami warning centres send (#25).

/** One height band of a threat forecast, the highest first. */
private class TsunamiBand(val band: String, val places: List<String>)

private val HazardEvent.tsunamiBands: List<TsunamiBand>
    get() =
        attrs.objects("forecast").mapNotNull { band ->
            band.string("band")?.let { TsunamiBand(it, band.strings("places")) }
        }

/** A threat forecast is advice to governments, never a warning to the public. */
internal val HazardEvent.guidanceNote: String
    get() {
        val guidance = "Guidance for national authorities, not a warning."
        val waiting = severityProvisional && tsunamiBands.firstOrNull()?.band == "hazardous waves possible"
        return if (waiting) "$guidance Rated ${severity.label.lowercase(Locale.ROOT)} until wave heights are forecast."
        else guidance
    }

/** Said when the marker is not where the danger is: a forecast sits on the earthquake. */
public val HazardEvent.locationNote: String?
    get() =
        "Shown at the earthquake’s epicentre. The waves reach the places listed below."
            .takeIf {
                type == HazardType.Tsunami && attrs.string("geometry") == "epicenter"
            }

/** The US weather service's sea areas: coastal waters, the Great Lakes and the St Lawrence. */
private val seaZones = setOf("AM", "AN", "GM", "LC", "LE", "LH", "LM", "LO", "LS", "PH", "PK", "PM", "PS", "PZ", "SL")
private const val ZONE_PREFIX = 2

internal fun HazardEvent.tsunamiFigures(): List<KeyFigure> {
    val bands = tsunamiBands
    return listOfNotNull(bands.firstOrNull()?.let { KeyFigure("Highest waves", it.band, isLead = true) }) +
        bands.filter { it.places.isNotEmpty() }.map { KeyFigure(it.band, it.places.joinToString(", ")) } +
        listOfNotNull(
            attrs.joined("unmatchedPlaces", ", ")?.let { KeyFigure("Also listed", it) },
            // A US stretch of coast holds commas of its own: "Chignik Bay, Alaska to Samalga Pass, Alaska".
            attrs.joined("areas", "; ")?.let { KeyFigure("Coasts", it) },
            missingZones(),
            attrs.number("magnitude")?.let {
                val magnitude = listOfNotNull("M${Figures.magnitude(it)}", attrs.string("magnitudeType"))
                KeyFigure("Earthquake", magnitude.joinToString(" "))
            },
            attrs.string("center")?.let { KeyFigure("Issued by", centers[it] ?: it) },
            attrs.number("bulletin")?.let { KeyFigure("Bulletin", "No. ${it.toInt()}") },
        )
}

private val centers = mapOf("PTWC" to "Pacific Tsunami Warning Center", "NTWC" to "National Tsunami Warning Center")

private fun JsonObject.joined(key: String, separator: String) = strings(key).joinToString(separator).ifEmpty { null }

/** Sea zones are never drawn, so only land zones count as missing. */
private fun HazardEvent.missingZones(): KeyFigure? {
    val zones = attrs.strings("zonesUnresolved").filterNot { it.take(ZONE_PREFIX) in seaZones }
    val noun = if (zones.size == 1) "zone" else "zones"
    return if (zones.isEmpty()) null
    else KeyFigure("Not on the map", "${zones.size} $noun without a shape (${zones.joinToString(", ")})")
}
