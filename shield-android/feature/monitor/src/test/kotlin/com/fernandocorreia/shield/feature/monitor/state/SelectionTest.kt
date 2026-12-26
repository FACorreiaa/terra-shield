@file:OptIn(ExperimentalCoroutinesApi::class)

package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.RelatedEvent
import java.util.UUID
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

/** From EventDetailCoreTests.swift, LiveMapModelTests.swift and LiveStreamTests.swift. */
class SelectionTest {
    private val repository = FakeEventRepository()
    private val answers = mutableMapOf<UUID, Outcome<EventDetail?>>()
    private val held = mutableMapOf<UUID, CompletableDeferred<Unit>>()

    private val mine = event(1)
    private val other = event(2)
    private val third = event(3)

    init {
        // Read when asked for, as a server's are, and handed over on release, even to one that was cancelled.
        repository.onDetail = { id ->
            val answer = answers[id] ?: Outcome.Ok(null)
            held[id]?.let { withContext(NonCancellable) { it.await() } }
            answer
        }
    }

    private fun detail(event: HazardEvent, vararg related: HazardEvent) =
        EventDetail(event, EventGeometry.Point(event.centroid), related = related.map(::link))

    private fun link(to: HazardEvent) = RelatedEvent(to.id, to.source, to.type, to.kind, to.status, to.title)

    private fun answer(detail: EventDetail) {
        answers[detail.event.id] = Outcome.Ok(detail)
    }

    private fun fail(event: HazardEvent) {
        answers[event.id] = Outcome.Failed(LoadFailure.Offline)
    }

    private fun withdraw(event: HazardEvent) {
        answers[event.id] = Outcome.Ok(null)
    }

    private fun hold(event: HazardEvent) {
        held[event.id] = CompletableDeferred()
    }

    private fun TestScope.release(event: HazardEvent) {
        held.remove(event.id)?.complete(Unit)
        runCurrent()
    }

    private fun TestScope.selection() = Selection(repository, backgroundScope)

    /** With [event]'s detail loaded, or its failure. */
    private fun TestScope.showing(event: HazardEvent) =
        selection().also {
            it.select(event)
            runCurrent()
        }

    private val Selection.shown
        get() = panel.value as Panel.Detail

    private fun Selection.upsert(event: HazardEvent) = apply(LiveChange.Upsert(event))

    private fun requests(event: HazardEvent) = repository.details.count { it == event.id }

    // One event

    @Test
    fun `a detail loads, and closing clears it`() = runTest {
        val detail = detail(mine, other)
        answer(detail)
        val selection = selection()
        assertEquals(Panel.Events, selection.panel.value)
        selection.select(mine)
        assertEquals(Panel.Detail(mine.id, DetailState.Loading(mine), null, focusTitle = false), selection.shown)
        runCurrent()
        assertEquals(DetailState.Loaded(detail), selection.shown.detail)
        selection.select(mine)
        runCurrent()
        assertEquals(1, requests(mine))
        selection.close()
        assertEquals(Panel.Events, selection.panel.value)
    }

    @Test
    fun `a slow detail for an event no longer selected is dropped`() = runTest {
        answer(detail(mine))
        answer(detail(other))
        hold(mine)
        val selection = selection()
        selection.select(mine)
        runCurrent()
        selection.select(other)
        runCurrent()
        release(mine)
        assertEquals(DetailState.Loaded(detail(other)), selection.shown.detail)
        hold(mine)
        selection.select(mine)
        runCurrent()
        selection.close()
        release(mine)
        assertEquals(Panel.Events, selection.panel.value)
    }

    @Test
    fun `a first failure says so and can be tried again`() = runTest {
        fail(mine)
        val selection = showing(mine)
        assertEquals(DetailState.Failed(mine, LoadFailure.Offline), selection.shown.detail)
        answer(detail(mine))
        selection.retry()
        assertEquals(DetailState.Loading(mine), selection.shown.detail)
        runCurrent()
        assertEquals(DetailState.Loaded(detail(mine)), selection.shown.detail)
        selection.retry()
        runCurrent()
        assertEquals(2, requests(mine))
    }

    @Test
    fun `an event the server doesn't have is gone, and says what it was`() = runTest {
        assertEquals(DetailState.Gone(mine, emptyList()), showing(mine).shown.detail)
    }

    // Live changes

    @Test
    fun `it follows its live updates at once, and loads the detail again`() = runTest {
        val resolved = mine.copy(status = EventStatus.Resolved)
        answer(detail(mine, other))
        hold(mine)
        val selection = selection()
        selection.select(mine)
        runCurrent()
        selection.upsert(resolved)
        assertEquals(DetailState.Loading(resolved), selection.shown.detail)
        release(mine)

        val loaded = showing(mine)
        hold(mine)
        loaded.apply(LiveChange.Created(resolved))
        assertEquals(DetailState.Loaded(detail(resolved, other)), loaded.shown.detail)
        answer(detail(resolved, third))
        loaded.upsert(resolved)
        release(mine)
        assertEquals(DetailState.Loaded(detail(resolved, third)), loaded.shown.detail)

        val before = repository.details.size
        loaded.upsert(third)
        loaded.apply(LiveChange.Ready)
        runCurrent()
        assertEquals(before, repository.details.size)
    }

    /** We were away too long for the stream to say what happened to it. */
    @Test
    fun `a reset loads the detail again`() = runTest {
        answer(detail(mine))
        val selection = showing(mine)
        withdraw(mine)
        selection.apply(LiveChange.Reset)
        assertEquals(DetailState.Loaded(detail(mine)), selection.shown.detail)
        runCurrent()
        assertEquals(DetailState.Gone(mine, emptyList()), selection.shown.detail)
    }

    @Test
    fun `a failed refresh keeps the last detail`() = runTest {
        answer(detail(mine, other))
        val selection = showing(mine)
        fail(mine)
        selection.upsert(mine)
        runCurrent()
        assertEquals(2, requests(mine))
        assertEquals(DetailState.Loaded(detail(mine, other)), selection.shown.detail)
    }

    /** Its other reports may still be published, and are then the reader's way on. */
    @Test
    fun `an event that is withdrawn stays open as gone, with its related reports`() = runTest {
        val gone = DetailState.Gone(mine, listOf(link(other)))
        for (retracted in listOf(true, false)) {
            answer(detail(mine, other))
            val selection = showing(mine)
            withdraw(mine)
            if (retracted) selection.apply(LiveChange.Removed(mine.id)) else selection.upsert(mine)
            runCurrent()
            assertEquals(gone, selection.shown.detail, "retracted: $retracted")
            selection.upsert(mine) // gone again
            runCurrent()
            assertEquals(gone, selection.shown.detail)
            fail(mine)
            selection.upsert(mine)
            runCurrent()
            assertEquals(gone, selection.shown.detail)
        }
    }

    @Test
    fun `an event withdrawn while its detail loads is gone`() = runTest {
        answer(detail(mine))
        hold(mine)
        val selection = selection()
        selection.select(mine)
        runCurrent()
        selection.apply(LiveChange.Removed(other.id))
        assertEquals(DetailState.Loading(mine), selection.shown.detail)
        selection.apply(LiveChange.Removed(mine.id))
        release(mine)
        assertEquals(DetailState.Gone(mine, emptyList()), selection.shown.detail)
    }

    // Also reported by (ADR 41)

    /** With [mine] shown and [other] asked for, its answer still to come. */
    private fun TestScope.opening(): Selection {
        listOf(mine, other, third).forEach { answer(detail(it, mine)) }
        hold(other)
        val selection = showing(mine)
        selection.open(link(other))
        runCurrent()
        assertEquals(RelatedOpening(other.id, RelatedOpening.Outcome.Loading), selection.shown.opening)
        assertEquals(mine.id, selection.shown.id)
        return selection
    }

    /** Never an empty panel between the two. */
    @Test
    fun `a related report opens in this one's place`() = runTest {
        val selection = opening()
        release(other)
        assertEquals(
            Panel.Detail(other.id, DetailState.Loaded(detail(other, mine)), opening = null, focusTitle = true),
            selection.shown,
        )
        assertEquals(1, requests(other))
        selection.open(link(other)) // itself
        assertNull(selection.shown.opening)
    }

    @Test
    fun `a related report that doesn't open says why and keeps this one`() = runTest {
        answer(detail(mine, other))
        fail(other)
        val selection = showing(mine)
        selection.open(link(other))
        runCurrent()
        assertEquals(RelatedOpening(other.id, RelatedOpening.Outcome.Failed), selection.shown.opening)
        withdraw(other)
        selection.open(link(other))
        runCurrent()
        assertEquals(RelatedOpening(other.id, RelatedOpening.Outcome.Gone), selection.shown.opening)
        assertEquals(mine.id, selection.shown.id)
        selection.close()
        selection.select(mine)
        assertNull(selection.shown.opening)
    }

    @Test
    fun `a related report doesn't open once the reader has moved on`() = runTest {
        val closed = opening()
        closed.close()
        release(other)
        assertEquals(Panel.Events, closed.panel.value)

        val moved = opening()
        moved.select(third)
        release(other)
        assertEquals(third.id, moved.shown.id)
        assertNull(moved.shown.opening)
    }

    @Test
    fun `the last related report tapped wins`() = runTest {
        val selection = opening()
        selection.open(link(third))
        runCurrent()
        assertEquals(third.id, selection.shown.id)
        release(other)
        assertEquals(third.id, selection.shown.id)
    }

    /** Withdrawn after the server answered but before the answer came: never opened as active. */
    @Test
    fun `a related report withdrawn while it loads is gone`() = runTest {
        val selection = opening()
        selection.apply(LiveChange.Removed(other.id))
        release(other)
        assertEquals(RelatedOpening(other.id, RelatedOpening.Outcome.Gone), selection.shown.opening)
        assertEquals(mine.id, selection.shown.id)
    }

    @Test
    fun `a related report changed while it loads opens as changed`() = runTest {
        val selection = opening()
        val resolved = other.copy(status = EventStatus.Resolved)
        answer(detail(resolved))
        selection.upsert(resolved)
        runCurrent()
        release(other)
        assertEquals(DetailState.Loaded(detail(resolved)), selection.shown.detail)
    }

    /** TalkBack goes to its title, because the row it was on is gone. A tapped marker's title is not read out. */
    @Test
    fun `the title of a report opened from a link is focused once`() = runTest {
        val selection = opening()
        assertFalse(selection.shown.focusTitle)
        release(other)
        assertTrue(selection.shown.focusTitle)
        selection.titleFocused(mine.id) // a late call for the report before
        assertTrue(selection.shown.focusTitle)
        selection.titleFocused(other.id)
        assertFalse(selection.shown.focusTitle)
        selection.upsert(other)
        runCurrent()
        assertFalse(selection.shown.focusTitle)
    }
}
