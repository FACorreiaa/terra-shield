package com.fernandocorreia.shield.core.network

import android.content.Context
import com.fernandocorreia.shield.core.api.endpoint.AgentApi
import com.fernandocorreia.shield.core.api.endpoint.AircraftApi
import com.fernandocorreia.shield.core.api.endpoint.BasesApi
import com.fernandocorreia.shield.core.api.endpoint.CountriesApi
import com.fernandocorreia.shield.core.api.endpoint.EventsApi
import com.fernandocorreia.shield.core.api.endpoint.FiresApi
import com.fernandocorreia.shield.core.api.endpoint.FrontlineApi
import com.fernandocorreia.shield.core.api.endpoint.HistoricApi
import com.fernandocorreia.shield.core.api.endpoint.SourcesApi
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Qualifier
import javax.inject.Singleton
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import retrofit2.create

/** Where our API is, such as `https://shield-api.facorreia.com`. The app provides it. */
@Qualifier @Retention(AnnotationRetention.BINARY) public annotation class ApiBaseUrl

/** For calls that end: cached, and given up after 20 s of silence. */
@Qualifier @Retention(AnnotationRetention.BINARY) public annotation class DefaultClient

/** For the live stream: never cached, and given up after 45 s of silence. */
@Qualifier @Retention(AnnotationRetention.BINARY) public annotation class StreamingClient

@Module
@InstallIn(SingletonComponent::class)
internal object NetworkModule {
    @Provides
    @Singleton
    @DefaultClient
    fun client(@ApplicationContext context: Context): OkHttpClient = defaultClient(context.cacheDir.resolve("api"))

    @Provides
    @Singleton
    @StreamingClient
    fun streaming(@DefaultClient client: OkHttpClient): OkHttpClient = streamingClient(client)

    @Provides
    @Singleton
    fun retrofit(@ApiBaseUrl baseUrl: String, @DefaultClient client: OkHttpClient): Retrofit =
        shieldRetrofit(baseUrl, client)
}

@Module
@InstallIn(SingletonComponent::class)
internal object ApiModule {
    @Provides fun agent(retrofit: Retrofit): AgentApi = retrofit.create()

    @Provides fun aircraft(retrofit: Retrofit): AircraftApi = retrofit.create()

    @Provides fun bases(retrofit: Retrofit): BasesApi = retrofit.create()

    @Provides fun countries(retrofit: Retrofit): CountriesApi = retrofit.create()

    @Provides fun events(retrofit: Retrofit): EventsApi = retrofit.create()

    @Provides fun fires(retrofit: Retrofit): FiresApi = retrofit.create()

    @Provides fun frontLine(retrofit: Retrofit): FrontlineApi = retrofit.create()

    @Provides fun historic(retrofit: Retrofit): HistoricApi = retrofit.create()

    @Provides fun sources(retrofit: Retrofit): SourcesApi = retrofit.create()
}
