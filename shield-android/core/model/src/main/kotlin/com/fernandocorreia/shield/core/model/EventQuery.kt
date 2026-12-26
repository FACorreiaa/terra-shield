package com.fernandocorreia.shield.core.model

import java.time.Instant
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.toJavaDuration

/** What the map asks for. The default (DESIGN.md §10.6): every hazard, minor and up, without the resolved ones. */
public data class EventQuery(
    val types: Set<HazardType> = HazardType.hazards.toSet(),
    val minimumSeverity: Severity = Severity.Minor,
    val kinds: Set<EventKind> = setOf(EventKind.Observed, EventKind.Warning, EventKind.Forecast),
    val includeResolved: Boolean = false,
    /** Holds resolved events only; null is any time. */
    val window: Duration? = 24.hours,
    /** ISO 3166 alpha-2. */
    val country: String? = null,
) {
    /**
     * The server's own rule (ADR 36), so a live change agrees with the next load: an active event is still going on and
     * matches any window; a resolved one counts by when it ended, else by its last update.
     */
    public fun matches(event: HazardEvent, now: Instant): Boolean =
        event.type in types &&
            event.severity >= minimumSeverity &&
            event.kind in kinds &&
            (!event.isResolved || includeResolved && endedInWindow(event, now)) &&
            (country == null || event.countries.any { it.iso2 == country })

    private fun endedInWindow(event: HazardEvent, now: Instant): Boolean =
        window == null || (event.endedAt ?: event.updatedAt) >= now.minus(window.toJavaDuration())

    public companion object {
        /** The conflicts layer (ADR 27). No window: the server keeps each one 90 days after it ended. */
        public val Conflicts: EventQuery =
            EventQuery(types = setOf(HazardType.Conflict), kinds = setOf(EventKind.Observed), window = null)

        /** The ash layer (ADR 38): every advisory in force. */
        public val VolcanicAsh: EventQuery =
            EventQuery(types = setOf(HazardType.VolcanicAsh), kinds = setOf(EventKind.Warning), window = null)
    }
}
