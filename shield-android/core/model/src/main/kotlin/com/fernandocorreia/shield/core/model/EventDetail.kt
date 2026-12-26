package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.util.UUID

/** One event with what only its detail tells. */
public data class EventDetail(
    val event: HazardEvent,
    val geometry: EventGeometry,
    /** Null when it could not be read. */
    val source: Source? = null,
    /** Newest first, at most 50. */
    val revisions: List<EventRevision> = emptyList(),
    /** Other sources' reports of the same volcano (ADR 41), in the server's order, at most 10. */
    val related: List<RelatedEvent> = emptyList(),
) {
    /** The revisions worth a line. Those that only rename are left out: whole feeds were renamed once. */
    public val timeline: List<EventRevision>
        get() = revisions.filter { revision -> revision.changes.any { it !is Change.TitleChanged } }
}

/** Another source's record of the same thing: linked, never merged, so each keeps its own severity (ADR 41). */
public data class RelatedEvent(
    val id: UUID,
    val source: String,
    val type: HazardType,
    val kind: EventKind,
    val status: EventStatus,
    val title: String,
) {
    /** "Official warning · Active". */
    public val words: String
        get() = "${kind.label} · ${if (status == EventStatus.Resolved) "Resolved" else "Active"}"
}

public data class EventRevision(val at: Instant, val changes: List<Change>) {
    /** "Severity Moderate → Severe · area updated". */
    public val words: String
        get() = changes.timelineWords()
}
