package com.fernandocorreia.shield

import com.fernandocorreia.shield.core.network.ApiBaseUrl
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import java.time.Clock

@Module
@InstallIn(SingletonComponent::class)
internal object AppModule {
    @Provides @ApiBaseUrl fun apiBaseUrl(): String = BuildConfig.API_BASE_URL

    @Provides fun clock(): Clock = Clock.systemUTC()
}
