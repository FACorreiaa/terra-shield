package com.fernandocorreia.shield.core.map

import android.graphics.PointF
import android.graphics.RectF
import android.os.ParcelFileDescriptor
import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardType
import kotlin.math.abs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.maplibre.android.camera.CameraUpdateFactory
import org.maplibre.android.geometry.LatLng

/** Markers, taps and the camera on the real map. */
@RunWith(AndroidJUnit4::class)
class MarkerLayerTest {
    @get:Rule val rule = createAndroidComposeRule<ComponentActivity>()

    private lateinit var host: MapHost
    private var content by mutableStateOf(MapContent())
    private var insets by mutableStateOf(MapInsets())
    private val events = mutableListOf<MapEvent>()

    private val density
        get() = rule.activity.resources.displayMetrics.density

    private val viewports
        get() = onMain { events.filterIsInstance<MapEvent.ViewportChanged>() }

    @Before
    fun showTheMap() {
        onMain {
            host = MapHost(rule.activity)
            rule.activity.lifecycle.addObserver(host)
        }
        rule.setContent { host.Content(content, insets, { events += it }, Modifier.fillMaxSize()) }
        rule.waitUntil(START) { onMain { host.ready } && viewports.isNotEmpty() }
    }

    private fun <T> onMain(read: () -> T): T = rule.runOnUiThread(read)

    private fun shell(command: String) {
        val output = InstrumentationRegistry.getInstrumentation().uiAutomation.executeShellCommand(command)
        ParcelFileDescriptor.AutoCloseInputStream(output).use { it.readBytes() }
    }

    /** Jumps there, waits for the rest that follows and forgets the events so far. */
    private fun moveTo(latitude: Double, longitude: Double, zoom: Double) {
        val before = viewports.size
        onMain { host.map?.moveCamera(CameraUpdateFactory.newLatLngZoom(LatLng(latitude, longitude), zoom)) }
        rule.waitUntil(WAIT) { viewports.size > before }
        onMain { events.clear() }
    }

    /** The place this many dp right of the middle of the map. */
    private fun rightOfMiddle(dp: Float): Coordinate = onMain {
        val view = host.view
        val at = PointF(view.width / 2f + dp * density, view.height / 2f)
        checkNotNull(host.map).projection.fromScreenLocation(at).let { Coordinate(it.latitude, it.longitude) }
    }

    private fun show(new: MapContent) {
        content = new
        rule.waitUntil(WAIT) { onMain { host.markers?.placed.orEmpty().isNotEmpty() } }
    }

    /** Taps this many dp right of the middle of the map and says what the map made of it. */
    private fun tap(dp: Float): MapEvent {
        val at = onMain {
            val corner = IntArray(2).also(host.view::getLocationOnScreen)
            corner[0] + host.view.width / 2f + dp * density to corner[1] + host.view.height / 2f
        }
        onMain { events.clear() }
        shell("input tap ${at.first} ${at.second}")
        rule.waitUntil(WAIT) { onMain { events.isNotEmpty() } }
        return onMain { events.single() }
    }

    @Test
    fun aTapBesideAMarkerOpensItAndOneFarOffDoesNot() {
        moveTo(0.0, 0.0, NEAR)
        val (latitude, longitude) = rightOfMiddle(0f)
        show(MapContent(listOf(marker(1, latitude, longitude))))
        assertEquals(MapEvent.EventTapped(id(1)), tap(20f))
        assertEquals(MapEvent.EmptyTapped, tap(60f))
    }

    @Test
    fun aTapBetweenTwoOpensTheNearer() {
        moveTo(0.0, 0.0, NEAR)
        val left = rightOfMiddle(-10f)
        val right = rightOfMiddle(18f)
        // Ash joins no cluster and never gives way, so both are drawn this close together.
        val markers =
            listOf(
                marker(1, left.latitude, left.longitude),
                marker(2, right.latitude, right.longitude, type = HazardType.VolcanicAsh),
            )
        show(MapContent(markers))
        assertEquals(2, onMain { host.markers?.placed?.size })
        assertEquals(MapEvent.EventTapped(id(1)), tap(0f))
        assertEquals(MapEvent.EventTapped(id(2)), tap(8f))
    }

    @Test
    fun aTapOnAClusterSaysWhichOne() {
        moveTo(0.0, 0.0, FAR)
        val cluster = serverCluster(40, 0.0, 0.0)
        show(MapContent(clusters = listOf(cluster), clusterLabel = LABELS))
        assertEquals(MapEvent.ServerClusterTapped(cluster), tap(0f))
    }

    @Test
    fun aTapOnAClusterOfOursSaysWhatIsInIt() {
        moveTo(0.0, 0.0, NEAR)
        val (latitude, longitude) = rightOfMiddle(0f)
        show(MapContent(listOf(marker(1, latitude, longitude), marker(2, latitude, longitude)), clusterLabel = LABELS))
        assertEquals(MapEvent.ClusterTapped(listOf(id(1), id(2))), tap(0f))
    }

    @Test
    fun onlyTheNewestContentIsDrawnAfterAMove() {
        val missing = mutableListOf<String>()
        onMain { host.mapView.addOnStyleImageMissingListener { missing += it } }
        moveTo(0.0, 0.0, FAR)
        fun many(from: Int) =
            MapContent(
                (0 until 500).map { marker(from + it, it / 25 * 4.0 - 40, it % 25 * 4.0 - 50) },
                clusterLabel = LABELS,
            )
        show(many(from = 0))
        onMain { host.map?.animateCamera(CameraUpdateFactory.newLatLngZoom(LatLng(5.0, 5.0), 5.0), 1_500) }
        rule.waitUntil(WAIT) { onMain { host.camera.moving } }
        content = many(from = 1_000)
        rule.waitUntil(WAIT) { onMain { !host.camera.moving } && shown().isNotEmpty() && shown().all { it >= 1_000 } }

        val drawn = { onMain { host.markers?.placed.orEmpty().map { it.key }.toSet() } }
        var rendered = emptySet<String?>()
        rule.waitUntil(WAIT) {
            rendered = rendered()
            rendered.isNotEmpty() && drawn().containsAll(rendered)
        }
        assertEquals(emptyList<String>(), missing)
    }

    /** The numbers of all events on the map, those in clusters too. */
    private fun shown(): List<Long> = onMain {
        host.markers
            ?.placed
            .orEmpty()
            .flatMap { thing ->
                when (val tap = thing.tap) {
                    is MapEvent.EventTapped -> listOf(tap.id)
                    is MapEvent.ClusterTapped -> tap.ids
                    else -> emptyList()
                }
            }
            .map { it.leastSignificantBits }
    }

    private fun rendered(): Set<String?> = onMain {
        val whole = RectF(0f, 0f, host.view.width.toFloat(), host.view.height.toFloat())
        host.map?.queryRenderedFeatures(whole, MarkerLayer.ID).orEmpty().map { it.id() }.toSet()
    }

    @Test
    fun aSheetThatOpensLoadsNothingAndOneThatClosesAfterAMoveDoes() {
        moveTo(20.0, 10.0, NEAR)
        val tall = onMain { host.view.height * 6 / 10 }
        insets = MapInsets(bottom = tall)
        rule.waitUntil(WAIT) { onMain { host.map?.cameraPosition?.padding?.get(3) ?: 0.0 } > 0 }
        Thread.sleep(500)
        assertEquals(emptyList<MapEvent>(), viewports)

        moveTo(30.0, 30.0, NEAR)
        insets = MapInsets()
        rule.waitUntil(WAIT) { viewports.isNotEmpty() }
        Thread.sleep(500)
        assertEquals(1, viewports.size)
    }

    @Test
    fun aFrameAcrossTheDateLineIsCentredThereInWhatIsFree() {
        insets = MapInsets(bottom = onMain { host.view.height / 2 })
        val box = GeoBox(170.0, -20.0, -170.0, 0.0)
        // While another move is on its way: the frame waits for its end.
        onMain { host.map?.animateCamera(CameraUpdateFactory.newLatLngZoom(LatLng(40.0, 40.0), 4.0), 1_000) }
        rule.waitUntil(WAIT) { onMain { host.camera.moving } }
        onMain { host.frame(box) }
        rule.waitUntil(WAIT) { abs(checkNotNull(onMain { host.center }).longitude) > 179.9 }
        rule.waitUntil(WAIT) { onMain { !host.camera.moving } }

        assertEquals(180.0, abs(checkNotNull(onMain { host.center }).longitude), 0.01)
        val (top, bottom) =
            onMain {
                val projection = checkNotNull(host.map).projection
                projection.toScreenLocation(LatLng(0.0, 180.0)).y to projection.toScreenLocation(LatLng(-20.0, 180.0)).y
            }
        val free = onMain { host.view.height / 2 }
        assertTrue("from $top to $bottom of $free", top >= -1 && bottom <= free + 1)
    }

    @Test
    fun theWorldIsTheViewThatTheMapOpensWith() {
        val opening = checkNotNull(onMain { host.center })
        assertEquals(10.0, opening.longitude, 0.01)
        moveTo(-17.0, 178.0, 4.0)
        repeat(2) {
            onMain { events.clear() }
            onMain { host.frame(GeoBox.World) }
            rule.waitUntil(WAIT) { viewports.isNotEmpty() }
            val end = checkNotNull(onMain { host.center })
            assertEquals(opening.longitude, end.longitude, 0.01)
            assertEquals(opening.latitude, end.latitude, 0.01)
        }
    }

    private companion object {
        const val START = 20_000L
        const val WAIT = 10_000L
        const val NEAR = 8.0
        const val FAR = 2.0
    }
}
