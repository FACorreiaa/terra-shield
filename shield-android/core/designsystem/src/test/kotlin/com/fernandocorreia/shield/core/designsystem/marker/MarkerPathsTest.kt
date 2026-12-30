package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.unit.dp
import com.fernandocorreia.shield.core.designsystem.SeverityShape
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.SeverityShare
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

/** The numbers are what the web's `markerSvg` and `clusterArcs` write, less the web's margin of 6. */
class MarkerPathsTest {
    private fun assertCorners(expected: List<Pair<Float, Float>>, actual: List<Offset>) {
        assertEquals(expected.size, actual.size)
        expected.zip(actual).forEach { (point, corner) ->
            assertEquals(point.first, corner.x, 0.01f)
            assertEquals(point.second, corner.y, 0.01f)
        }
    }

    @Test
    fun `a diamond has the web's corners`() =
        assertCorners(
            listOf(14f to 0.5f, 27.5f to 14f, 14f to 27.5f, 0.5f to 14f),
            SeverityShape.Diamond.corners(28f),
        )

    @Test
    fun `a triangle has the web's corners`() =
        assertCorners(listOf(16f to 0.5f, 31.5f to 29.64f, 0.5f to 29.64f), SeverityShape.Triangle.corners(32f))

    @Test
    fun `an octagon has the web's corners`() =
        assertCorners(
            listOf(
                10.75f to 0.5f,
                25.25f to 0.5f,
                35.5f to 10.75f,
                35.5f to 25.25f,
                25.25f to 35.5f,
                10.75f to 35.5f,
                0.5f to 25.25f,
                0.5f to 10.75f,
            ),
            SeverityShape.Octagon.corners(36f),
        )

    @Test
    fun `a circle has the web's radius, and its ring inside too`() {
        assertEquals(emptyList<Offset>(), SeverityShape.Circle.corners(22f))
        assertEquals(9.24f, circleRadius(22f), 0.01f)
        assertEquals(6.6f, circleRadius(16f), 0.01f)
    }

    private fun marker(severity: Severity, selected: Boolean = false, stillPulse: Boolean = false) =
        MarkerArt(HazardType.Flood, severity, EventKind.Observed, selected = selected, stillPulse = stillPulse)

    @Test
    fun `severity sets the size of the shape`() =
        listOf(22.4f, 28f, 32.2f, 36.4f).zip(Severity.entries).forEach { (side, severity) ->
            assertEquals(side, severity.side.value, 0.01f)
        }

    @Test
    fun `the picture has room for what lies around the shape`() {
        assertEquals(28.dp + 16.dp, marker(Severity.Moderate).size())
        assertEquals((28 * 1.15f).dp + 16.dp, marker(Severity.Moderate, selected = true).size())
        assertEquals(Severity.Extreme.side + 24.dp, marker(Severity.Extreme, stillPulse = true).size())
        // Only an extreme one pulses.
        assertEquals(28.dp + 16.dp, marker(Severity.Moderate, stillPulse = true).size())
    }

    @Test
    fun `a cluster's ring is split by severity, clockwise from the top`() {
        val shares = listOf(SeverityShare(Severity.Severe, 0.25), SeverityShare(Severity.Minor, 0.75))
        assertEquals(
            listOf(RingArc(Severity.Severe, -90f, 90f), RingArc(Severity.Minor, 0f, 270f)),
            ClusterArt(40, Severity.Severe, shares).arcs(),
        )
    }

    @Test
    fun `the shares fill the ring`() {
        val shares = Severity.entries.reversed().zip(listOf(1, 5, 9, 12)).map { (s, n) -> SeverityShare(s, n / 27.0) }
        assertEquals(360f, ClusterArt(27, Severity.Extreme, shares).arcs().map { it.sweep }.sum(), 0.01f)
    }

    /** The ring already says it. */
    @Test
    fun `one severity, or no split, draws no arc`() {
        assertEquals(emptyList<RingArc>(), ClusterArt(2, Severity.Minor, emptyList()).arcs())
        val one = listOf(SeverityShare(Severity.Minor, 1.0))
        assertEquals(emptyList<RingArc>(), ClusterArt(2, Severity.Minor, one).arcs())
    }

    @Test
    fun `counts are short, as on iPhone`() {
        val counts = listOf(2, 77, 999, 1_000, 1_240, 9_960, 12_345, 50_000, 999_700, 1_500_000)
        assertEquals(
            listOf("2", "77", "999", "1K", "1.2K", "10K", "12K", "50K", "1M", "1.5M"),
            counts.map(::shortCount),
        )
    }
}
