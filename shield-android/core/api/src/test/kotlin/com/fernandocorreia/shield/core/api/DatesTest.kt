package com.fernandocorreia.shield.core.api

import java.time.Instant
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.JsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertThrows
import org.junit.jupiter.api.Test
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.CsvSource

/** Go writes a fraction only when there is one, with up to nine digits. */
class DatesTest {
    private fun read(text: String) = ApiJson.tolerant.decodeFromJsonElement(InstantSerializer, JsonPrimitive(text))

    @ParameterizedTest
    @CsvSource(
        "2026-11-16T13:26:00Z, 2026-11-16T13:26:00Z",
        "2026-11-16T13:26:00.5Z, 2026-11-16T13:26:00.500Z",
        "2026-11-16T13:26:00.123456789Z, 2026-11-16T13:26:00.123456789Z",
        "2026-11-16T14:26:00.123456789+01:00, 2026-11-16T13:26:00.123456789Z",
    )
    fun `every form Go writes is read`(text: String, expected: Instant) = assertEquals(expected, read(text))

    @Test
    fun `anything else fails`() {
        assertThrows(SerializationException::class.java) { read("yesterday") }
    }
}
