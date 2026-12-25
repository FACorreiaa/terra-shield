plugins {
    id("shield.android.application")
    id("shield.compose")
    id("shield.hilt")
    id("shield.screenshot")
    id("shield.device-test")
}

android {
    namespace = "com.fernandocorreia.shield"
    defaultConfig {
        applicationId = "com.fernandocorreia.shield"
        versionCode = 1
        versionName = "0.1.0"
    }
    buildTypes { debug { applicationIdSuffix = ".debug" } }
}

dependencies {
    implementation(project(":core:designsystem"))
    implementation(project(":core:map"))
    implementation(project(":feature:monitor"))
    implementation(libs.activity.compose)
    testImplementation(libs.hilt.android.testing)
}
