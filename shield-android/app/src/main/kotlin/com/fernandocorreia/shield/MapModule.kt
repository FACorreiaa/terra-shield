package com.fernandocorreia.shield

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.map.MapInsets
import com.fernandocorreia.shield.core.map.MapSurface
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.components.ActivityComponent
import dagger.hilt.android.scopes.ActivityScoped

@Module
@InstallIn(ActivityComponent::class)
internal object MapModule {
    @Provides
    @ActivityScoped
    fun map(): MapSurface =
        object : MapSurface {
            @Composable
            override fun Content(insets: MapInsets, modifier: Modifier) = Box(modifier.background(ShieldColors.canvas))
        }
}
