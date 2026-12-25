package com.fernandocorreia.shield.core.network

import java.io.File
import mockwebserver3.MockResponse

internal fun fixture(name: String): String = File(System.getProperty("fixtures"), name).readText()

internal fun json(body: String, status: Int = 200): MockResponse =
    MockResponse.Builder().code(status).addHeader("Content-Type", "application/json").body(body).build()
