package com.fernandocorreia.shield.spike.map

import android.content.Context
import android.graphics.PointF
import android.graphics.RectF
import android.util.Log
import android.view.View
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import com.fernandocorreia.shield.spike.cluster.MapPoint
import com.fernandocorreia.shield.spike.cluster.MarkerCluster
import com.fernandocorreia.shield.spike.cluster.MarkerLayout
import com.fernandocorreia.shield.spike.cluster.layoutMarkers
import kotlin.math.hypot
import kotlin.time.Duration
import kotlin.time.measureTimedValue
import org.maplibre.android.MapLibre
import org.maplibre.android.camera.CameraPosition
import org.maplibre.android.camera.CameraUpdateFactory
import org.maplibre.android.geometry.LatLng
import org.maplibre.android.maps.MapLibreMap
import org.maplibre.android.maps.MapLibreMapOptions
import org.maplibre.android.maps.MapView
import org.maplibre.android.maps.RenderingStats
import org.maplibre.android.maps.Style
import org.maplibre.android.style.expressions.Expression.get
import org.maplibre.android.style.layers.PropertyFactory.iconAllowOverlap
import org.maplibre.android.style.layers.PropertyFactory.iconIgnorePlacement
import org.maplibre.android.style.layers.PropertyFactory.iconImage
import org.maplibre.android.style.layers.PropertyFactory.symbolSortKey
import org.maplibre.android.style.layers.SymbolLayer
import org.maplibre.android.style.sources.GeoJsonSource
import org.maplibre.geojson.Feature
import org.maplibre.geojson.FeatureCollection
import org.maplibre.geojson.Point

/** The pixels each side of the map that panels cover. */
data class MapInsets(val left: Int = 0, val top: Int = 0, val right: Int = 0, val bottom: Int = 0)

/** A marker on screen, at its position in the map view, in pixels. */
data class PlacedMarker(val point: MapPoint, val x: Float, val y: Float)

/** Owns the one map view, for as long as the activity lives. */
class MapHost(context: Context, private val points: List<MapPoint>, start: LatLng, zoom: Double) : DefaultLifecycleObserver {
    val view: MapView
    var map: MapLibreMap? = null
        private set

    var layout by mutableStateOf(MarkerLayout(emptyList(), emptyList(), emptyList()))
        private set

    /** Markers clear of the panels, most severe first. Empty while the map moves. */
    var onScreen by mutableStateOf(emptyList<PlacedMarker>())
        private set

    var selectedId by mutableStateOf<String?>(null)
        private set

    var openCluster by mutableStateOf<MarkerCluster?>(null)
        private set

    var ready by mutableStateOf(false)
        private set

    val errors = mutableListOf<String>()
    private val frameMillis = mutableListOf<Double>()

    private val density = context.resources.displayMetrics.density
    private val bitmaps = MarkerBitmaps(density)
    private val source: GeoJsonSource
    private var insets = MapInsets()
    private var applied = MapInsets()
    private var moving = false

    /** For the test: new insets came while the map was moving, and had to wait. */
    var insetsWaited = false
        private set

    init {
        MapLibre.getInstance(context) // before anything else of MapLibre's
        source = GeoJsonSource(MARKERS)
        val options =
            MapLibreMapOptions.createFromAttributes(context)
                .camera(CameraPosition.Builder().target(start).zoom(zoom).build())
                .rotateGesturesEnabled(false)
                .tiltGesturesEnabled(false)
                .compassEnabled(false)
                .logoEnabled(false)
                .attributionEnabled(false) // drawn by the screen, above the sheet
        view = MapView(context, options)
        view.importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        view.addOnDidFailLoadingMapListener { errors += it }
        view.addOnDidFinishRenderingFrameListener { _: Boolean, stats: RenderingStats ->
            synchronized(frameMillis) { frameMillis += (stats.encodingTime + stats.renderingTime) * 1000 }
        }
        val style = context.assets.open("basemap.json").bufferedReader().use { it.readText() }
        view.getMapAsync { map ->
            this.map = map
            map.addOnCameraMoveStartedListener {
                moving = true
                onScreen = emptyList()
            }
            map.addOnCameraIdleListener {
                moving = false
                settle()
            }
            map.addOnMapClickListener { tap(map.projection.toScreenLocation(it)) }
            map.setStyle(Style.Builder().fromJson(style)) {
                it.addSource(source)
                it.addLayer(
                    SymbolLayer(MARKERS, MARKERS)
                        .withProperties(
                            iconImage(get("icon")),
                            iconAllowOverlap(true),
                            iconIgnorePlacement(true),
                            symbolSortKey(get("order")),
                        )
                )
                ready = true
                settle()
            }
        }
    }

    /** Moves the map's centre to the middle of what the panels leave free, once any gesture or fling has ended. */
    fun setInsets(insets: MapInsets) {
        this.insets = insets
        if (moving) insetsWaited = true else settle()
    }

    fun select(id: String?) {
        selectedId = id
        openCluster = null
        if (!moving) settle()
    }

    private fun settle() {
        val map = map ?: return
        // Compared with what was asked, not with the camera's padding: that comes back rounded, so it would never match,
        // and each move ends in another idle.
        if (insets != applied) {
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
        if (ready) draw(map)
    }

    private fun draw(map: MapLibreMap) {
        val style = map.style ?: return
        val (result, layoutTime) = measureTimedValue { layoutMarkers(points, map.cameraPosition.zoom, selectedId) }
        layout = result
        logTimes(layoutTime)

        val features = mutableListOf<Feature>()
        fun add(image: Pair<String, android.graphics.Bitmap>, id: String, latitude: Double, longitude: Double, order: Int) {
            if (style.getImage(image.first) == null) style.addImage(image.first, image.second)
            features +=
                Feature.fromGeometry(Point.fromLngLat(longitude, latitude), null, id).apply {
                    addStringProperty("icon", image.first)
                    addNumberProperty("order", order)
                }
        }
        layout.markers.forEach {
            val selected = it.id == selectedId
            add(bitmaps.marker(it, selected), it.id, it.latitude, it.longitude, if (selected) 100 else it.severity.ordinal)
        }
        layout.clusters.forEachIndexed { index, cluster ->
            add(bitmaps.cluster(cluster), "$CLUSTER$index", cluster.latitude, cluster.longitude, 50)
        }
        source.setGeoJson(FeatureCollection.fromFeatures(features))

        val free =
            RectF(
                insets.left.toFloat(),
                insets.top.toFloat(),
                (view.width - insets.right).toFloat(),
                (view.height - insets.bottom).toFloat(),
            )
        onScreen =
            layout.markers
                .map { marker ->
                    val position = map.projection.toScreenLocation(LatLng(marker.latitude, marker.longitude))
                    PlacedMarker(marker, position.x, position.y)
                }
                .filter { free.contains(it.x, it.y) }
                .sortedByDescending { it.point.severity }
    }

    private fun logTimes(layoutTime: Duration) {
        val frames = synchronized(frameMillis) { frameMillis.sorted().also { frameMillis.clear() } }
        if (frames.isEmpty()) return
        Log.i(
            "Spike",
            "%d points laid out in %.1f ms; %d frames, median %.1f ms, 95%% %.1f ms, worst %.1f ms"
                .format(
                    points.size,
                    layoutTime.inWholeMicroseconds / 1000.0,
                    frames.size,
                    frames[frames.size / 2],
                    frames[frames.size * 95 / 100],
                    frames.last(),
                ),
        )
    }

    private fun tap(at: PointF): Boolean {
        val map = map ?: return false
        val reach = 24 * density
        val hit =
            map.queryRenderedFeatures(RectF(at.x - reach, at.y - reach, at.x + reach, at.y + reach), MARKERS).minByOrNull {
                val point = it.geometry() as Point
                val position = map.projection.toScreenLocation(LatLng(point.latitude(), point.longitude()))
                hypot(position.x - at.x, position.y - at.y)
            }
        val id = hit?.id()
        if (id != null && id.startsWith(CLUSTER)) {
            openCluster = layout.clusters[id.removePrefix(CLUSTER).toInt()]
        } else {
            select(id)
        }
        return true
    }

    override fun onStart(owner: LifecycleOwner) = view.onStart()

    override fun onResume(owner: LifecycleOwner) = view.onResume()

    override fun onPause(owner: LifecycleOwner) = view.onPause()

    override fun onStop(owner: LifecycleOwner) = view.onStop()

    override fun onDestroy(owner: LifecycleOwner) = view.onDestroy()

    private companion object {
        const val MARKERS = "markers"
        const val CLUSTER = "cluster-"
    }
}
