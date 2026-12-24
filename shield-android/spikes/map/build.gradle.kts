plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

android {
    namespace = "com.fernandocorreia.shield.spike.map"
    compileSdk { version = release(37) { minorApiLevel = 1 } }
    defaultConfig {
        applicationId = "com.fernandocorreia.shield.spike"
        minSdk = 28
        targetSdk = 37
        versionCode = 1
        versionName = "spike"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    buildFeatures { compose = true }
}

kotlin { jvmToolchain(21) }
