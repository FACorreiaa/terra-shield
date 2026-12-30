package com.fernandocorreia.shield.core.map

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import com.fernandocorreia.shield.core.model.Severity
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class OverlayNodesTest {
    private val free = Rect(0f, 0f, 400f, 600f)

    private fun event(number: Int, y: Float, severity: Severity = Severity.Minor, selected: Boolean = false) =
        OnScreen(
            place(MapContent(listOf(marker(number, 0.0, 0.0, severity)), selectedId = id(number).takeIf { selected }), 2.0)
                .single(),
            Offset(200f, y),
        )

    private fun labels(vararg shown: OnScreen) = overlayNodes(shown.toList(), free).map { it.thing.label }

    @Test
    fun `the most severe come first, then from the top down`() {
        val nodes =
            labels(event(1, 300f), event(2, 100f), event(3, 500f, Severity.Extreme), event(4, 200f, Severity.Severe))
        assertEquals(listOf("event 3", "event 4", "event 2", "event 1"), nodes)
    }

    @Test
    fun `a cluster counts by its most severe event`() {
        val content =
            MapContent(
                clusters = listOf(serverCluster(9, 0.0, 0.0, mapOf(Severity.Severe to 1, Severity.Minor to 8))),
                clusterLabel = LABELS,
            )
        val cluster = OnScreen(place(content, 2.0).single(), Offset(200f, 400f))
        val nodes = labels(event(1, 100f, Severity.Moderate), cluster, event(2, 300f, Severity.Extreme))
        assertEquals(listOf("event 2", "9 events, Severe", "event 1"), nodes)
    }

    @Test
    fun `of more than fifty the least severe are left out, but never the selected one`() {
        val many = (1..60).map { event(it, it.toFloat(), Severity.Severe) }
        val nodes = overlayNodes(many + event(99, 1f, selected = true), free)
        assertEquals(50, nodes.size)
        assertTrue(nodes.last().thing.isSelected)
    }

    @Test
    fun `what a panel covers is not read`() =
        assertEquals(listOf("event 1"), labels(event(1, 599f), event(2, 601f), event(3, 700f, selected = true)))
}
