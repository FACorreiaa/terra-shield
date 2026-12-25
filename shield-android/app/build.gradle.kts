plugins {
    id("shield.android.application")
    id("shield.compose")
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

dependencies { implementation(libs.activity.compose) }
