package com.fernandocorreia.shield.core.map

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import com.fernandocorreia.shield.core.designsystem.ShieldAlpha
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.designsystem.color
import com.fernandocorreia.shield.core.model.EventKind
import org.maplibre.android.maps.Style
import org.maplibre.android.style.expressions.Expression.eq
import org.maplibre.android.style.expressions.Expression.get
import org.maplibre.android.style.expressions.Expression.literal
import org.maplibre.android.style.layers.CircleLayer
import org.maplibre.android.style.layers.FillLayer
import org.maplibre.android.style.layers.LineLayer
import org.maplibre.android.style.layers.Property
import org.maplibre.android.style.layers.PropertyFactory.circleColor
import org.maplibre.android.style.layers.PropertyFactory.circleRadius
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeColor
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeWidth
import org.maplibre.android.style.layers.PropertyFactory.fillColor
import org.maplibre.android.style.layers.PropertyFactory.fillOpacity
import org.maplibre.android.style.layers.PropertyFactory.lineCap
import org.maplibre.android.style.layers.PropertyFactory.lineColor
import org.maplibre.android.style.layers.PropertyFactory.lineDasharray
import org.maplibre.android.style.layers.PropertyFactory.lineJoin
import org.maplibre.android.style.layers.PropertyFactory.lineWidth
import org.maplibre.android.style.layers.PropertyFactory.visibility
import org.maplibre.android.style.sources.GeoJsonSource
import org.maplibre.geojson.FeatureCollection

/** The selected event's area and track. Make it before the markers, which lie on top. Main thread only. */
internal class ShapeLayers(style: Style) {
    private val source = GeoJsonSource(SOURCE)
    private val fill = FillLayer(FILL, SOURCE).withFilter(eq(get(SHAPE_PART), literal(ShapePart.Area.name)))
    private val outline = areaLine("shape-outline")

    // A dash can't come from a property, and is counted in widths of its line.
    private val dashedOutline =
        areaLine("shape-outline-dashed")
            .withProperties(
                lineWidth(THIN),
                lineDasharray(arrayOf(DASH / THIN, GAP / THIN)),
            )
    private val track =
        LineLayer("shape-track", SOURCE)
            .withFilter(eq(get(SHAPE_PART), literal(ShapePart.Track.name)))
            .withProperties(
                lineWidth(THICK),
                lineJoin(Property.LINE_JOIN_ROUND),
                lineCap(Property.LINE_CAP_ROUND),
            )
    private val trackPoints =
        CircleLayer("shape-track-points", SOURCE)
            .withFilter(eq(get(SHAPE_PART), literal(ShapePart.TrackPoints.name)))
            .withProperties(
                circleRadius(DOT),
                circleStrokeWidth(DOT_RING),
                circleStrokeColor(Color.Black.copy(alpha = ShieldAlpha.scrim).toArgb()),
            )

    private var shown: EventShape? = null

    init {
        style.addSource(source)
        listOf(fill, outline, dashedOutline, track, trackPoints).forEach(style::addLayer)
    }

    private fun areaLine(id: String) =
        LineLayer(id, SOURCE)
            .withFilter(eq(get(SHAPE_PART), literal(ShapePart.Area.name)))
            .withProperties(lineJoin(Property.LINE_JOIN_ROUND))

    fun show(shape: EventShape?) {
        if (shape == shown) return
        shown = shape
        if (shape != null) paint(shape)
        source.setGeoJson(shape?.features() ?: FeatureCollection.fromFeatures(emptyList()))
    }

    private fun paint(shape: EventShape) {
        val color = (if (shape.muted) ShieldColors.muted else shape.severity.color).toArgb()
        val opacity =
            when (shape.kind) {
                EventKind.Observed -> ShieldAlpha.areaFillObserved
                EventKind.Warning -> ShieldAlpha.areaFillWarning
                EventKind.Forecast -> 0f
            }
        val dashed = shape.kind == EventKind.Forecast
        fill.setProperties(fillColor(color), fillOpacity(opacity))
        outline.setProperties(
            lineColor(color),
            lineWidth(if (shape.kind == EventKind.Warning) THICK else THIN),
            visibility(if (dashed) Property.NONE else Property.VISIBLE),
        )
        dashedOutline.setProperties(
            lineColor(color),
            visibility(if (dashed) Property.VISIBLE else Property.NONE),
        )
        track.setProperties(lineColor(color))
        trackPoints.setProperties(circleColor(color))
    }

    companion object {
        const val FILL: String = "shape-fill"
        private const val SOURCE = "shape"

        // In dp, as on iPhone.
        private const val THIN = 1.5f
        private const val THICK = 2f
        private const val DASH = 6f
        private const val GAP = 4f
        private const val DOT = 3.5f
        private const val DOT_RING = 1.5f
    }
}
