plugins {
    id("shield.core")
    id("shield.compose")
    id("shield.device-test")
}

dependencies {
    api(project(":core:model"))
    implementation(project(":core:designsystem"))
    implementation(libs.maplibre)
}
