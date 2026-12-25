package com.fernandocorreia.shield.core.model

import kotlin.time.Duration

/** Why something didn't load, in words for the person. */
public sealed interface LoadFailure {
    public val message: String

    public data object Offline : LoadFailure {
        override val message: String = "You’re offline."
    }

    /** The network works, but our API can't be reached or answered with an error. */
    public data class Unreachable(override val message: String) : LoadFailure

    /** The server asked for fewer requests: every request waits, not only the one refused. */
    public data class RateLimited(val retryAfter: Duration?) : LoadFailure {
        override val message: String
            get() {
                val again = retryAfter?.let { "in ${it.inWholeSeconds} s" } ?: "shortly"
                return "Evenwatch is getting too many requests from this network. Try again $again."
            }
    }
}

public sealed interface Outcome<out T> {
    public data class Ok<T>(val value: T) : Outcome<T>

    public data class Failed(val failure: LoadFailure) : Outcome<Nothing>
}
