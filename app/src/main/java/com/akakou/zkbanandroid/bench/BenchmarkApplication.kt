package com.akakou.zkbanandroid.bench

import android.app.Application
import androidx.work.Configuration
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import java.util.UUID

class BenchmarkApplication : Application(), Configuration.Provider {
    internal val visibility = AppVisibility()
    val benchmarkScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    var benchmarkJob: Job? = null
    val status = MutableStateFlow("Select a benchmark to start")
    val running = MutableStateFlow(false)
    val phase = MutableStateFlow("idle")
    @Volatile var runToken: String = UUID.randomUUID().toString()
    var backgroundTransitionToken: String? = null

    override fun onCreate() {
        super.onCreate()
        registerActivityLifecycleCallbacks(visibility)
    }

    override val workManagerConfiguration: Configuration
        get() = Configuration.Builder().setWorkerFactory(BenchmarkWorkerFactory()).build()
}
