import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val keystoreProps = Properties()
val keystorePropsFile = listOf(
    System.getenv("AGENTFOLD_KEYSTORE_PROPS"),
    System.getProperty("user.home") + "/.config/agentfold/keystore.properties",
    "keystore.properties",
).firstNotNullOfOrNull { path ->
    path?.takeIf { it.isNotBlank() }?.let { file(it) }?.takeIf { it.isFile }
}
keystorePropsFile?.inputStream()?.use { keystoreProps.load(it) }

fun signingValue(prop: String, env: String): String? =
    System.getenv(env)?.takeIf { it.isNotBlank() } ?: keystoreProps.getProperty(prop)?.takeIf { it.isNotBlank() }

android {
    namespace = "dev.agentfold.app"
    compileSdk = 36
    buildToolsVersion = "36.0.0"

    defaultConfig {
        applicationId = "dev.agentfold.app"
        minSdk = 26
        targetSdk = 36
        versionCode = 1
        versionName = "0.1.0"
    }

    signingConfigs {
        create("release") {
            val store = signingValue("storeFile", "ANDROID_KEYSTORE")
            if (store != null) {
                storeFile = file(store)
                storePassword = signingValue("storePassword", "ANDROID_KEYSTORE_PASSWORD")
                keyAlias = signingValue("keyAlias", "ANDROID_KEY_ALIAS")
                keyPassword = signingValue("keyPassword", "ANDROID_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            if (signingValue("storeFile", "ANDROID_KEYSTORE") != null) {
                signingConfig = signingConfigs.getByName("release")
            }
        }
    }

    buildFeatures { compose = true }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
}

val releaseVersion = android.defaultConfig.versionName ?: "0"
val releaseApkFile = layout.buildDirectory.file("outputs/apk/release/app-release.apk")
val releaseDistDir = rootProject.layout.projectDirectory.dir("../../dist")

tasks.register("releaseApk") {
    dependsOn("assembleRelease")
    doLast {
        val built = releaseApkFile.get().asFile
        if (!built.isFile) {
            error("No signed app-release.apk. Set AGENTFOLD_KEYSTORE_PROPS or ANDROID_KEYSTORE.")
        }
        val destDir = releaseDistDir.asFile
        destDir.mkdirs()
        val dest = destDir.resolve("agentfold-$releaseVersion.apk")
        built.copyTo(dest, overwrite = true)
        println(dest.absolutePath)
    }
}

dependencies {
    val bom = platform("androidx.compose:compose-bom:2025.05.01")
    implementation(bom)
    implementation("androidx.activity:activity-compose:1.10.1")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.navigation:navigation-compose:2.8.9")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.7")
    implementation("androidx.security:security-crypto:1.1.0-alpha06")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("com.mikepenz:multiplatform-markdown-renderer-m3:0.35.0")
}
