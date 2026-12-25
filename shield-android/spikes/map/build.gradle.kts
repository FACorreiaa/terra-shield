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

// MapLibre's default build needs a Vulkan driver and dies without one (docs/spikes/S1-map.md), so this is the OpenGL
// build of the same release. -PmapRenderer=vulkan compares them.
val vulkan = providers.gradleProperty("mapRenderer").orNull == "vulkan"

dependencies {
    implementation(project(":logic"))
    implementation(if (vulkan) libs.maplibre else libs.maplibre.opengl)
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.material3)
    implementation(libs.activity.compose)
    debugImplementation(libs.compose.ui.test.manifest)
    androidTestImplementation(platform(libs.compose.bom))
    androidTestImplementation(libs.compose.ui.test.junit4)
    androidTestImplementation(libs.androidx.test.ext.junit)
}
