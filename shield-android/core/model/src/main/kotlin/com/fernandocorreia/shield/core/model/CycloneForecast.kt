package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.util.Locale
import kotlinx.serialization.json.JsonObject

/**
 * An official five-day track, from NHC and CPHC (ADR 32) or JMA (ADR 37). The cone is the event's geometry; the track
 * is `attrs.forecast`, one point for each forecast hour (docs/attrs.md).
 */
public data class CycloneForecast(
    val agency: Agency,
    /** The report that the cone and the track come from. */
    val report: String?,
    val issuedAt: Instant?,
    /** How the winds are averaged when the source says so: "10-minute" (JMA). */
    val windAveraging: String?,
    /** By forecast hour, where the storm starts first. */
    val points: List<Point>,
) {
    /**
     * "Report 55, issued 13 Sep, 12:45 UTC. Winds are 10-minute averages." The average is said when it isn't NHC's one
     * minute, because the same storm reads lower on a longer one.
     */
    public fun caption(style: TimeStyle = TimeStyle.Utc): String? {
        val report = report?.let { if (agency == Agency.Nhc) "Advisory $it" else "Report $it" }
        val issued = issuedAt?.let { "issued ${Freshness.dayAndClock(it, style)}" }
        val source = listOfNotNull(report, issued).joinToString(", ").replaceFirstChar(Char::uppercaseChar)
        val winds = windAveraging?.let { "Winds are $it averages." }
        return listOfNotNull(source.ifEmpty { null }, winds).joinToString(". ").ifEmpty { null }
    }

    /** Whose forecast it is. The codes for a storm's type are each agency's own. */
    public enum class Agency(private val stormTypes: Map<String, String>) {
        Nhc(
            mapOf(
                "TD" to "tropical depression",
                "TS" to "tropical storm",
                "HU" to "hurricane",
                "MH" to "major hurricane",
                "STD" to "subtropical depression",
                "STS" to "subtropical storm",
                "PTC" to "post-tropical cyclone",
                "PC" to "potential tropical cyclone",
                "LO" to "remnant low",
            )
        ),
        Jma(
            mapOf(
                "TD" to "tropical depression",
                "TS" to "tropical storm",
                "STS" to "severe tropical storm",
                "TY" to "typhoon",
                "LOW" to "extratropical low",
                "HURRICANE" to "hurricane",
                "TROPICAL STORM" to "tropical storm",
            )
        );

        /** An unknown code reads as sent, unless it is a Japanese class name, which JMA sends when it has no code. */
        public fun stormType(code: String): String =
            stormTypes[code.uppercase(Locale.ROOT)]
                ?: if (code.all { it.code <= LAST_ASCII }) code else "tropical cyclone"
    }

    public data class Point(
        val agency: Agency,
        /** Hours after the forecast's own start, which can be some hours before the report. */
        val hoursAhead: Int,
        val at: Instant?,
        val coordinate: Coordinate,
        val windKt: Double?,
        val gustKt: Double?,
        /** The agency's code, as sent: "TS", "HU", "TY". */
        val stormType: String?,
        /** JMA's estimate of where the storm is an hour after its analysis: not a forecast. */
        val isEstimate: Boolean = false,
    ) {
        /** "50 kt, tropical storm". JMA's first two points also say that they are not forecasts. */
        public val summary: String?
            get() =
                listOfNotNull(
                        windKt?.let { "${Figures.number(it)} kt" },
                        stormType?.let(agency::stormType),
                        when {
                            isEstimate -> "estimated position"
                            agency == Agency.Jma && hoursAhead == 0 -> "analysed position"
                            else -> null
                        },
                    )
                    .joinToString(", ")
                    .ifEmpty { null }
    }

    private companion object {
        const val LAST_ASCII = 127
    }
}

/**
 * Null for anything but an NHC or JMA storm: tsunami forecasts also send `attrs.forecast`, and GDACS's cyclones have no
 * track. A single point is no track either: JMA's last report on a storm has only its analysis.
 */
public val HazardEvent.cycloneForecast: CycloneForecast?
    get() {
        val agency =
            when {
                type != HazardType.TropicalCyclone -> null
                source == "jma" -> CycloneForecast.Agency.Jma
                attrs.string("stormId") != null -> CycloneForecast.Agency.Nhc
                else -> null
            }
        return agency?.let(::track)?.takeIf { it.points.size > 1 }
    }

private fun HazardEvent.track(agency: CycloneForecast.Agency): CycloneForecast {
    val isNhc = agency == CycloneForecast.Agency.Nhc
    return CycloneForecast(
        agency = agency,
        report =
            if (isNhc) attrs.string("forecastAdvisory")
            // A report number, not a quantity, but Swift writes it the same way.
            else attrs.number("serial")?.let(Figures::number),
        issuedAt = attrs.instant(if (isNhc) "forecastIssuedAt" else "issuedAt"),
        windAveraging = attrs.string("windAveraging"),
        points =
            attrs
                .objects("forecast")
                .mapNotNull { point(agency, it) }
                .distinctBy { it.hoursAhead }
                .sortedBy { it.hoursAhead },
    )
}

private fun point(agency: CycloneForecast.Agency, attrs: JsonObject): CycloneForecast.Point? {
    val hour = attrs.number("tau")?.let { tau -> tau.toInt().takeIf { it.toDouble() == tau } }
    val latitude = attrs.number("lat")
    val longitude = attrs.number("lon")
    return if (hour == null || latitude == null || longitude == null) null
    else
        CycloneForecast.Point(
            agency = agency,
            hoursAhead = hour,
            at = attrs.instant("at"),
            coordinate = Coordinate(latitude, longitude),
            windKt = attrs.number("windKt"),
            gustKt = attrs.number("gustKt"),
            stormType = attrs.string("stormType"),
            isEstimate = attrs.boolean("estimate") == true,
        )
}
