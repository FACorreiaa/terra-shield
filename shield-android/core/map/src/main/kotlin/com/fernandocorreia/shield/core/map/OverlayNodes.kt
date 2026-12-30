package com.fernandocorreia.shield.core.map

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect

/** Where a placed thing is on the resting map: the middle of its copy nearest to the view's. */
internal data class OnScreen(val thing: Placed, val at: Offset)

/** More would take too long to swipe through, and to lay out. */
private const val MOST_NODES = 50

/**
 * What TalkBack reads, in this order: the most severe first, then from the top down. [free] is what no panel covers. The
 * selected one is always there.
 */
internal fun overlayNodes(shown: List<OnScreen>, free: Rect): List<OnScreen> =
    shown
        .filter { free.contains(it.at) }
        .sortedWith(compareByDescending<OnScreen> { it.thing.isSelected }.thenByDescending { it.thing.severity })
        .take(MOST_NODES)
        .sortedWith(compareByDescending<OnScreen> { it.thing.severity }.thenBy { it.at.y })
