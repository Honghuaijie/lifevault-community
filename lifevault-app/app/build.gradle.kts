import java.util.Properties
import java.net.URI

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.ksp)
    alias(libs.plugins.room)
}

val signingFile = rootProject.file("signing.properties")
val signingValues = Properties().apply {
    if (signingFile.isFile) signingFile.inputStream().use { load(it) }
}

val deploymentFile = rootProject.file("deployment.local.properties")
val deploymentValues = Properties().apply {
    if (deploymentFile.isFile) deploymentFile.inputStream().use { load(it) }
}
val apiBaseUrl = requireNotNull(deploymentValues.getProperty("apiBaseUrl")) {
    "Create deployment.local.properties from deployment.example.properties and set apiBaseUrl."
}.trim()
val apiUri = runCatching { URI(apiBaseUrl) }.getOrNull()
require(apiUri != null && apiUri.scheme == "https" && !apiUri.host.isNullOrBlank() &&
    apiUri.rawUserInfo == null && apiUri.rawQuery == null && apiUri.rawFragment == null &&
    apiBaseUrl.endsWith("/") && apiBaseUrl.all { it.code in 33..126 && it != '"' && it != '\\' }) {
    "apiBaseUrl must be an HTTPS base URL ending in /, without credentials, query or fragment."
}

fun manifestUrl(key: String, path: String): String {
    val value = deploymentValues.getProperty(key)?.trim()?.takeIf { it.isNotEmpty() }
        ?: URI(apiBaseUrl).resolve(path).toString()
    val uri = runCatching { URI(value) }.getOrNull()
    require(uri != null && uri.scheme == "https" && !uri.host.isNullOrBlank() &&
        uri.rawUserInfo == null && uri.rawFragment == null &&
        value.all { it.code in 33..126 && it != '"' && it != '\\' }) {
        "$key must be a trusted HTTPS URL without credentials or fragment."
    }
    return value
}
val releaseManifestUrl = manifestUrl("updateManifestUrl", "/releases/android/stable.json")
val debugManifestUrl = manifestUrl("debugUpdateManifestUrl", "/releases/android/stable-debug.json")

android {
    namespace = "org.lifevault.app"
    compileSdk = 35
    defaultConfig {
        applicationId = "org.lifevault.app"
        minSdk = 26
        targetSdk = 35
        versionCode = providers.gradleProperty("probeVersionCode").orNull?.toInt() ?: 16
        versionName = providers.gradleProperty("probeVersionName").orNull ?: "0.7.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        buildConfigField("String", "API_BASE_URL", "\"$apiBaseUrl\"")
    }
    if (signingFile.isFile) {
        signingConfigs.create("releaseExternal") {
            storeFile = rootProject.file(requireNotNull(signingValues.getProperty("storeFile")))
            storePassword = requireNotNull(signingValues.getProperty("storePassword"))
            keyAlias = requireNotNull(signingValues.getProperty("keyAlias"))
            keyPassword = requireNotNull(signingValues.getProperty("keyPassword"))
        }
    }
    buildTypes {
        debug {
            buildConfigField("String", "UPDATE_MANIFEST_URL", "\"$debugManifestUrl\"")
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
            resValue("string", "app_name", "LifeVault 测试版")
        }
        release {
            buildConfigField("String", "UPDATE_MANIFEST_URL", "\"$releaseManifestUrl\"")
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            resValue("string", "app_name", "LifeVault")
            if (signingFile.isFile) signingConfig = signingConfigs.getByName("releaseExternal")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true; buildConfig = true }
    providers.gradleProperty("probeAssetsDir").orNull?.let { sourceSets.getByName("debug").assets.srcDir(it) }
    lint { abortOnError = true }
    testOptions {
        unitTests.isIncludeAndroidResources = true
        unitTests.all {
            providers.gradleProperty("robolectricDependencyDir").orNull?.let { path ->
                it.systemProperty("robolectric.offline", "true")
                it.systemProperty("robolectric.dependency.dir", path)
            }
        }
    }
}

room { schemaDirectory("$projectDir/schemas") }

dependencyLocking { lockAllConfigurations() }

dependencies {
    implementation(libs.media3.exoplayer)
    implementation(libs.media3.ui)
    implementation(libs.coil.compose)
    implementation(libs.androidx.work)
    implementation(libs.okhttp)
    implementation(libs.coroutines)
    implementation(libs.room.runtime)
    implementation(libs.room.ktx)
    implementation(libs.cos)
    ksp(libs.room.compiler)
    implementation(libs.androidx.core)
    implementation(libs.androidx.activity.compose)
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.material3)
    implementation(libs.compose.tooling.preview)
    debugImplementation(libs.compose.tooling)
    testImplementation(platform(libs.compose.bom))
    testImplementation(libs.compose.ui.test)
    debugImplementation(libs.compose.ui.test.manifest)
    testImplementation(libs.junit)
    testImplementation(libs.json)
    testImplementation(libs.mockwebserver)
    testImplementation(libs.robolectric)
}

// Never produce an unsigned production artifact or silently use a temporary key.
tasks.matching { it.name == "preReleaseBuild" }.configureEach {
    doFirst { check(signingFile.isFile) { "Release requires external signing.properties and the original release key." } }
}
