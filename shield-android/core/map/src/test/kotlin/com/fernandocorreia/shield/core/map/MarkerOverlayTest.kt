package com.fernandocorreia.shield.core.map

import android.graphics.BitmapFactory
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.model.Severity
import com.github.takahirom.roborazzi.ExperimentalRoborazziApi
import com.github.takahirom.roborazzi.RoborazziOptions
import com.github.takahirom.roborazzi.RoborazziTaskType
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private const val SIDE = 200

/** On a screen with one pixel per dp. */
@RunWith(AndroidJUnit4::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(qualifiers = "w200dp-h200dp-mdpi")
class MarkerOverlayTest {
    @get:Rule val compose = createComposeRule()

    private val told = mutableListOf<String>()
    private val events = mutableListOf<MapEvent>()
    private var shown by mutableStateOf(emptyList<OnScreen>())
    private var arriving by mutableStateOf(emptySet<String>())

    private fun event(number: Int, severity: Severity, selected: Boolean = false): OnScreen {
        val content = MapContent(listOf(marker(number, 0.0, 0.0, severity)), selectedId = id(number).takeIf { selected })
        return OnScreen(place(content, 2.0).single(), Offset(SIDE / 2f, SIDE / 2f))
    }

    private fun show(marker: OnScreen, arrives: Boolean = false, animated: Boolean = true) {
        compose.mainClock.autoAdvance = false
        shown = listOf(marker)
        if (arrives) arriving = setOf(marker.thing.key)
        compose.setContent {
            Box(Modifier.size(SIDE.dp).background(Color.Black)) {
                MarkerOverlay(
                    shown,
                    arriving,
                    free = Rect(0f, 0f, SIDE.toFloat(), SIDE.toFloat()),
                    animated = animated,
                    arrivals = ArrivalEvents({ told += "arrived $it" }, { told += "handed over $it" }),
                    onEvent = { events += it },
                )
            }
        }
        compose.mainClock.advanceTimeByFrame()
    }

    /** How wide the drawing is, and its brightest red. */
    @OptIn(ExperimentalRoborazziApi::class)
    private fun drawn(): Pair<Int, Int> {
        val file = File.createTempFile("overlay", ".png")
        try {
            val options = RoborazziOptions(taskType = RoborazziTaskType.Record)
            compose.onRoot().captureRoboImage(file, roborazziOptions = options)
            val image = BitmapFactory.decodeFile(file.path)
            val reds = (0 until image.width).map { x -> (0 until image.height).maxOf { y -> image.getPixel(x, y) shr 16 and 0xFF } }
            val columns = reds.indices.filter { reds[it] > 8 }
            return (if (columns.isEmpty()) 0 else columns.last() - columns.first() + 1) to reds.max()
        } finally {
            file.delete()
        }
    }

    @Test
    fun anArrivalFadesAndGrowsAndThenLeavesTheMarkerToTheMap() {
        val marker = event(1, Severity.Severe)
        show(marker, arrives = true)
        assertEquals("nothing yet", 0, drawn().first)
        compose.mainClock.advanceTimeBy(100)
        val (early, faint) = drawn()
        compose.mainClock.advanceTimeBy(250)
        val (late, bright) = drawn()
        assertTrue("$early then $late wide", early in 1 until late)
        assertTrue("$faint then $bright", faint < bright)
        assertEquals(emptyList<String>(), told)

        compose.mainClock.advanceTimeBy(100)
        assertEquals(listOf("arrived ${marker.thing.key}"), told)
        compose.mainClock.advanceTimeBy(400)
        assertEquals("handed over ${marker.thing.key}", told.last())
    }

    @Test
    fun theRingOfAnExtremeEventGrowsAndFadesAndStartsAgain() {
        show(event(1, Severity.Extreme))
        compose.mainClock.advanceTimeBy(200)
        val (early, bright) = drawn()
        compose.mainClock.advanceTimeBy(700)
        val (late, faint) = drawn()
        assertTrue("$early then $late wide", early < late)
        assertTrue("$bright then $faint", bright > faint)
        assertTrue("never more than 1.9 times 36 dp: $late", late <= 72)
        compose.mainClock.advanceTimeBy(1_100)
        assertTrue("again from the start", drawn().first < late)
    }

    @Test
    fun onlyExtremeEventsHaveARing() {
        show(event(1, Severity.Severe))
        compose.mainClock.advanceTimeBy(600)
        assertEquals(0, drawn().first)
    }

    @Test
    fun withoutAnimationsNothingMoves() {
        show(event(1, Severity.Extreme), animated = false)
        compose.mainClock.advanceTimeBy(600)
        assertEquals("the map's own marker has the still rings", 0, drawn().first)
    }

    @Test
    fun aNodeSaysAndOpensItsMarker() {
        show(event(1, Severity.Severe, selected = true))
        val node = compose.onNodeWithContentDescription("event 1")
        node.assertIsSelected()
        node.performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(listOf<MapEvent>(MapEvent.EventTapped(id(1))), events)
    }

    @Test
    fun aMovingMapHasNothingOverIt() {
        show(event(1, Severity.Extreme))
        shown = emptyList()
        compose.mainClock.advanceTimeBy(500)
        compose.onAllNodes(hasClickAction()).assertCountEquals(0)
        assertEquals(0, drawn().first)
    }
}
