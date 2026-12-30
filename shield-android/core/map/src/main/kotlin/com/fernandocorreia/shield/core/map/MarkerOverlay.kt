package com.fernandocorreia.shield.core.map

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.isTraversalGroup
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.traversalIndex
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.round
import com.fernandocorreia.shield.core.designsystem.ShieldMotion
import com.fernandocorreia.shield.core.designsystem.marker.HazardMarker
import com.fernandocorreia.shield.core.designsystem.marker.MarkerArt
import com.fernandocorreia.shield.core.designsystem.marker.drawPulse
import com.fernandocorreia.shield.core.designsystem.marker.pulses
import kotlinx.coroutines.delay

private val NODE = 48.dp
private const val ARRIVAL_SCALE = 0.6f

/** Both the overlay and the map draw a marker for this long, so that the hand-over shows no gap. */
private const val HAND_OVER_MS = 300L

/** What an arrival tells the map, with its key. */
internal class ArrivalEvents(val onArrived: (String) -> Unit, val onHandedOver: (String) -> Unit)

/**
 * What the map itself can't draw or say, over the resting map: arrivals, the pulse of extreme events, and TalkBack's
 * nodes. It takes no touches: the map does. [free] is what no panel covers.
 */
@Composable
internal fun MarkerOverlay(
    shown: List<OnScreen>,
    arriving: Set<String>,
    free: Rect,
    animated: Boolean,
    arrivals: ArrivalEvents,
    onEvent: (MapEvent) -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(modifier.fillMaxSize()) {
        if (animated) Pulses(shown.filter { it.thing.key !in arriving })
        shown.forEach { marker ->
            val picture = marker.thing.picture
            if (marker.thing.key in arriving && picture is Picture.Marker) {
                key(marker.thing.key) { Arrival(marker, picture.art, arrivals) }
            }
        }
        Nodes(remember(shown, free) { overlayNodes(shown, free) }, onEvent)
    }
}

/** One slow ring around each extreme event (DESIGN.md §13). */
@Composable
private fun Pulses(shown: List<OnScreen>) {
    val pulsing =
        remember(shown) {
            shown.mapNotNull { marker ->
                (marker.thing.picture as? Picture.Marker)?.art?.takeIf { it.pulses }?.let { it to marker.at }
            }
        }
    if (pulsing.isEmpty()) return
    val progress by
        rememberInfiniteTransition(label = "pulse")
            .animateFloat(
                initialValue = 0f,
                targetValue = 1f,
                animationSpec =
                    infiniteRepeatable(
                        tween(ShieldMotion.extremePulse, easing = LinearOutSlowInEasing),
                        RepeatMode.Restart,
                    ),
                label = "pulse",
            )
    Canvas(Modifier.fillMaxSize()) { pulsing.forEach { (art, at) -> drawPulse(art, at, progress) } }
}

@Composable
private fun Arrival(marker: OnScreen, art: MarkerArt, events: ArrivalEvents) {
    val progress = remember { Animatable(0f) }
    LaunchedEffect(Unit) {
        progress.animateTo(1f, tween(ShieldMotion.arrive))
        events.onArrived(marker.thing.key)
        delay(HAND_OVER_MS)
        events.onHandedOver(marker.thing.key)
    }
    HazardMarker(
        art,
        Modifier.centredAt(marker.at).graphicsLayer {
            val scale = ARRIVAL_SCALE + (1 - ARRIVAL_SCALE) * progress.value
            scaleX = scale
            scaleY = scale
            alpha = progress.value
        },
    )
}

@Composable
private fun Nodes(nodes: List<OnScreen>, onEvent: (MapEvent) -> Unit) {
    Box(Modifier.fillMaxSize().semantics { isTraversalGroup = true }) {
        nodes.forEachIndexed { index, (thing, at) ->
            key(thing.key) {
                Box(
                    Modifier.centredAt(at).size(NODE).semantics {
                        contentDescription = thing.label
                        role = Role.Button
                        selected = thing.isSelected
                        traversalIndex = index.toFloat()
                        onClick {
                            onEvent(thing.tap)
                            true
                        }
                    }
                )
            }
        }
    }
}

/** Puts the middle of what it holds [at] a pixel, even when that lies partly outside. */
private fun Modifier.centredAt(at: Offset) = layout { measurable, constraints ->
    val placeable = measurable.measure(constraints.copy(minWidth = 0, minHeight = 0))
    layout(placeable.width, placeable.height) {
        val corner = (at - Offset(placeable.width / 2f, placeable.height / 2f)).round()
        placeable.place(corner)
    }
}
