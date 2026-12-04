plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
}

// Compile the production workers without maintaining benchmark copies.
val workerSources = tasks.register<Sync>("syncWorkerSources") {
    from("../../zk-ban-android/ZKBanAndroid/app/src/main/java") {
        include("com/akakou/zkbanandroid/SwitchWorker.kt", "com/akakou/zkbanandroid/UpdateWorker.kt")
    }
    into(layout.buildDirectory.dir("generated/workerSources"))
    doFirst { check(source.files.size == 2) { "Expected SwitchWorker.kt and UpdateWorker.kt in ../zk-ban-android" } }
}

android {
    namespace = "com.akakou.zkbanandroid.bench"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.akakou.zkbanandroid.bench"
        minSdk = 30
        targetSdk = 35
        versionCode = 1
        versionName = "1.0"

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    buildTypes {
        release {
            isDebuggable = false
            isJniDebuggable = false
            isMinifyEnabled = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
            signingConfig = signingConfigs.getByName("debug")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }
    kotlinOptions {
        jvmTarget = "11"
    }
    buildFeatures {
        compose = true
    }
    sourceSets.getByName("main").java.srcDir(workerSources.map { it.destinationDir })
}

tasks.named("preBuild") { dependsOn(workerSources) }

dependencies {
    implementation(libs.androidx.work.runtime.ktx)
    implementation(libs.androidx.concurrent.futures)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.ui)
    implementation(libs.androidx.ui.graphics)
    implementation(libs.androidx.ui.tooling.preview)
    implementation(libs.androidx.material3)
    testImplementation(libs.junit)
    androidTestImplementation(libs.androidx.junit)
    androidTestImplementation(libs.androidx.work.testing)
    androidTestImplementation(libs.androidx.espresso.core)
    androidTestImplementation(platform(libs.androidx.compose.bom))
    androidTestImplementation(libs.androidx.ui.test.junit4)
    debugImplementation(libs.androidx.ui.tooling)
    debugImplementation(libs.androidx.ui.test.manifest)

    implementation(files("../crypto/zk-ban-bench.aar"))
    implementation(files("../crypto/zk-ban-bench-sources.jar"))
}
