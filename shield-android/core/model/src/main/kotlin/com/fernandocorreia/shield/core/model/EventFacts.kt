package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.util.Locale

// What an event's detail says beyond its badge (DESIGN.md §10.3): why it has its severity, its figures and its times.
// All of it is what the source sent. Nothing is worked out that the source didn't say, such as a cyclone's category.

/** What decided a severity that GDACS's own alert did not (docs/severity.md). */
private enum class SeverityBasis(val wire: String, val label: String) {
    Wind("wind", "Rated by wind speed"),
    Area("area", "Rated by burned area"),
}

private val HazardEvent.severityBasis: SeverityBasis?
    get() = attrs.string("severityBasis")?.let { wire -> SeverityBasis.entries.find { it.wire == wire } }

/** A planned fire: always minor. */
public val HazardEvent.isPrescribed: Boolean
    get() = attrs.boolean("prescribed") == true

/** Whether the badge says "Provisional". A prescribed burn is minor by rule, not by estimate. */
public val HazardEvent.showsProvisional: Boolean
    get() = severityProvisional && !isPrescribed

/**
 * "Rated by wind speed · 241 km/h", "Prescribed burn". Null when the source's own scale decided. The number can
 * disagree with GDACS's sentence, which stays as it is in [HazardEvent.sourceSeverity].
 */
public val HazardEvent.severityRating: String?
    get() =
        if (isPrescribed) "Prescribed burn"
        else severityBasis?.let { basis -> listOfNotNull(basis.label, gdacsValue).joinToString(" · ") }

/** One line on why the severity reads as it does, or null when the badge says it all. */
public val HazardEvent.severityNote: String?
    get() =
        when {
            isPrescribed -> "A planned, controlled fire, shown as minor whatever its size."
            attrs.boolean("guidance") == true -> guidanceNote
            severityBasis != null -> attrs.text("alertLevel")?.let { "GDACS’s own alert is $it." }
            !severityProvisional -> null
            attrs.number("magnitudeValue") != null -> "Estimated from burned area; the source publishes no severity."
            else -> "The source publishes no scale; shown as minor until an official source rates it."
        }

/** GDACS's value with its unit, "241 km/h". */
private val HazardEvent.gdacsValue: String?
    get() {
        val value = attrs.number("severityValue")?.takeIf { it > 0 }
        val unit = attrs.text("severityUnit")
        return if (value == null || unit == null) null else "${Figures.number(value)} $unit"
    }

/** One fact of this type of event: "Magnitude", "6.1 mww". */
public data class KeyFigure(
    val label: String,
    val value: String,
    /** The one shown large: an earthquake's magnitude, a cyclone's wind. */
    val isLead: Boolean = false,
)

/** What the source gave for this type, in reading order. */
public val HazardEvent.keyFigures: List<KeyFigure>
    get() =
        when {
            type == HazardType.Tsunami && "center" in attrs -> tsunamiFigures()
            else -> earthquake?.figures() ?: hazardFigures()
        }

private fun figure(label: String, value: String?, isLead: Boolean = false) =
    value?.ifEmpty { null }?.let { KeyFigure(label, it, isLead) }

private fun EarthquakeAttributes.figures() =
    listOfNotNull(
        figure(
            "Magnitude",
            magnitude?.let { listOfNotNull(Figures.magnitude(it), magnitudeType).joinToString(" ") },
            isLead = true,
        ),
        figure("Depth", depthKm?.let { "${Figures.number(it)} km" }),
        figure("PAGER", pagerAlert?.let(Figures::capitalized)),
        figure("Tsunami", "Possible (USGS flag)".takeIf { tsunami }),
        figure("Felt reports", feltReports?.let { Figures.number(it.toDouble()) }),
        figure("Review", reviewStatus?.let(Figures::capitalized)),
    )

private fun HazardEvent.hazardFigures() =
    listOfNotNull(
        // For other types GDACS's value has no meaning we can name: a flood's is "Magnitude 0".
        when (type) {
            HazardType.TropicalCyclone -> figure("Max wind", gdacsValue, isLead = true)
            HazardType.Wildfire -> figure("Burned area", gdacsValue ?: eonetArea, isLead = true)
            else -> null
        },
        figure("Population", attrs.string("populationText")),
        figure("Vulnerability", attrs.string("vulnerability")),
        // Each a field of its own, never part of the severity (DESIGN.md §10.5).
        figure("Urgency", attrs.string("urgency")),
        figure("Certainty", attrs.string("certainty")),
        figure("Issued by", attrs.string("sender")),
        figure("Areas", attrs.strings("areas").joinToString(", ")),
    )

private val HazardEvent.eonetArea: String?
    get() =
        attrs
            .number("magnitudeValue")
            ?.takeIf { it > 0 }
            ?.let { area ->
                val unit = attrs.text("magnitudeUnit").let { if (it == "hectare" || it == "hectares") "ha" else it }
                listOfNotNull(Figures.number(area), unit).joinToString(" ")
            }

/** One of an event's times: "Started", "Updated", "Expires". */
public data class DetailTime(val label: String, val date: Instant)

/**
 * Started, or "Starts" while that is still to come; observed; updated; then ended or expires. A start or observation
 * equal to the time before it is left out: MeteoAlarm sends one time for both.
 */
public fun HazardEvent.detailTimes(now: Instant): List<DetailTime> {
    val start = startedAt
    val expires = attrs.instant("expiresAt")
    return listOfNotNull(
        start?.let { DetailTime(if (it > now) "Starts" else "Started", it) },
        DetailTime("Observed", observedAt).takeIf { observedAt != start },
        DetailTime("Updated", updatedAt),
        when {
            endedAt != null -> DetailTime("Ended", endedAt)
            expires == null -> null
            // The warning centre gives a forecast no expiry: this one is our own 12 h limit.
            type == HazardType.Tsunami && kind == EventKind.Forecast -> DetailTime("Shown until", expires)
            else -> DetailTime("Expires", expires)
        },
    )
}

/** For an event that has just arrived: "New · Severe earthquake · M6.1 · Chile" (DESIGN.md §10.1). */
public val HazardEvent.arrivalLine: String
    get() =
        listOfNotNull(
                "New",
                "${severity.label} ${type.label.lowercase(Locale.ROOT)}",
                earthquake?.magnitude?.let { "M${Figures.magnitude(it)}" }
                    ?: keyFigures.firstOrNull { it.isLead }?.value,
                countries.firstOrNull()?.let { countryName(it.iso2) },
            )
            .joinToString(" · ")
