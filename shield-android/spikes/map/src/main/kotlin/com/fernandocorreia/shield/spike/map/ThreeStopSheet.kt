package com.fernandocorreia.shield.spike.map

import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.AnchoredDraggableDefaults
import androidx.compose.foundation.gestures.AnchoredDraggableState
import androidx.compose.foundation.gestures.DraggableAnchors
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.anchoredDraggable
import androidx.compose.foundation.gestures.animateTo
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import kotlin.math.abs
import kotlin.math.roundToInt

enum class SheetStop { Peek, Medium, Large }

/**
 * A sheet over the map with three stops: [peek] at its own height, half the screen, and under the status bar.
 * [onRest] gets the height it covers, in pixels, each time it comes to rest.
 */
@Composable
fun ThreeStopSheet(
    state: AnchoredDraggableState<SheetStop>,
    onRest: (SheetStop, Int) -> Unit,
    peek: @Composable () -> Unit,
    content: @Composable () -> Unit,
) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val density = LocalDensity.current
        val height = constraints.maxHeight
        val top = WindowInsets.statusBars.getTop(density)
        val bottom = WindowInsets.navigationBars.getBottom(density)
        var peekHeight by remember { mutableIntStateOf(0) }

        LaunchedEffect(height, top, bottom, peekHeight) {
            if (peekHeight == 0) return@LaunchedEffect
            state.updateAnchors(
                DraggableAnchors {
                    SheetStop.Peek at (height - peekHeight - bottom).toFloat()
                    SheetStop.Medium at height / 2f
                    SheetStop.Large at top.toFloat()
                }
            )
            snapshotFlow { state.settledValue }
                .collect { onRest(it, height - state.anchors.positionOf(it).roundToInt()) }
        }

        Column(
            Modifier.offset { IntOffset(0, if (state.offset.isNaN()) height else state.offset.roundToInt()) }
                .fillMaxWidth()
                .height(with(density) { (height - top).toDp() })
                .clip(RoundedCornerShape(topStart = 20.dp, topEnd = 20.dp))
                .background(PanelColor)
                .testTag("sheet")
                .nestedScroll(remember(state) { SheetScroll(state) })
                .anchoredDraggable(
                    state,
                    Orientation.Vertical,
                    flingBehavior = AnchoredDraggableDefaults.flingBehavior(state, animationSpec = spring()),
                )
        ) {
            Box(Modifier.onSizeChanged { peekHeight = it.height }) { peek() }
            content()
        }
    }
}

/** The sheet moves first on the way up, and on the way down once the list is at its top. */
private class SheetScroll(private val state: AnchoredDraggableState<SheetStop>) : NestedScrollConnection {
    override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset =
        if (available.y < 0 && source == NestedScrollSource.UserInput) drag(available.y) else Offset.Zero

    override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset =
        if (available.y > 0 && source == NestedScrollSource.UserInput) drag(available.y) else Offset.Zero

    override suspend fun onPreFling(available: Velocity): Velocity =
        if (atRest()) Velocity.Zero else available.also { rest(it.y) }

    private fun drag(delta: Float) = Offset(0f, state.dispatchRawDelta(delta))

    private fun atRest() = SheetStop.entries.any { abs(state.anchors.positionOf(it) - state.requireOffset()) < 1 }

    private suspend fun rest(velocity: Float) {
        val offset = state.requireOffset()
        val target =
            if (abs(velocity) > FLING) state.anchors.closestAnchor(offset, searchUpwards = velocity > 0)
            else state.anchors.closestAnchor(offset)
        state.animateTo(target ?: state.settledValue)
    }
}

private const val FLING = 400f
internal val PanelColor = Color(0xFF121821)
