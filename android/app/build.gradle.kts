import com.google.protobuf.gradle.proto
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.androidApplication)
    alias(libs.plugins.kotlinAndroid)
    alias(libs.plugins.composeCompiler)
    alias(libs.plugins.protobuf)
}

android {
    namespace = "top.onemolchuan.code"
    compileSdk = 36

    defaultConfig {
        applicationId = "top.onemolchuan.code"
        minSdk = 31 // the owner's phone: HarmonyOS 4.3 = Android 12
        targetSdk = 34
        versionCode = 4
        versionName = "0.4.3"
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            // Until a release key exists, the release build is signed like a debug one.
            signingConfig = signingConfigs.getByName("debug")
        }
    }
    sourceSets {
        getByName("main") {
            // The same contract the hub, the nodes and the web client are built from.
            proto { srcDir("../../proto") }
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures { compose = true }
}

kotlin {
    compilerOptions { jvmTarget.set(JvmTarget.JVM_17) }
}

// protoc-gen-connect-kotlin ships as one self-contained jar, which the
// protobuf plugin runs with java when given its path.
val connectKotlinPlugin: Configuration by configurations.creating
dependencies { connectKotlinPlugin(libs.connect.codegen) { isTransitive = false } }

protobuf {
    protoc { artifact = "com.google.protobuf:protoc:${libs.versions.protobuf.get()}" }
    plugins {
        create("connect-kotlin") { path = connectKotlinPlugin.singleFile.path }
    }
    generateProtoTasks {
        all().forEach { task ->
            task.builtins {
                create("java") { option("lite") }
                create("kotlin") { option("lite") }
            }
            task.plugins { create("connect-kotlin") }
        }
    }
}

dependencies {
    implementation(libs.connect.okhttp)
    implementation(libs.connect.javalite)
    implementation(libs.protobuf.kotlin.lite)
    implementation(libs.compose.ui)
    implementation(libs.compose.foundation)
    implementation(libs.compose.material3)
    implementation(libs.compose.icons)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.biometric)
    implementation(libs.androidx.fragment)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.markdown.m3)
    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
}
