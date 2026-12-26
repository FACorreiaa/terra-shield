package com.fernandocorreia.shield.core.model

import kotlin.time.Duration.Companion.seconds
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class LoadFailureTest {
    @Test
    fun `failures are worded for the person`() {
        assertEquals("You’re offline.", LoadFailure.Offline.message)
        assertEquals("a reason", LoadFailure.Unreachable("a reason").message)
        val limited = "Evenwatch is getting too many requests from this network."
        assertEquals("$limited Try again in 7 s.", LoadFailure.RateLimited(7.seconds).message)
        assertEquals("$limited Try again shortly.", LoadFailure.RateLimited(null).message)
    }
}
