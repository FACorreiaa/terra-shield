@file:OptIn(ExperimentalCoroutinesApi::class)

package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.CursorRefused
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

private val Ready = LiveUpdate(LiveChange.Ready, "5")
private val Broken = IOException("broken")

/** From LiveStreamTests.swift. */
class LiveConnectionTest {
    private val repository = FakeEventRepository()
    private val changes = mutableListOf<LiveChange>()
    /** When each connection was made, in seconds. */
    private val times = mutableListOf<Long>()

    /** Always [value], where 0.5 is no jitter at all. */
    private class Fixed(private val value: Double) : Random() {
        override fun nextBits(bitCount: Int) = 0

        override fun nextDouble() = value
    }

    private fun TestScope.connection(chance: Double = 0.5) = LiveConnection(repository, { now() }, Fixed(chance))

    /** What each connection sends, and how it ends; null ends it as the server does. After the last, silence. */
    private fun TestScope.script(vararg connections: Pair<List<LiveUpdate>, IOException?>) {
        repository.onChanges = {
            val script = connections.getOrNull(times.size)
            times += testScheduler.currentTime / 1_000
            flow {
                if (script == null) awaitCancellation()
                script.first.forEach { emit(it) }
                script.second?.let { throw it }
            }
        }
    }

    private fun TestScope.follow(connection: LiveConnection) = backgroundScope.launch {
        connection.follow { changes += it }
    }

    private fun TestScope.wait(time: Duration) {
        advanceTimeBy(time)
        runCurrent()
    }

    private fun TestScope.isLive(connection: LiveConnection) = connection.state.value.isLive(now())

    @Test
    fun `ready means live`() = runTest {
        repository.onChanges = {
            flow {
                emit(LiveUpdate(null, "4"))
                delay(1.seconds)
                emit(Ready)
                awaitCancellation()
            }
        }
        val connection = connection()
        follow(connection)
        runCurrent()
        assertFalse(isLive(connection))
        assertEquals(now(), connection.state.value.lastActivity)
        wait(1.seconds)
        assertTrue(isLive(connection))
        assertEquals(listOf<LiveChange>(LiveChange.Ready), changes)
    }

    /** A dead connection can look open for minutes. */
    @Test
    fun `silence ends live without waiting for the connection to fail`() = runTest {
        repository.onChanges = {
            flow {
                emit(Ready)
                awaitCancellation()
            }
        }
        val connection = connection()
        follow(connection)
        wait(44.seconds)
        assertTrue(isLive(connection))
        wait(1.seconds)
        assertFalse(isLive(connection))
        assertEquals(1, repository.open)
    }

    @Test
    fun `it connects again with the last cursor and waits as long as the server asks`() = runTest {
        script(
            listOf(Ready) to Broken,
            emptyList<LiveUpdate>() to StreamUnavailable(429, 7.seconds),
            listOf(LiveUpdate(null, "9")) to null, // a heartbeat, then the server closes
        )
        val connection = connection()
        follow(connection)
        wait(17.seconds)
        assertEquals(listOf(null, "5", "5", "9"), repository.cursors)
        assertEquals(listOf(0L, 5, 12, 17), times) // the heartbeat set the wait back to 5 s
        assertFalse(isLive(connection))
    }

    @Test
    fun `it is no longer live as soon as the connection ends`() = runTest {
        script(listOf(Ready) to null)
        val connection = connection()
        follow(connection)
        runCurrent()
        assertFalse(connection.state.value.ready)
        assertEquals(now(), connection.state.value.lastActivity)
    }

    @Test
    fun `a server that always refuses is asked less and less, to once a minute`() = runTest {
        script(*Array(7) { emptyList<LiveUpdate>() to StreamUnavailable(503, null) })
        follow(connection())
        wait(300.seconds)
        assertEquals(listOf(0L, 5, 15, 35, 75, 135, 195, 255), times)
    }

    /** Apps cut off together don't come back together. */
    @Test
    fun `each wait is up to a fifth shorter or longer`() = runTest {
        script(emptyList<LiveUpdate>() to Broken, emptyList<LiveUpdate>() to Broken)
        follow(connection(chance = 0.0))
        wait(60.seconds)
        assertEquals(listOf(0L, 4, 12), times)
    }

    @Test
    fun `a wait of nothing is still a second`() = runTest {
        script(*Array(3) { emptyList<LiveUpdate>() to StreamUnavailable(503, 0.seconds) })
        follow(connection())
        wait(10.seconds)
        assertEquals(listOf(0L, 1, 2, 3), times)
    }

    @Test
    fun `a refused cursor is forgotten and everything is loaded again`() = runTest {
        script(listOf(Ready) to Broken, emptyList<LiveUpdate>() to CursorRefused())
        follow(connection())
        wait(60.seconds)
        assertEquals(listOf(null, "5", null), repository.cursors)
        assertEquals(listOf(LiveChange.Ready, LiveChange.Reset), changes)
        assertEquals(listOf(0L, 5, 15), times)
    }

    @Test
    fun `cancelled and called again, it goes on from the last cursor`() = runTest {
        repository.onChanges = {
            flow {
                emit(Ready)
                awaitCancellation()
            }
        }
        val connection = connection()
        val first = follow(connection)
        runCurrent()
        assertTrue(connection.state.value.ready)
        first.cancelAndJoin()
        assertFalse(connection.state.value.ready)
        assertEquals(0, repository.open)
        follow(connection)
        runCurrent()
        assertTrue(connection.state.value.ready)
        assertEquals(listOf(null, "5"), repository.cursors)
    }
}
