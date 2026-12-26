package com.fernandocorreia.shield.core.model

import com.fernandocorreia.shield.core.model.StreamOutput.Cursor
import com.fernandocorreia.shield.core.model.StreamOutput.Message
import java.io.IOException
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows

class EventStreamDecoderTest {
    private fun decode(text: String, decoder: EventStreamDecoder = EventStreamDecoder()): List<StreamOutput> =
        text.toByteArray().toList().mapNotNull(decoder::feed)

    @Test
    fun `id only block is a cursor`() {
        assertEquals(listOf(Cursor("42")), decode("id: 42\n\n"))
    }

    @Test
    fun `a repeated heartbeat is reported again`() {
        assertEquals(listOf(Cursor("42"), Cursor("42")), decode("id: 42\n\nid: 42\n\n"))
    }

    @Test
    fun `message carries the last id`() {
        assertEquals(
            listOf(Message("7", "event.updated", "{}"), Message("7", "message", "x")),
            decode("id: 7\nevent: event.updated\ndata: {}\n\ndata: x\n\n"),
        )
    }

    @Test
    fun `crlf, cr and lf all end lines`() {
        val lf = "id: 7\nevent: event.updated\ndata: {}\n\nid: 8\n\n"
        val expected = listOf(Message("7", "event.updated", "{}"), Cursor("8"))
        assertEquals(expected, decode(lf))
        assertEquals(expected, decode(lf.replace("\n", "\r\n")))
        assertEquals(expected, decode(lf.replace("\n", "\r")))
    }

    @Test
    fun `several data lines join with a newline`() {
        assertEquals(listOf(Message(null, "message", "a\nb")), decode("data: a\ndata: b\n\n"))
    }

    @Test
    fun `comments and unknown fields are skipped`() {
        assertEquals(emptyList<StreamOutput>(), decode(": hi\nfoo: bar\n\n"))
    }

    @Test
    fun `split characters survive`() {
        assertEquals(listOf(Message(null, "message", "São Tomé")), decode("data: São Tomé\n\n"))
    }

    @Test
    fun `an unfinished block is dropped`() {
        assertEquals(emptyList<StreamOutput>(), decode("event: x\ndata: half"))
    }

    @Test
    fun `a cut stream leaves the cursor at the last complete block`() {
        val decoder = EventStreamDecoder()
        assertEquals(listOf(Cursor("42")), decode("id: 42\n\nid: 43\nevent: x\ndata: half", decoder))
        assertEquals("42", decoder.lastEventId)
    }

    @Test
    fun `a stream cut inside a character sends nothing`() {
        val decoder = EventStreamDecoder("41")
        val cut = "id: 42\ndata: São".toByteArray().dropLast(2) // ends on the first of the two bytes of "ã"
        assertEquals(emptyList<StreamOutput>(), cut.mapNotNull(decoder::feed))
        assertEquals("41", decoder.lastEventId)
    }

    @Test
    fun `an empty id resets the cursor and one with NUL is ignored`() {
        val decoder = EventStreamDecoder("41")
        assertEquals("41", decoder.lastEventId)
        assertEquals(listOf(Cursor("41")), decode("id: 4\u00002\n\n", decoder))
        assertEquals(emptyList<StreamOutput>(), decode("id:\n\n", decoder))
        assertNull(decoder.lastEventId)
    }

    /** Not our server, or a broken one: the app must not keep reading into memory for ever. */
    @Test
    fun `a block without an end is given up`() {
        val decoder = EventStreamDecoder()
        assertThrows<IOException> { repeat(LIMIT + 1) { decoder.feed('x'.code.toByte()) } }
        assertThrows<IOException> { decode("data: xxxxxxx\n".repeat(LIMIT / 10)) }
    }

    @Test
    fun `the limit is on one block, not on the stream`() {
        val block = "data: " + "x".repeat(LIMIT / 2) + "\n\n"
        assertEquals(3, decode(block.repeat(3)).size)
    }

    private companion object {
        const val LIMIT = 1024 * 1024
    }
}
