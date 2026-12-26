package com.fernandocorreia.shield.core.model

import java.net.URI
import java.time.Instant
import java.util.UUID
import kotlin.math.roundToInt
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull

/** A country an event touches. */
public data class EventCountry(val iso2: String, val relation: Relation, val distanceKm: Double? = null) {
    public enum class Relation {
        Within,

        /** Offshore, within 250 km. Never say "in" for it (DESIGN.md §15). */
        Nearby,
    }

    /** "Chile", or "Off the coast of Chile, 38 km". */
    public fun phrase(name: String): String =
        when {
            relation == Relation.Within -> name
            distanceKm == null -> "Off the coast of $name"
            else -> "Off the coast of $name, ${distanceKm.roundToInt()} km"
        }
}

/** One record from one source. */
public data class HazardEvent(
    val id: UUID,
    /** The source's id, such as "usgs". Its name and terms are in [Source]. */
    val source: String,
    val type: HazardType,
    val kind: EventKind,
    val status: EventStatus = EventStatus.Active,
    val severity: Severity,
    /** The source's own words ("M5.4 mww, PAGER green", "Level 3 · Orange"). */
    val sourceSeverity: String?,
    /** We derived [severity] from a weak signal; the screen then says "Provisional" (DESIGN.md §5). */
    val severityProvisional: Boolean = false,
    val title: String,
    val summary: String? = null,
    val centroid: Coordinate,
    val countries: List<EventCountry> = emptyList(),
    val startedAt: Instant? = null,
    val observedAt: Instant,
    val updatedAt: Instant,
    val endedAt: Instant? = null,
    val fetchedAt: Instant,
    val url: URI? = null,
    /** What only this type has, as the source gave it. */
    val attrs: JsonObject = JsonObject(emptyMap()),
) {
    public val isResolved: Boolean
        get() = status == EventStatus.Resolved

    /** Null unless this is an earthquake. */
    public val earthquake: EarthquakeAttributes?
        get() =
            if (type != HazardType.Earthquake) null
            else
                EarthquakeAttributes(
                    magnitude = attrs.number("mag"),
                    magnitudeType = attrs.string("magType"),
                    depthKm = attrs.number("depthKm"),
                    pagerAlert = attrs.string("pagerAlert"),
                    tsunami = attrs.boolean("tsunami") ?: false,
                    feltReports = attrs.number("feltReports")?.toInt(),
                    reviewStatus = attrs.string("reviewStatus"),
                )

    /**
     * "Resolved · ended 3 h ago" when the source gave an end that has passed, else "Resolved · updated 20 min ago".
     * Null for an active event.
     */
    public fun resolvedWords(now: Instant): String? {
        val ended = endedAt?.takeIf { it <= now }
        return when {
            !isResolved -> null
            ended != null -> "Resolved · ended ${Freshness.relative(ended, now)}"
            else -> "Resolved · updated ${Freshness.relative(updatedAt, now)}"
        }
    }
}

public data class EarthquakeAttributes(
    val magnitude: Double?,
    val magnitudeType: String?,
    val depthKm: Double?,
    val pagerAlert: String?,
    val tsunami: Boolean,
    val feltReports: Int?,
    val reviewStatus: String?,
)

/**
 * The order of every list (DESIGN.md §4): most severe first, then most recently updated. Resolved events follow every
 * active one: a severe event that is over matters less now than a moderate one that is not.
 */
public fun List<HazardEvent>.sortedForDisplay(): List<HazardEvent> =
    sortedWith(
        compareBy<HazardEvent> { it.isResolved }.thenByDescending { it.severity }.thenByDescending { it.updatedAt }
    )

// A quoted "6.1" is text, as in Swift: only JSON's own types count.
private fun JsonObject.string(key: String) = (get(key) as? JsonPrimitive)?.takeIf { it.isString }?.contentOrNull

private fun JsonObject.number(key: String) = (get(key) as? JsonPrimitive)?.takeUnless { it.isString }?.doubleOrNull

private fun JsonObject.boolean(key: String) = (get(key) as? JsonPrimitive)?.takeUnless { it.isString }?.booleanOrNull
