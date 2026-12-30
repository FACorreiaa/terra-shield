package com.fernandocorreia.shield.core.map

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/**
 * The new markers that the overlay animates in. Until one has arrived, the map leaves its own out; for a moment after,
 * both draw it, so that the hand-over shows no gap. Known by [Placed.key].
 */
internal class Arrivals {
    /** What the overlay draws. */
    var shown: Set<String> by mutableStateOf(emptySet())
        private set

    /** What has arrived and is still announced: it doesn't arrive twice. */
    private var whole = emptySet<String>()

    /** What the map must not draw yet. */
    val hidden: Set<String>
        get() = shown - whole

    /** [announced] are the events that came in live, [placed] everything on the map. */
    fun update(announced: Set<String>, placed: Set<String>, animated: Boolean) {
        val new = if (animated) (announced intersect placed) - whole - shown else emptySet()
        shown = (shown intersect placed) + new.take(MOST - shown.size.coerceAtMost(MOST))
        // One over the limit, or without animations, is simply there.
        whole = (whole intersect (announced + shown)) + (announced - shown)
    }

    /** Its animation has ended. */
    fun arrived(key: String) {
        whole = whole + key
    }

    /** The map has drawn it by now. */
    fun handedOver(key: String) {
        shown = shown - key
    }

    /** The map moves, and nothing over it can follow. */
    fun cutShort() {
        whole = whole + shown
        shown = emptySet()
    }

    private companion object {
        const val MOST = 20
    }
}
