package com.fernandocorreia.shield.core.model

import kotlin.time.Duration.Companion.seconds
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class EventDetailTest {
    private fun words(changes: String) = EventRevision(DETAIL_NOW, Change.parse(json(changes))).words

    @Test
    fun `a severity change names both levels`() =
        assertEquals("Severity Moderate → Severe", words("""{"severity": {"from": "moderate", "to": "severe"}}"""))

    @Test
    fun `other changes follow in reading order`() {
        assertEquals(
            "Severity Minor → Severe · area updated",
            words("""{"geometry": {"changed": true}, "severity": {"from": "minor", "to": "severe"}}"""),
        )
        assertEquals(
            "Source now says “48484 ha” · area updated",
            words("""{"geometry": {"changed": true}, "sourceSeverity": {"from": "48470 ha", "to": "48484 ha"}}"""),
        )
        assertEquals(
            "Resolved",
            words(
                """{"status": {"from": "active", "to": "resolved"},
                    "endedAt": {"from": null, "to": "2026-11-19T10:09:07Z"}}"""
            ),
        )
    }

    @Test
    fun `a severity without its old level says where it is now`() =
        assertEquals("Severity now Minor", words("""{"severity": {"from": null, "to": "minor"}}"""))

    @Test
    fun `the rest of the words`() {
        assertEquals("Active again", words("""{"status": {"from": "resolved", "to": "active"}}"""))
        assertEquals("Source severity cleared", words("""{"sourceSeverity": {"from": "Orange", "to": null}}"""))
        assertEquals("End time removed", words("""{"endedAt": {"from": "2026-11-19T10:09:07Z", "to": null}}"""))
        assertEquals("End time updated", words("""{"endedAt": {"from": null, "to": "2026-11-19T10:09:07.5Z"}}"""))
    }

    @Test
    fun `what can't be read is dropped, never guessed at`() =
        assertEquals(
            "Updated",
            words("""{"severity": {"from": "minor", "to": "awful"}, "geometry": {"changed": false}, "new": 1}"""),
        )

    @Test
    fun `the timeline leaves out renames and empty revisions`() {
        val event = detailEvent()
        val changes = listOf("""{"title": {"from": "a", "to": "b"}}""", "{}", """{"geometry": {"changed": true}}""")
        val revisions = changes.mapIndexed { i, text ->
            EventRevision(DETAIL_NOW - (60 * i).seconds, Change.parse(json(text)))
        }
        val detail = EventDetail(event, EventGeometry.Point(event.centroid), revisions = revisions)
        assertEquals(listOf("Area updated"), detail.timeline.map { it.words })
    }
}
