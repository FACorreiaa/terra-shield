package com.fernandocorreia.shield.core.model

import java.time.Instant
import kotlinx.serialization.json.JsonObject

/** One field of a revision. Values the server may add later are dropped, never guessed at. */
public sealed interface Change {
    public data class SeverityChanged(val from: Severity?, val to: Severity) : Change

    public data class StatusChanged(val from: EventStatus?, val to: EventStatus) : Change

    /** The source's own words. */
    public data class SourceSeverityChanged(val from: String?, val to: String?) : Change

    public data object GeometryChanged : Change

    public data class TitleChanged(val from: String?, val to: String?) : Change

    public data class EndChanged(val to: Instant?) : Change

    public companion object {
        /**
         * A revision's `changes`: `{"severity": {"from": "moderate", "to": "severe"}, "geometry": {"changed": true}}`.
         */
        public fun parse(changes: JsonObject): List<Change> {
            fun pair(key: String) = changes[key] as? JsonObject
            return listOfNotNull(
                pair("severity")?.let { change ->
                    severity(change.string("to"))?.let { SeverityChanged(severity(change.string("from")), it) }
                },
                pair("status")?.let { change ->
                    status(change.string("to"))?.let { StatusChanged(status(change.string("from")), it) }
                },
                pair("sourceSeverity")?.let { SourceSeverityChanged(it.string("from"), it.string("to")) },
                GeometryChanged.takeIf { pair("geometry")?.boolean("changed") == true },
                pair("title")?.let { TitleChanged(it.string("from"), it.string("to")) },
                pair("endedAt")?.let { EndChanged(it.instant("to")) },
            )
        }

        private fun severity(wire: String?) = Severity.entries.find { it.wire == wire }

        private fun status(wire: String?) = EventStatus.entries.find { it.name.lowercase() == wire }
    }
}

/**
 * The changes in one line, what matters most first: "Severity Moderate → Severe · area updated". This is how an event's
 * own history says it, with both levels named.
 */
internal fun List<Change>.timelineWords(): String = sortedBy {
    it.rank
}
    .mapNotNull { it.words(among = this) }
    .joinToString(" · ")
    .replaceFirstChar(Char::uppercaseChar)
    .ifEmpty { "Updated" }

private val Change.rank: Int
    get() =
        when (this) {
            is Change.SeverityChanged -> 0
            is Change.StatusChanged -> 1
            is Change.SourceSeverityChanged -> 2
            is Change.GeometryChanged -> 3
            is Change.TitleChanged -> 4
            is Change.EndChanged -> 5
        }

/** Null when another change of the same revision says it already: a change of status covers its end. */
private fun Change.words(among: List<Change>): String? =
    when (this) {
        is Change.SeverityChanged ->
            if (from == null || from == to) "severity now ${to.label}" else "severity ${from.label} → ${to.label}"
        is Change.StatusChanged ->
            when {
                to == EventStatus.Resolved -> "resolved"
                from == EventStatus.Resolved -> "active again"
                else -> null
            }
        is Change.SourceSeverityChanged ->
            if (to.isNullOrEmpty()) "source severity cleared" else "source now says “$to”"
        is Change.GeometryChanged -> "area updated"
        is Change.TitleChanged -> "renamed"
        is Change.EndChanged ->
            when {
                among.any { it is Change.StatusChanged } -> null
                to == null -> "end time removed"
                else -> "end time updated"
            }
    }
