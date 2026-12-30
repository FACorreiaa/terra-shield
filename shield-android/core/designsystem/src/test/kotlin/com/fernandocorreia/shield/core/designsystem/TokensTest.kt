package com.fernandocorreia.shield.core.designsystem

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.fernandocorreia.shield.core.model.Severity
import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.float
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class TokensTest {
    private val source = Json.parseToJsonElement(File(System.getProperty("shield.tokens")).readText())

    private operator fun JsonElement.get(key: String): JsonElement = jsonObject.getValue(key)

    private fun hex(colour: Color): String = "#%06X".format(colour.toArgb() and 0xFFFFFF)

    @Test
    fun `colours are the ones in tokens json`() {
        assertEquals(source["colors"]["canvas"]["dark"].jsonPrimitive.content, hex(ShieldColors.canvas))
        assertEquals(source["colors"]["on-accent"]["dark"].jsonPrimitive.content, hex(ShieldColors.onAccent))
        assertEquals(source["severity"]["extreme"]["dark"].jsonPrimitive.content, hex(ShieldColors.severityExtreme))
        assertEquals(source["kind"]["detection"]["dark"].jsonPrimitive.content, hex(ShieldColors.kindDetection))
        assertEquals(1f, ShieldColors.canvas.alpha)
    }

    @Test
    fun `sizes and opacities keep their units`() {
        assertEquals(16.dp, ShieldSpace.s4)
        assertEquals(18.dp, ShieldRadius.lg)
        assertEquals(0.14f, ShieldAlpha.hairlineStrong)
        assertEquals(240, ShieldMotion.standard)
        assertEquals(0.86f, ShieldMotion.springDamping)
    }

    @Test
    fun `severity sets shape, size and colour`() {
        Severity.entries.forEach { severity ->
            val token = source["severity"][severity.wire]
            assertEquals(token["shape"].jsonPrimitive.content, severity.shape.name.lowercase())
            assertEquals(token["markerScale"].jsonPrimitive.float, severity.markerScale)
            assertEquals(token["dark"].jsonPrimitive.content, hex(severity.color))
        }
    }

    @Test
    fun `a shadow keeps its offset, blur and strength`() {
        val token = source["elevation"]["marker"]
        assertEquals(token["y"].jsonPrimitive.float.dp, ShieldElevation.marker.y)
        assertEquals(token["blur"].jsonPrimitive.float.dp, ShieldElevation.marker.blur)
        assertEquals(token["opacity"].jsonPrimitive.float, ShieldElevation.marker.color.alpha, 0.01f)
    }

    @Test
    fun `every text style in the scale has its size, tracking and digits`() {
        val styles: Map<String, TextStyle> =
            mapOf(
                "statHero" to ShieldType.statHero,
                "title" to ShieldType.title,
                "headline" to ShieldType.headline,
                "body" to ShieldType.body,
                "meta" to ShieldType.meta,
                "micro" to ShieldType.micro,
            )
        val scale = source["type"]["scale"].jsonObject
        assertEquals(scale.keys, styles.keys)
        scale.forEach { (name, token) ->
            val style = styles.getValue(name)
            assertEquals(token["size"].jsonPrimitive.float.sp, style.fontSize, name)
            assertEquals(token["tracking"].jsonPrimitive.float.sp, style.letterSpacing, name)
            val monospaced = token.jsonObject["digits"]?.jsonPrimitive?.content == "monospaced"
            assertEquals(if (monospaced) "tnum" else null, style.fontFeatureSettings, name)
        }
    }
}
