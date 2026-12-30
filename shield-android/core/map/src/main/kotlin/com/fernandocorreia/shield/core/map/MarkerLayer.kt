package com.fernandocorreia.shield.core.map

import android.content.Context
import android.graphics.Bitmap
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import kotlin.math.pow
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.maplibre.android.geometry.LatLng
import org.maplibre.android.maps.MapLibreMap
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

/** Markers and clusters as a layer of MapLibre's. Main thread only; the work between is done on others. */
internal class MarkerLayer(
    context: Context,
    private val scope: CoroutineScope,
    private val map: MapLibreMap,
    private val style: Style,
) {
    /** What is drawn, the lowest first. */
    var placed: List<Placed> by mutableStateOf(emptyList())
        private set

    private val density = context.resources.displayMetrics.density
    private val images = MarkerImages(context)
    private val names = LinkedHashMap<Picture, String>()
    private var made = 0
    private val source = GeoJsonSource(ID)
    private var work: Job? = null

    init {
        style.addSource(source)
        style.addLayer(
            SymbolLayer(ID, ID)
                .withProperties(
                    iconImage(get(ICON)),
                    // Our own layout has decided what is shown.
                    iconAllowOverlap(true),
                    iconIgnorePlacement(true),
                    symbolSortKey(get(ORDER)),
                )
        )
    }

    /** Lays [content] out for the camera as it is now, in place of any layout still being worked out. */
    fun show(content: MapContent) {
        work?.cancel()
        val zoom = map.cameraPosition.zoom
        work = scope.launch {
            // Back on this thread only if nothing has cancelled it meanwhile.
            val next = withContext(Dispatchers.Default) { place(content, zoom) }
            val missing = next.mapTo(LinkedHashSet()) { it.picture } - names.keys
            draw(next, withContext(Dispatchers.Default) { missing.associateWith(images::draw) })
        }
    }

    /** The camera moves: a layout for the old view must not be drawn over the new one. */
    fun cancel() {
        work?.cancel()
    }

    private fun draw(next: List<Placed>, new: Map<Picture, Bitmap>) {
        new.forEach { (picture, bitmap) ->
            val name = "marker-${made++}"
            names[picture] = name
            style.addImage(name, bitmap)
        }
        val features = next.map { thing ->
            val (latitude, longitude) = thing.coordinate
            Feature.fromGeometry(Point.fromLngLat(longitude, latitude), null, thing.key).apply {
                addStringProperty(ICON, names[thing.picture])
                addNumberProperty(ORDER, thing.order)
            }
        }
        source.setGeoJson(FeatureCollection.fromFeatures(features))
        forgetImages(next)
        placed = next
    }

    /** Nearly every cluster looks like no other. What is on screen until the new markers are is kept too. */
    private fun forgetImages(next: List<Placed>) {
        if (names.size <= MOST_IMAGES) return
        val used = (next + placed).mapTo(HashSet()) { it.picture }
        val unused = names.keys.filter { it !in used }
        unused.forEach { picture -> names.remove(picture)?.let(style::removeImage) }
    }

    fun positionOf(thing: Placed): Offset = position(thing.coordinate.latitude, thing.coordinate.longitude)

    private fun position(latitude: Double, longitude: Double): Offset {
        val point = map.projection.toScreenLocation(LatLng(latitude, longitude))
        return Offset(point.x, point.y)
    }

    /** What a tap means. */
    fun tapped(at: LatLng): MapEvent {
        val worldWidth = (TILE_SIZE * 2.0.pow(map.cameraPosition.zoom) * density).toFloat()
        val point = position(at.latitude, at.longitude)
        val thing = hit(placed, point, density, worldWidth) { (latitude, longitude) -> position(latitude, longitude) }
        return thing?.tap ?: MapEvent.EmptyTapped
    }

    companion object {
        const val ID: String = "markers"
        private const val ICON = "icon"
        private const val ORDER = "order"
        private const val TILE_SIZE = 512
        private const val MOST_IMAGES = 300
    }
}
