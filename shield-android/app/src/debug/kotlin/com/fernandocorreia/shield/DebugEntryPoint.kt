package com.fernandocorreia.shield

import com.fernandocorreia.shield.core.data.EventRepository
import dagger.hilt.EntryPoint
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent

/** Lets a device test take what the real app is given. It has to be compiled with the app: a test comes too late. */
@EntryPoint
@InstallIn(SingletonComponent::class)
interface DebugEntryPoint {
    val events: EventRepository
}
