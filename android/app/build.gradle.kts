plugins {
    id("com.android.application")
}

android {
    namespace = "com.example.restorecredentials"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.example.restorecredentials"
        minSdk = 28 // Restore Credentials needs Android 9+
        targetSdk = 36
        versionCode = 1
        versionName = "1.0"

        // 10.0.2.2 is the host machine as seen from the Android emulator.
        buildConfigField("String", "SERVER_URL", "\"http://10.0.2.2:8080\"")
    }

    buildFeatures {
        buildConfig = true
    }
}

dependencies {
    implementation("androidx.credentials:credentials:1.6.0")
    implementation("androidx.credentials:credentials-play-services-auth:1.6.0")
    implementation("androidx.activity:activity-ktx:1.10.1")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.9.4")
}
