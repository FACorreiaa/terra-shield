package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.designsystem.ShieldSpace
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.SeverityShare
import com.fernandocorreia.shield.core.screenshot.ScreenshotHarness
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(AndroidJUnit4::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(qualifiers = "w480dp-h800dp-xhdpi")
class MarkerScreenshotTest {
    @get:Rule val compose = createComposeRule()

    private val shots = ScreenshotHarness(compose)

    @Composable
    private fun Sheet(content: @Composable () -> Unit) =
        Column(Modifier.background(ShieldColors.raised).padding(ShieldSpace.s2)) { content() }

    @Composable
    private fun Line(arts: List<MarkerArt>) =
        Row(verticalAlignment = Alignment.CenterVertically) { arts.forEach { HazardMarker(it) } }

    /** A row per kind: every severity, then stale, resolved and selected. */
    @Test
    fun severitiesByKind() {
        shots.show {
            Sheet {
                EventKind.entries.forEach { kind ->
                    val plain = Severity.entries.map { MarkerArt(HazardType.Earthquake, it, kind) }
                    val severe = plain[Severity.Severe.ordinal]
                    Line(
                        plain +
                            severe.copy(state = MarkerState.Stale) +
                            severe.copy(state = MarkerState.Resolved) +
                            severe.copy(selected = true)
                    )
                }
                Line(
                    Severity.entries.map {
                        MarkerArt(HazardType.Wildfire, it, EventKind.Observed, selected = true, stillPulse = true)
                    }
                )
            }
        }
        shots.capture("markers-by-kind")
    }

    @Test
    fun types() {
        shots.show {
            Sheet {
                FlowRow(maxItemsInEachRow = 8) {
                    HazardType.entries.forEach { HazardMarker(MarkerArt(it, Severity.Moderate, EventKind.Observed)) }
                }
            }
        }
        shots.capture("markers-by-type")
    }

    @Test
    fun clusters() {
        fun shares(vararg parts: Pair<Severity, Double>) = parts.map { (severity, share) ->
            SeverityShare(severity, share)
        }
        val one = shares(Severity.Minor to 1.0)
        val two = shares(Severity.Severe to 0.25, Severity.Minor to 0.75)
        val four =
            shares(
                Severity.Extreme to 0.05,
                Severity.Severe to 0.2,
                Severity.Moderate to 0.25,
                Severity.Minor to 0.5,
            )
        shots.show {
            Sheet {
                listOf(one, two, four).forEach { split ->
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(ShieldSpace.s2),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        listOf(2, 40, 1_000, 50_000).forEach { count ->
                            ClusterMarker(ClusterArt(count, split.first().severity, split))
                        }
                    }
                }
            }
        }
        shots.capture("clusters")
        shots.fontScale = 2f
        shots.capture("clusters-font-200")
    }
}
