package com.fernandocorreia.shield.core.model

import java.net.URI
import java.time.Instant
import kotlin.math.roundToInt
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds

private const val MINUTE = 60
private const val HOUR = 3_600

/** A feed that Evenwatch reads. */
public data class Source(
    val id: String,
    val name: String,
    val url: URI,
    val license: String,
    val attribution: String,
    val pollIntervalSeconds: Int,
    val enabled: Boolean = true,
    val lastSuccessAt: Instant? = null,
    val lastErrorAt: Instant? = null,
    /** The server's own verdict, when it sent one. */
    val stale: Boolean? = null,
    /** In one line: "Earthquakes M2.5+ worldwide". */
    val coverage: String? = null,
    /** The licence or terms page; without it the home page stands in. */
    val termsUrl: URI? = null,
    /** How often the source itself publishes, when that isn't our poll ("monthly release"). */
    val cadence: String? = null,
    /** Fetched only while someone looks at its layer, so it is never stale (live flights). */
    val onDemand: Boolean = false,
) {
    public val pollInterval: Duration
        get() = pollIntervalSeconds.seconds

    public fun isStale(now: Instant): Boolean =
        when {
            stale != null -> stale
            onDemand -> false
            lastSuccessAt == null -> true
            else -> Freshness.isStale(lastSuccessAt, pollInterval, now)
        }

    /** An error counts only when it is newer than the last success. Being stale outranks it. */
    public fun health(now: Instant): SourceHealth =
        when {
            isStale(now) -> SourceHealth.Stale
            failedAt != null -> SourceHealth.Failing
            else -> SourceHealth.Ok
        }

    private val failedAt: Instant?
        get() = lastErrorAt?.takeIf { lastSuccessAt == null || it > lastSuccessAt }

    /**
     * "Checked 2 min ago · 17:38 UTC", "Last check failed 3 min ago · last good check 1 h ago", "Stale · last good
     * check 19 h ago · 22:40 UTC".
     */
    public fun statusLine(now: Instant, style: TimeStyle = TimeStyle.Utc): String {
        val good = lastSuccessAt?.let { Freshness.stamp(it, now, style) }
        val failed = failedAt
        return when {
            failed != null -> {
                val before = lastSuccessAt?.let { "last good check ${Freshness.relative(it, now)}" }
                "Last check failed ${Freshness.relative(failed, now)} · ${before ?: "no good check yet"}"
            }
            onDemand -> if (good == null) "Not fetched yet" else "Fetched $good"
            good == null -> "No good check yet"
            isStale(now) -> "Stale · last good check $good"
            else -> "Checked $good"
        }
    }

    /** Our poll, not the data's age: "Checked every 6 h", or "Monthly release · checked every 6 h". */
    public val interval: String
        get() {
            if (onDemand) return "Fetched only while the flights layer is shown, at most once a minute"
            val every =
                when {
                    pollIntervalSeconds < MINUTE -> "$pollIntervalSeconds s"
                    pollIntervalSeconds % HOUR == 0 -> "${pollIntervalSeconds / HOUR} h"
                    else -> "${(pollIntervalSeconds.toDouble() / MINUTE).roundToInt()} min"
                }
            if (cadence.isNullOrEmpty()) return "Checked every $every"
            return "${cadence.capitalized()} · checked every $every"
        }

    /** What a source's terms ask to be shown beside its data. MeteoAlarm's is word for word: do not edit it. */
    public val requiredNotice: String?
        get() =
            if (id != "meteoalarm") null
            else
                "Time delays between this website and the www.meteoalarm.org website are possible. For the most " +
                    "up-to-date awareness information as published by the participating National Meteorological and " +
                    "Hydrological Services, please refer to www.meteoalarm.org."

    public companion object {
        /** What the Sources screen lists: every active one, in the API's order. */
        public fun listed(sources: List<Source>): List<Source> = sources.filter { it.enabled }
    }
}

/** The dot on a source's row (DESIGN.md §10.7). */
public enum class SourceHealth {
    Ok,

    /** The last check failed. */
    Failing,
    Stale,
}

internal fun String.capitalized(): String = replaceFirstChar { it.uppercaseChar() }
