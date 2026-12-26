package com.fernandocorreia.shield.core.model

import java.io.IOException
import java.util.UUID
import kotlin.time.Duration

/** A change from the live stream (ADR 16). */
public sealed interface LiveChange {
    /** The event in its latest state. */
    public data class Upsert(val event: HazardEvent) : LiveChange

    /** Applied as an [Upsert]. Once the stream is live it is also news (DESIGN.md §10.1). */
    public data class Created(val event: HazardEvent) : LiveChange

    /** The source took it back. */
    public data class Removed(val id: UUID) : LiveChange

    /** We are too far behind: load the events again. */
    public data object Reset : LiveChange

    /** Caught up; what follows is live. */
    public data object Ready : LiveChange
}

/**
 * One step of the stream: a change, or only a new [cursor]. Resume with the last cursor seen. Compare cursors, never
 * count them: they have gaps.
 */
public data class LiveUpdate(val change: LiveChange?, val cursor: String?)

/** The stream refused us for now (429, 503). Try again after [retryAfter] and say nothing: polling still runs. */
public class StreamUnavailable(public val status: Int, public val retryAfter: Duration?) :
    IOException("The stream answered $status")

/** The server doesn't know the cursor it was given: connect again without one, and load the events again. */
public class CursorRefused : IOException("The stream refused its cursor")
