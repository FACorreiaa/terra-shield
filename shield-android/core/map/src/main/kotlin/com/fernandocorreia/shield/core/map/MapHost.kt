package com.fernandocorreia.shield.core.map

import android.content.Context
import android.os.Bundle
import android.view.View
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import androidx.savedstate.SavedStateRegistryOwner
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.model.Coordinate
import org.maplibre.android.MapLibre
import org.maplibre.android.camera.CameraPosition
import org.maplibre.android.camera.CameraUpdateFactory
import org.maplibre.android.geometry.LatLng
import org.maplibre.android.maps.MapLibreMap
import org.maplibre.android.maps.MapLibreMapOptions
import org.maplibre.android.maps.MapView
import org.maplibre.android.maps.Style
import org.maplibre.android.offline.OfflineManager

/**
 * Owns the one map view, for as long as its activity lives. Make it on the main thread and add it to the activity's
 * lifecycle, which also brings back the camera after Android has stopped the app.
 */
public class MapHost(context: Context) : MapSurface, DefaultLifecycleObserver {
    /** The style is loaded and drawn. Tiles may still be on their way, or never come without a network. */
    public var ready: Boolean by mutableStateOf(false)
        private set

    private val errors = mutableListOf<String>()

    /** What MapLibre could not load, in its own words. */
    public val styleErrors: List<String>
        get() = errors.toList()

    internal val mapView: MapView

    public val view: View
        get() = mapView

    /** The middle of what the panels leave free. Null until MapLibre has made its map. */
    public val center: Coordinate?
        get() = map?.cameraPosition?.target?.let { Coordinate(it.latitude, it.longitude) }

    internal var map: MapLibreMap? = null
        private set

    internal var moving = false
        private set

    private var insets = MapInsets()

    /** Null until the first time: a restored camera brings back padding that nobody here asked for. */
    private var applied: MapInsets? = null

    init {
        MapLibre.getInstance(context) // before anything else of MapLibre's
        val options =
            MapLibreMapOptions.createFromAttributes(context)
                .camera(CameraPosition.Builder().target(START).zoom(START_ZOOM).build())
                .rotateGesturesEnabled(false)
                .tiltGesturesEnabled(false)
                .compassEnabled(false)
                .foregroundLoadColor(ShieldColors.canvas.toArgb()) // covers the map until it has drawn; pale by default
                .logoEnabled(false)
                .attributionEnabled(false) // the screen draws the credit, where no panel covers it
        mapView = MapView(context, options)
        mapView.importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        mapView.addOnDidFailLoadingMapListener { errors += it }
        val style = context.assets.open("basemap.json").bufferedReader().use { it.readText() }
        mapView.getMapAsync { map ->
            this.map = map
            map.addOnCameraMoveStartedListener { moving = true }
            map.addOnCameraIdleListener {
                moving = false
                applyInsets()
            }
            map.setStyle(Style.Builder().fromJson(style)) { ready = true }
            applyInsets()
        }
    }

    @Composable
    override fun Content(insets: MapInsets, modifier: Modifier) {
        AndroidView({ mapView }, modifier)
        SideEffect { setInsets(insets) }
    }

    internal fun setInsets(insets: MapInsets) {
        this.insets = insets
        applyInsets()
    }

    /**
     * Moves the map's centre to the middle of what the panels leave free, once any gesture or camera move has ended: in
     * the middle of one it would stop it short.
     */
    private fun applyInsets() {
        val map = map ?: return
        // Compared with what was asked, not with the camera's padding: that comes back rounded, so it would never
        // match,
        // and each move ends in another idle.
        if (moving || insets == applied) return
        applied = insets
        map.moveCamera(
            CameraUpdateFactory.paddingTo(
                insets.left.toDouble(),
                insets.top.toDouble(),
                insets.right.toDouble(),
                insets.bottom.toDouble(),
            )
        )
    }

    /** Forgets the tiles kept from earlier. For the test that opens the app as on a new phone without a network. */
    public fun clearTileCache(onDone: () -> Unit) {
        OfflineManager.getInstance(mapView.context)
            .clearAmbientCache(
                object : OfflineManager.FileSourceCallback {
                    override fun onSuccess() = onDone()

                    override fun onError(message: String) = error("The tile cache was not cleared: $message")
                }
            )
    }

    override fun onCreate(owner: LifecycleOwner) {
        val registry = (owner as? SavedStateRegistryOwner)?.savedStateRegistry
        mapView.onCreate(registry?.consumeRestoredStateForKey(SAVED))
        registry?.registerSavedStateProvider(SAVED) { Bundle().also(mapView::onSaveInstanceState) }
    }

    override fun onStart(owner: LifecycleOwner): Unit = mapView.onStart()

    override fun onResume(owner: LifecycleOwner): Unit = mapView.onResume()

    override fun onPause(owner: LifecycleOwner): Unit = mapView.onPause()

    override fun onStop(owner: LifecycleOwner): Unit = mapView.onStop()

    override fun onDestroy(owner: LifecycleOwner): Unit = mapView.onDestroy()

    private companion object {
        const val SAVED = "map"
        const val START_ZOOM = 1.0
        val START = LatLng(20.0, 0.0)
    }
}
