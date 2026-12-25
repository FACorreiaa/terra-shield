plugins {
    id("shield.android.library")
    id("shield.compose")
    id("shield.screenshot")
}

dependencies {
    implementation(project(":core:designsystem"))
    implementation(project(":core:map"))
    testImplementation(project(":core:screenshot"))
    testImplementation(libs.androidx.core)
}
