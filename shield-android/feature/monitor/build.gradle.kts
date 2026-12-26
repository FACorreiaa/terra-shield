plugins {
    id("shield.android.library")
    id("shield.compose")
    id("shield.hilt")
    id("shield.screenshot")
}

dependencies {
    implementation(project(":core:data"))
    implementation(project(":core:designsystem"))
    implementation(project(":core:map"))
    implementation(project(":core:model"))
    implementation(libs.androidx.lifecycle.viewmodel)
    implementation(libs.kotlinx.coroutines.core)
    testImplementation(project(":core:screenshot"))
    testImplementation(libs.androidx.core)
    testImplementation(libs.kotlinx.coroutines.test)
}
