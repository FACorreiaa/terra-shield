package com.fernandocorreia.shield

import android.app.Activity
import androidx.lifecycle.LifecycleOwner
import com.fernandocorreia.shield.core.map.MapHost
import com.fernandocorreia.shield.core.map.MapSurface
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.components.ActivityComponent
import dagger.hilt.android.scopes.ActivityScoped

@Module
@InstallIn(ActivityComponent::class)
internal object MapModule {
    /** One map for the whole life of the activity, which it follows. */
    @Provides
    @ActivityScoped
    fun map(activity: Activity): MapSurface =
        MapHost(activity).also { (activity as LifecycleOwner).lifecycle.addObserver(it) }
}
