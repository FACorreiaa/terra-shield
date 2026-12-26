package com.fernandocorreia.shield

import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.core.network.ApiBaseUrl
import dagger.hilt.android.testing.HiltAndroidRule
import dagger.hilt.android.testing.HiltAndroidTest
import dagger.hilt.android.testing.HiltTestApplication
import java.time.Clock
import java.time.ZoneOffset
import javax.inject.Inject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

/** No screen loads events yet, so nothing else would show that the app can build what does. */
@HiltAndroidTest
@RunWith(AndroidJUnit4::class)
@Config(application = HiltTestApplication::class)
class HiltGraphTest {
    @get:Rule val hilt = HiltAndroidRule(this)

    @Inject lateinit var events: EventRepository
    @Inject lateinit var clock: Clock
    @Inject @ApiBaseUrl lateinit var address: String

    @Test
    fun theAppCanLoadEvents() {
        hilt.inject()
        assertNotNull(events)
        assertEquals(ZoneOffset.UTC, clock.zone)
        assertEquals(BuildConfig.API_BASE_URL, address)
    }
}
