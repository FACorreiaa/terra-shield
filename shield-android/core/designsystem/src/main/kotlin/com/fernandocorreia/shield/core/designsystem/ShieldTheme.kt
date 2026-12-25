package com.fernandocorreia.shield.core.designsystem

import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider

/** Material's parts in our colours and type. Dark only. Our own views use the `Shield` objects directly. */
@Composable
public fun ShieldTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = COLOURS, typography = TYPOGRAPHY) {
        CompositionLocalProvider(LocalContentColor provides ShieldColors.ink, content = content)
    }
}

private val COLOURS =
    darkColorScheme(
        primary = ShieldColors.accent,
        onPrimary = ShieldColors.onAccent,
        secondary = ShieldColors.accent,
        onSecondary = ShieldColors.onAccent,
        background = ShieldColors.canvas,
        onBackground = ShieldColors.ink,
        surface = ShieldColors.panel,
        onSurface = ShieldColors.ink,
        surfaceVariant = ShieldColors.raised,
        onSurfaceVariant = ShieldColors.muted,
        surfaceContainerLowest = ShieldColors.canvas,
        surfaceContainerLow = ShieldColors.panel,
        surfaceContainer = ShieldColors.panel,
        surfaceContainerHigh = ShieldColors.raised,
        surfaceContainerHighest = ShieldColors.raised,
        outline = ShieldColors.hairline,
        outlineVariant = ShieldColors.hairline,
        error = ShieldColors.danger,
        onError = ShieldColors.canvas,
        scrim = ShieldColors.canvas,
    )

private val TYPOGRAPHY =
    Typography(
        headlineMedium = ShieldType.title,
        titleLarge = ShieldType.title,
        titleMedium = ShieldType.headline,
        bodyLarge = ShieldType.body,
        bodyMedium = ShieldType.body,
        bodySmall = ShieldType.meta,
        labelLarge = ShieldType.headline,
        labelMedium = ShieldType.meta,
        labelSmall = ShieldType.micro,
    )
