package com.fernandocorreia.shield.core.model

import kotlin.time.Duration
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours

/** One part of an [EventQuery] that differs from the default, shown as a chip (DESIGN.md §10.6). In chip order. */
public enum class ActiveFilter {
    Types,
    Severity,
    Kinds,
    Window,
    Status,
}

private val standard = EventQuery()

/** The windows the filter sheet offers. */
public val EventQuery.Companion.windows: List<Duration>
    get() = listOf(1.hours, 6.hours, 24.hours, 7.days)

/** The kinds a query can hold. Heat detections are the map's own layer, not events. */
public val EventQuery.Companion.eventKinds: List<EventKind>
    get() = listOf(EventKind.Observed, EventKind.Warning, EventKind.Forecast)

/** No filter is set. The country is a place, not a filter. */
public val EventQuery.isDefault: Boolean
    get() = activeFilters.isEmpty()

/** The window holds only resolved events, so without them the sheet greys it out and it is no filter. */
public val EventQuery.windowApplies: Boolean
    get() = includeResolved

/** Whether "Reset" has anything to put back: a chip, or a window kept while it is greyed out. */
public val EventQuery.canReset: Boolean
    get() = !isDefault || window != standard.window

public val EventQuery.activeFilters: List<ActiveFilter>
    get() =
        ActiveFilter.entries.filter {
            when (it) {
                ActiveFilter.Types -> types != standard.types
                ActiveFilter.Severity -> minimumSeverity != standard.minimumSeverity
                ActiveFilter.Kinds -> kinds != standard.kinds
                ActiveFilter.Window -> windowApplies && window != standard.window
                ActiveFilter.Status -> includeResolved != standard.includeResolved
            }
        }

/** This query with one part back at its default: the × on a chip. */
public fun EventQuery.removing(filter: ActiveFilter): EventQuery =
    when (filter) {
        ActiveFilter.Types -> copy(types = standard.types)
        ActiveFilter.Severity -> copy(minimumSeverity = standard.minimumSeverity)
        ActiveFilter.Kinds -> copy(kinds = standard.kinds)
        ActiveFilter.Window -> copy(window = standard.window)
        ActiveFilter.Status -> copy(includeResolved = standard.includeResolved)
    }

/** The chip's words: "Flood, Storm", "5 types", "Severe+", "Warnings only", "Observed + forecasts", "7 d". */
public fun EventQuery.label(filter: ActiveFilter): String =
    when (filter) {
        ActiveFilter.Types -> {
            val chosen = HazardType.hazards.filter { it in types }
            if (chosen.size <= 2) chosen.joinToString { it.label } else "${chosen.size} types"
        }
        ActiveFilter.Severity -> "${minimumSeverity.label}+"
        ActiveFilter.Kinds -> {
            val chosen = EventQuery.eventKinds.filter { it in kinds }.map { it.pluralLabel }
            (chosen.singleOrNull()?.let { "$it only" } ?: chosen.joinToString(" + ")).capitalized()
        }
        ActiveFilter.Window -> window?.let(::windowLabel) ?: "Any time"
        ActiveFilter.Status -> if (includeResolved) "With resolved" else "Active only"
    }

/** "1 h", "6 h", "24 h", "7 d". */
public fun windowLabel(window: Duration): String {
    val hours = window.inWholeHours
    return if (window >= 2.days && window == window.inWholeDays.days) "${window.inWholeDays} d" else "$hours h"
}

/** A number above the list that filters when tapped, and stops when tapped again (DESIGN.md §10.1). */
public enum class QuickFilter {
    /** Severe and extreme. */
    HighSeverity,

    /** Official warnings only. */
    Warnings,
}

public fun EventQuery.isOn(quick: QuickFilter): Boolean =
    when (quick) {
        QuickFilter.HighSeverity -> minimumSeverity == Severity.Severe
        QuickFilter.Warnings -> kinds == setOf(EventKind.Warning)
    }

public fun EventQuery.toggling(quick: QuickFilter): EventQuery =
    when (quick) {
        QuickFilter.HighSeverity ->
            copy(minimumSeverity = if (isOn(quick)) standard.minimumSeverity else Severity.Severe)
        QuickFilter.Warnings -> copy(kinds = if (isOn(quick)) standard.kinds else setOf(EventKind.Warning))
    }
