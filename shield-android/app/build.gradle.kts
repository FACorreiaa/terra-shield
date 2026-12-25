import com.android.build.api.artifact.SingleArtifact

plugins {
    id("shield.android.application")
    id("shield.compose")
    id("shield.hilt")
    id("shield.screenshot")
    id("shield.device-test")
}

// The local API's port on the developer's machine; SHIELD_API_PORT moves it when another program holds 8080.
val localApiPort = providers.environmentVariable("SHIELD_API_PORT").map(String::toInt).getOrElse(8080)

android {
    namespace = "com.fernandocorreia.shield"
    defaultConfig {
        applicationId = "com.fernandocorreia.shield"
        versionCode = 1
        versionName = "0.1.0"
    }
    buildFeatures { buildConfig = true }
    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            buildConfigField("String", "API_BASE_URL", "\"http://10.0.2.2:$localApiPort\"")
        }
        // Unsigned until there is an upload key (Phase 2).
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
            buildConfigField("String", "API_BASE_URL", "\"https://shield-api.facorreia.com\"")
        }
        // Release code against the local API, signed with the debug key: to try what R8 leaves. Never uploaded. It
        // copies `release`, so it must come after it.
        create("minified") {
            initWith(getByName("release"))
            applicationIdSuffix = ".minified"
            signingConfig = signingConfigs.getByName("debug")
            matchingFallbacks += "release"
            buildConfigField("String", "API_BASE_URL", "\"http://10.0.2.2:$localApiPort\"")
        }
    }
}

/**
 * Release reaches our API over TLS only: what lets the other builds reach a developer's machine must not get into it.
 */
abstract class VerifyReleaseManifest : DefaultTask() {
    @get:InputFile @get:PathSensitive(PathSensitivity.NONE) abstract val manifest: RegularFileProperty

    @get:InputFiles @get:PathSensitive(PathSensitivity.RELATIVE) abstract val networkConfigs: ConfigurableFileCollection

    @get:Input abstract val apiBaseUrl: Property<String>

    @TaskAction
    fun verify() {
        val text = manifest.get().asFile.readText()
        check("android.permission.ACCESS_LOCAL_NETWORK" !in text) { "release must not ask for ACCESS_LOCAL_NETWORK" }
        check("usesCleartextTraffic=\"true\"" !in text) { "release must not allow cleartext" }
        networkConfigs.files.forEach { config ->
            check("cleartextTrafficPermitted=\"true\"" !in config.readText()) {
                "release must not allow cleartext: $config"
            }
        }
        check(apiBaseUrl.get().startsWith("\"https://")) { "release API_BASE_URL must be https: ${apiBaseUrl.get()}" }
    }
}

androidComponents {
    // A build type that copies `release` before `release` is configured gets no R8 and still builds. Fail instead.
    onVariants(selector().withBuildType("release")) { variant ->
        check(variant.isMinifyEnabled) { "release must run R8" }
        val verify =
            tasks.register<VerifyReleaseManifest>("verifyReleaseManifest") {
                manifest.set(variant.artifacts.get(SingleArtifact.MERGED_MANIFEST))
                networkConfigs.from(
                    listOf("main", "release")
                        .map { layout.projectDirectory.file("src/$it/res/xml/network_security_config.xml") }
                        .filter { it.asFile.exists() }
                )
                apiBaseUrl.set(
                    checkNotNull(variant.buildConfigFields).map { it.getValue("API_BASE_URL").value.toString() }
                )
            }
        tasks.named("check") { dependsOn(verify) }
    }
    onVariants(selector().withBuildType("minified")) { check(it.isMinifyEnabled) { "minified must run R8" } }
}

dependencies {
    implementation(project(":core:data"))
    implementation(project(":core:designsystem"))
    implementation(project(":core:map"))
    implementation(project(":core:network"))
    implementation(project(":feature:monitor"))
    implementation(libs.activity.compose)
    testImplementation(libs.hilt.android.testing)
}
