package com.fernandocorreia.shield.feature.monitor

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.sp
import com.fernandocorreia.shield.core.designsystem.ShieldAlpha
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.designsystem.ShieldRadius
import com.fernandocorreia.shield.core.designsystem.ShieldSpace
import com.fernandocorreia.shield.core.designsystem.ShieldType

/** Who made the map: always in sight, as its licences ask. */
@Composable
internal fun MapCredit(modifier: Modifier = Modifier) {
    val tiles = stringResource(R.string.map_credit_tiles)
    val schema = stringResource(R.string.map_credit_schema)
    val dataFrom = stringResource(R.string.map_credit_data_from)
    val data = stringResource(R.string.map_credit_data)
    Text(
        buildAnnotatedString {
            link(tiles, "https://openfreemap.org")
            append(" ")
            link(schema, "https://www.openmaptiles.org/")
            append(" $dataFrom ")
            link(data, "https://www.openstreetmap.org/copyright")
        },
        modifier
            .background(ShieldColors.canvas.copy(alpha = ShieldAlpha.scrim), RoundedCornerShape(ShieldRadius.xs))
            .padding(horizontal = ShieldSpace.s1)
            .testTag("map-credit"),
        color = ShieldColors.muted,
        style = ShieldType.micro.copy(fontWeight = FontWeight.Normal, letterSpacing = 0.sp),
    )
}

/** Quieter than other links: the credit is always there, and never what the person came for. */
private val QUIET = TextLinkStyles(SpanStyle(color = ShieldColors.muted, textDecoration = TextDecoration.Underline))

private fun AnnotatedString.Builder.link(text: String, url: String) =
    withLink(LinkAnnotation.Url(url, QUIET)) { append(text) }
