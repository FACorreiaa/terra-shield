package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.util.Locale
import kotlin.time.Duration
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toKotlinDuration

/** How old a fact is, in the app's fixed words: "12 min ago · 14:02 UTC" (DESIGN.md §2, §5). */
public object Freshness {
    private const val MISSED_POLLS = 3
    private val justNow = 10.seconds
    private val months = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")

    /** Stale when the last update is older than three poll intervals (DECISIONS #8). */
    public fun isStale(lastUpdate: Instant, pollInterval: Duration, now: Instant): Boolean =
        now.since(lastUpdate) > pollInterval * MISSED_POLLS

    /** "now", "45 s ago", "12 min ago", "3 h ago", "2 d ago". A time to come reads "in 12 min". */
    public fun relative(date: Instant, now: Instant): String {
        val passed = now.since(date)
        val length = passed.absoluteValue
        val text =
            when {
                length < justNow -> return "now"
                length < 1.minutes -> "${length.inWholeSeconds} s"
                length < 1.hours -> "${length.inWholeMinutes} min"
                length < 1.days -> "${length.inWholeHours} h"
                else -> "${length.inWholeDays} d"
            }
        return if (passed.isNegative()) "in $text" else "$text ago"
    }

    /** "15:02" on the phone's clock, "14:02 UTC" in UTC: always 24-hour, as on the web. */
    public fun clock(date: Instant, style: TimeStyle = TimeStyle.Utc): String {
        val time = style.at(date)
        val clock = String.format(Locale.ROOT, "%02d:%02d", time.hour, time.minute)
        return if (style.showsUtc) "$clock UTC" else clock
    }

    /** "13 Nov, 14:20 UTC", or "13 Nov, 15:20" on the phone's clock. */
    public fun dayAndClock(date: Instant, style: TimeStyle = TimeStyle.Utc): String =
        "${day(date, style)}, ${clock(date, style)}"

    /** "12 min ago · 14:02 UTC", or "12 min ago · 15:02" on the phone's clock. */
    public fun label(date: Instant, now: Instant, style: TimeStyle = TimeStyle.Utc): String =
        "${relative(date, now)} · ${clock(date, style)}"

    /** [label], and with the date once more than a day away: "3 d ago · 13 Nov, 14:20 UTC". */
    public fun stamp(date: Instant, now: Instant, style: TimeStyle = TimeStyle.Utc): String =
        if (now.since(date).absoluteValue < 1.days) label(date, now, style)
        else "${relative(date, now)} · ${dayAndClock(date, style)}"

    /** "13 Nov", in the style's zone: beside a clock time it must be the same zone's day. */
    public fun day(date: Instant, style: TimeStyle = TimeStyle.Utc): String {
        val time = style.at(date)
        return "${time.dayOfMonth} ${months[time.monthValue - 1]}"
    }

    /** "10 Sep": for sources that give days without a time zone. */
    public fun utcDay(date: Instant): String = day(date, TimeStyle.Utc)

    private fun Instant.since(earlier: Instant): Duration = java.time.Duration.between(earlier, this).toKotlinDuration()
}

/**
 * Whose clock times are shown in (DESIGN.md §2): the phone's, with no suffix, or UTC, which keeps "UTC". Dates without
 * a time stay in UTC whatever this says.
 */
public data class TimeStyle(val zone: ZoneId, val showsUtc: Boolean) {
    internal fun at(date: Instant): ZonedDateTime = date.atZone(zone)

    public companion object {
        public val Utc: TimeStyle = TimeStyle(ZoneOffset.UTC, showsUtc = true)

        /** Ask again for each screen: the zone changes with travel. */
        public fun local(zone: ZoneId = ZoneId.systemDefault()): TimeStyle = TimeStyle(zone, showsUtc = false)
    }
}

/** The choice in Settings. [stored] is what is saved. */
public enum class ClockZone(public val stored: String, public val label: String) {
    Local("local", "Local time"),
    Utc("utc", "UTC");

    public val style: TimeStyle
        get() = if (this == Utc) TimeStyle.Utc else TimeStyle.local()

    public companion object {
        /** Local unless UTC was chosen. */
        public fun fromStored(value: String?): ClockZone = entries.find { it.stored == value } ?: Local
    }
}
