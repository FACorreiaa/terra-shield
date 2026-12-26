package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.model.CursorRefused
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import java.time.Instant
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toJavaDuration
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** Two of the server's 20 s heartbeats, and a little more. */
private val SILENCE = 45.seconds

private val FIRST_WAIT = 5.seconds
private val LONGEST_WAIT = 1.minutes

/** For a server that says "again in 0 s" each time. */
private val SHORTEST_WAIT = 1.seconds

/** Each wait is up to a fifth shorter or longer. */
private const val JITTER = 0.2

internal data class ConnectionState(
    /** What comes now is live, not what was missed. */
    val ready: Boolean = false,
    /** When the server was last heard from. */
    val lastActivity: Instant? = null,
) {
    /** Ready, and the server was heard from less than 45 s ago: a dead connection can look open for minutes. */
    fun isLive(now: Instant): Boolean =
        ready && lastActivity != null && now < lastActivity.plus(SILENCE.toJavaDuration())
}

/** Follows the live stream (ADR 16). A failure is never shown: the map also polls. Main thread only. */
internal class LiveConnection(
    private val repository: EventRepository,
    private val now: () -> Instant,
    private val random: Random,
) {
    private val mutableState = MutableStateFlow(ConnectionState())
    val state: StateFlow<ConnectionState> = mutableState.asStateFlow()

    private var cursor: String? = null
    private var failures = 0

    /** Connects, and connects again, until it is cancelled. Keeps the cursor for the next call. */
    suspend fun follow(onChange: (LiveChange) -> Unit) {
        failures = 0
        while (true) {
            val wait =
                try {
                    connect(onChange)
                } finally {
                    mutableState.update { it.copy(ready = false) }
                }
            failures++
            delay(wait?.coerceAtLeast(SHORTEST_WAIT) ?: backoff())
        }
    }

    /** One connection, to its end. Returns how long the server asks us to wait, if it does. */
    private suspend fun connect(onChange: (LiveChange) -> Unit): Duration? {
        try {
            repository.changes(cursor).collect { heard(it, onChange) }
        } catch (e: StreamUnavailable) {
            return e.retryAfter
        } catch (_: CursorRefused) {
            cursor = null
            onChange(LiveChange.Reset)
        } catch (_: IOException) {
            // Broken: like the end of the stream.
        }
        return null
    }

    private fun heard(update: LiveUpdate, onChange: (LiveChange) -> Unit) {
        failures = 0
        update.cursor?.let { cursor = it }
        mutableState.update { it.copy(ready = it.ready || update.change == LiveChange.Ready, lastActivity = now()) }
        update.change?.let(onChange)
    }

    /** 5, 10, 20, 40, then 60 s, and not to the second: apps cut off together must not come back together. */
    private fun backoff(): Duration {
        var wait = FIRST_WAIT
        repeat(failures - 1) { wait = (wait * 2).coerceAtMost(LONGEST_WAIT) }
        return wait * (1 - JITTER + 2 * JITTER * random.nextDouble())
    }
}
