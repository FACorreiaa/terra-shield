package com.fernandocorreia.shield.core.map

import android.animation.ValueAnimator
import android.view.View
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.MapViewport
import org.maplibre.android.camera.CameraPosition
import org.maplibre.android.camera.CameraUpdateFactory
import org.maplibre.android.geometry.LatLng
import org.maplibre.android.maps.MapLibreMap

/**
 * Keeps the camera clear of the panels, moves it when asked, and says where it came to rest. Nothing here cuts a
 * gesture or another move short: it waits for its end. Main thread only.
 */
internal class MapCamera(
    private val view: View,
    private val onMove: () -> Unit,
    private val onRest: () -> Unit,
    private val onViewport: (MapViewport) -> Unit,
) {
    private class Frame(val box: GeoBox, val minimumSpan: Double)

    var moving = false
        private set

    private var map: MapLibreMap? = null
    private var insets = MapInsets()

    /** Null until the first time: a restored camera brings back padding that nobody here asked for. */
    private var applied: MapInsets? = null
    private var wanted: Frame? = null
    private var framing = false
    private var movedByInsets = false

    /** The box of the last viewport told. */
    private var told: GeoBox? = null

    init {
        view.addOnLayoutChangeListener { _, left, top, right, bottom, oldLeft, oldTop, oldRight, oldBottom ->
            // Not at once: MapLibre hears of the new size in the same round.
            if (right - left != oldRight - oldLeft || bottom - top != oldBottom - oldTop) view.post(::settle)
        }
    }

    fun attach(map: MapLibreMap) {
        this.map = map
        map.addOnCameraMoveStartedListener { reason ->
            moving = true
            if (reason == MapLibreMap.OnCameraMoveStartedListener.REASON_API_GESTURE) movedByInsets = false
            onMove()
        }
        map.addOnCameraIdleListener {
            moving = false
            settle()
        }
        settle()
    }

    fun setInsets(insets: MapInsets) {
        if (insets == this.insets && applied != null) return
        this.insets = insets
        settle()
    }

    fun frame(box: GeoBox, minimumSpan: Double) {
        wanted = Frame(box, minimumSpan)
        settle()
    }

    /** One step towards what is asked for. Each move ends in another idle, and so in the next step. */
    private fun settle() {
        val map = map ?: return
        val busy = moving || framing
        if (busy || !view.hasSize()) return
        val frame = wanted
        when {
            frame != null -> {
                wanted = null
                move(map, frame)
            }
            // Compared with what was asked, not with the camera's padding: that comes back rounded, so it would never
            // match.
            insets != applied -> applyInsets(map)
            else -> rest(map)
        }
    }

    /** Moves the map's centre to the middle of what the panels leave free. */
    private fun applyInsets(map: MapLibreMap) {
        applied = insets
        movedByInsets = true
        map.moveCamera(CameraUpdateFactory.paddingTo(insets.toPadding()))
        // Padding that was there already moves nothing, and no idle follows.
        view.post { if (movedByInsets && !moving) settle() }
    }

    private fun move(map: MapLibreMap, frame: Frame) {
        val density = view.resources.displayMetrics.density.toDouble()
        val camera =
            if (frame.box == GeoBox.World) OPENING
            else
                cameraFor(
                    frame.box,
                    frame.minimumSpan,
                    width = (view.width - insets.left - insets.right) / density,
                    height = (view.height - insets.top - insets.bottom) / density,
                )
        applied = insets
        movedByInsets = false
        val update =
            CameraUpdateFactory.newCameraPosition(
                CameraPosition.Builder()
                    .target(LatLng(camera.center.latitude, camera.center.longitude))
                    .zoom(camera.zoom)
                    .padding(insets.toPadding())
                    .build()
            )
        framing = true
        val end =
            object : MapLibreMap.CancelableCallback {
                override fun onCancel() = framed()

                override fun onFinish() = framed()
            }
        if (ValueAnimator.areAnimatorsEnabled()) map.animateCamera(update, end) else map.moveCamera(update, end)
    }

    private fun framed() {
        framing = false
        view.post(::settle)
    }

    private fun rest(map: MapLibreMap) {
        val byInsets = movedByInsets
        movedByInsets = false
        val edges = map.visibleEdges()
        val viewport = edges.viewport(map.cameraPosition.zoom)
        // What a panel uncovers may be loaded already. A panel that opens would otherwise load everything again.
        val free = edges.free(insets, view.width, view.height).viewport(map.cameraPosition.zoom).box
        if (!byInsets || told?.holds(free) != true) {
            told = viewport.box
            onViewport(viewport)
        }
        onRest()
    }

    private fun MapInsets.toPadding() =
        doubleArrayOf(left.toDouble(), top.toDouble(), right.toDouble(), bottom.toDouble())

    companion object {
        /** As near as shows the world from pole to pole: MapLibre holds the zoom there. Centred as on iPhone. */
        val OPENING = Camera(Coordinate(20.0, 10.0), zoom = 0.0)
    }
}

private fun View.hasSize() = width > 0 && height > 0

private fun MapLibreMap.visibleEdges(): VisibleEdges {
    val edges = DoubleArray(WEST + 1).also(projection::getVisibleCoordinateBounds)
    return VisibleEdges(north = edges[NORTH], east = edges[EAST], south = edges[SOUTH], west = edges[WEST])
}

/** Where MapLibre writes each edge. */
private const val NORTH = 0
private const val EAST = 1
private const val SOUTH = 2
private const val WEST = 3
