package com.fernandocorreia.shield.core.map

import android.content.ComponentCallbacks2
import android.content.Context
import android.content.res.Configuration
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
import com.fernandocorreia.shield.core.model.GeoBox
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import org.maplibre.android.MapLibre
import org.maplibre.android.camera.CameraPosition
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

    internal var markers: MarkerLayer? by mutableStateOf(null)
        private set

    internal val camera: MapCamera

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var content = MapContent()
    private var onEvent: (MapEvent) -> Unit = {}

    init {
        MapLibre.getInstance(context) // before anything else of MapLibre's
        val (start, startZoom) = MapCamera.OPENING
        val options =
            MapLibreMapOptions.createFromAttributes(context)
                .camera(
                    CameraPosition.Builder().target(LatLng(start.latitude, start.longitude)).zoom(startZoom).build()
                )
                .rotateGesturesEnabled(false)
                .tiltGesturesEnabled(false)
                .compassEnabled(false)
                .foregroundLoadColor(ShieldColors.canvas.toArgb()) // covers the map until it has drawn; pale by default
                .logoEnabled(false)
                .attributionEnabled(false) // the screen draws the credit, where no panel covers it
        mapView = MapView(context, options)
        mapView.importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        mapView.addOnDidFailLoadingMapListener { errors += it }
        camera =
            MapCamera(
                mapView,
                onMove = { markers?.cancel() },
                onRest = { markers?.show(content) },
                onViewport = { onEvent(MapEvent.ViewportChanged(it)) },
            )
        val style = context.assets.open("basemap.json").bufferedReader().use { it.readText() }
        mapView.getMapAsync { map ->
            this.map = map
            camera.attach(map)
            map.setStyle(Style.Builder().fromJson(style)) { addMarkers(context, map, it) }
        }
    }

    private fun addMarkers(context: Context, map: MapLibreMap, style: Style) {
        markers = MarkerLayer(context, scope, map, style).also { if (!camera.moving) it.show(content) }
        map.addOnMapClickListener { at ->
            markers?.let { onEvent(it.tapped(at)) }
            true
        }
        ready = true
    }

    @Composable
    override fun Content(content: MapContent, insets: MapInsets, onEvent: (MapEvent) -> Unit, modifier: Modifier) {
        AndroidView({ mapView }, modifier)
        SideEffect {
            this.onEvent = onEvent
            setContent(content)
            camera.setInsets(insets)
        }
    }

    private fun setContent(content: MapContent) {
        if (content == this.content) return
        this.content = content
        // A moving map shows it when it rests.
        if (!camera.moving) markers?.show(content)
    }

    override fun frame(box: GeoBox, minimumSpan: Double): Unit = camera.frame(box, minimumSpan)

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

    /** MapLibre doesn't listen itself. */
    private val memory =
        object : ComponentCallbacks2 {
            override fun onTrimMemory(level: Int) = mapView.onLowMemory()

            @Deprecated("Android calls onTrimMemory instead since version 14.")
            override fun onLowMemory() = mapView.onLowMemory()

            override fun onConfigurationChanged(newConfig: Configuration) = Unit
        }

    override fun onCreate(owner: LifecycleOwner) {
        val registry = (owner as? SavedStateRegistryOwner)?.savedStateRegistry
        mapView.onCreate(registry?.consumeRestoredStateForKey(SAVED))
        registry?.registerSavedStateProvider(SAVED) { Bundle().also(mapView::onSaveInstanceState) }
        mapView.context.applicationContext.registerComponentCallbacks(memory)
    }

    override fun onStart(owner: LifecycleOwner): Unit = mapView.onStart()

    override fun onResume(owner: LifecycleOwner): Unit = mapView.onResume()

    override fun onPause(owner: LifecycleOwner): Unit = mapView.onPause()

    override fun onStop(owner: LifecycleOwner): Unit = mapView.onStop()

    override fun onDestroy(owner: LifecycleOwner) {
        mapView.context.applicationContext.unregisterComponentCallbacks(memory)
        scope.cancel()
        mapView.onDestroy()
    }

    private companion object {
        const val SAVED = "map"
    }
}
