package com.akakou.zkbanandroid.bench

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION
import android.util.Log
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat

class MainActivity : ComponentActivity() {
    private var started = false
    private var pendingMode: String? = null
    private val notifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) {
        pendingMode?.let { mode -> pendingMode = null; startBenchmark(mode) }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        val app = application as BenchmarkApplication
        setContent {
            val status by app.status.collectAsState()
            val running by app.running.collectAsState()
            val phase by app.phase.collectAsState()
            LaunchedEffect(phase) {
                if (phase == "foreground") {
                    window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                } else {
                    window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                    if (phase == "background" && app.backgroundTransitionToken != app.runToken) {
                        app.backgroundTransitionToken = app.runToken
                        moveTaskToBack(true)
                    }
                }
            }
            Scaffold(modifier = Modifier.fillMaxSize()) { padding ->
                Column(Modifier.fillMaxSize().padding(padding).padding(16.dp)
                    .verticalScroll(rememberScrollState())) {
                    Text(status)
                    if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0) {
                        Text("Debug builds are for functional testing. Use a release APK for performance measurements.")
                    }
                    Text("Legacy benchmarks run with the app visible and the screen on. For E2E benchmarks, the app moves to the background; keep the screen off until completion. The PC runner switches these states automatically.",
                        modifier = Modifier.padding(vertical = 16.dp))
                    for ((mode, label) in listOf(
                        "auth" to "auth (legacy authentication proof generation)",
                        "update" to "update (legacy update proof generation)",
                        "classic" to "Classic (sync, link and verification)",
                        "switch-e2e" to "switch-e2e (screen off, app in background, includes network)",
                        "update-e2e" to "update-e2e (1-day and 90-day offline recovery, includes network)",
                        "all" to "Run all benchmarks in sequence",
                        "crypto" to "All legacy benchmarks",
                    )) {
                        Button(onClick = { requestBenchmark(mode) }, enabled = !running) { Text(label) }
                    }
                }
            }
        }

        if (!Environment.isExternalStorageManager()) {
            val permissionIntent = Intent(
                ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                Uri.parse("package:${this.packageName}")
            )
            this.startActivity(permissionIntent)
        }
    }

    override fun onResume() {
        super.onResume()
        if (started || !Environment.isExternalStorageManager()) return
        started = true
        intent.getStringExtra("benchmark")?.let { requestBenchmark(it) }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        started = false
    }

    private fun requestBenchmark(mode: String) {
        if ((application as BenchmarkApplication).running.value || pendingMode != null) return
        if (!Environment.isExternalStorageManager()) {
            startActivity(Intent(ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:$packageName")))
            return
        }
        if (Build.VERSION.SDK_INT >= 33 && ContextCompat.checkSelfPermission(this,
                Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            pendingMode = mode
            notifications.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            startBenchmark(mode)
        }
    }

    private fun startBenchmark(mode: String) {
        val app = application as BenchmarkApplication
        if (app.benchmarkJob?.isCompleted == false) return
        app.running.value = true
        app.phase.value = "starting"
        app.status.value = "$mode: Starting"
        try {
            ContextCompat.startForegroundService(this, Intent(this, BenchmarkService::class.java)
                .putExtras(intent).putExtra("benchmark", mode))
        } catch (e: Exception) {
            app.running.value = false
            app.phase.value = "idle"
            app.status.value = "Failed to start: ${e.message}"
            Log.e("zk-ban-bench", "Could not start benchmark", e)
        }
    }
}
