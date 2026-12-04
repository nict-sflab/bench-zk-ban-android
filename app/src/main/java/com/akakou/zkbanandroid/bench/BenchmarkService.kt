package com.akakou.zkbanandroid.bench

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.os.IBinder
import android.os.PowerManager
import android.os.Environment
import android.util.Log
import crypto.Crypto
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.util.concurrent.TimeUnit
import java.util.UUID

class BenchmarkService : Service() {
    private val app get() = application as BenchmarkApplication
    private var wakeLock: PowerManager.WakeLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (app.benchmarkJob?.isCompleted == false) return START_NOT_STICKY
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel("benchmark", "Benchmarks", NotificationManager.IMPORTANCE_LOW))
        manager.createNotificationChannel(NotificationChannel("benchmark-complete", "Benchmark completion and failures", NotificationManager.IMPORTANCE_DEFAULT))
        startForeground(1, notification("Preparing"))
        app.running.value = true
        app.runToken = intent?.getStringExtra("run_token")
            ?.takeIf { it.matches(Regex("[A-Za-z0-9._-]+")) && it != "." && it != ".." }
            ?: UUID.randomUUID().toString()
        app.backgroundTransitionToken = null
        val mode = intent?.getStringExtra("benchmark") ?: "workers"
        // Keep the coordinator alive between WorkManager jobs without waking
        // the display. WorkManager continues to run the original workers.
        wakeLock = getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "$packageName:benchmark").apply {
                acquire(TimeUnit.HOURS.toMillis(2))
            }
        app.benchmarkJob = app.benchmarkScope.launch {
            val path = File(Environment.getExternalStorageDirectory(), "zk-ban")
            val runDirectory = File(path, "runs/${app.runToken}")
            fun status(state: String, error: String? = null) {
                check(runDirectory.isDirectory || runDirectory.mkdirs()) { "Could not create run directory" }
                val json = JSONObject().put("run_token", app.runToken).put("mode", mode)
                    .put("state", state).put("phase", app.phase.value).put("updated_at_ms", System.currentTimeMillis())
                if (error != null) json.put("error", error)
                val temporary = File(runDirectory, "status.tmp")
                temporary.writeText(json.toString() + "\n")
                check(temporary.renameTo(File(runDirectory, "status.json"))) { "Could not save run status" }
            }
            fun retainClient(result: String): String {
                File(runDirectory, "client-results.jsonl").appendText(result)
                return result
            }
            try {
                status("running")
                suspend fun foreground(description: String, benchmark: () -> String): String {
                    app.phase.value = "foreground"
                    status("running")
                    app.visibility.awaitForeground()
                    progress(description)
                    return ScreenState(this@BenchmarkService).use { screen ->
                        val before = app.visibility.snapshot
                        val screenOffCount = screen.screenOffCount
                        check(before.resumed && !screen.isOff) { "Foreground benchmark requires the app resumed and screen on" }
                        val raw = benchmark()
                        val after = app.visibility.snapshot
                        val valid = after.resumed && before.pauseCount == after.pauseCount &&
                            !screen.isOff && screenOffCount == screen.screenOffCount
                        val result = raw.lineSequence().filter { it.isNotBlank() }.map { line ->
                            JSONObject(line).apply {
                                put("execution_mode", "foreground")
                                put("app_resumed_at_start", before.resumed)
                                put("app_resumed_at_end", after.resumed)
                                put("app_paused_during_run", before.pauseCount != after.pauseCount)
                                put("screen_on_at_start", true)
                                put("screen_on_at_end", !screen.isOff)
                                put("screen_off_during_run", screenOffCount != screen.screenOffCount)
                                if (!valid) put("error", "Foreground or screen-on condition was interrupted")
                            }.toString()
                        }.joinToString("\n", postfix = "\n")
                        retainClient(result)
                        for (line in result.lineSequence().filter { it.isNotBlank() }) {
                            val error = JSONObject(line).optString("error")
                            check(error.isEmpty()) { error }
                        }
                        result
                    }
                }
                suspend fun client(operation: String): String = foreground("$operation: Benchmarking legacy proof generation") {
                    Crypto.benchmarkClient(path.path, operation).orEmpty()
                }
                suspend fun crypto(): String = foreground("Benchmarking sync, auth, update and classic ablation") {
                    Crypto.benchmark(path.path).orEmpty()
                }
                suspend fun classic(): String = foreground("Benchmarking Classic sync, link and verification") {
                    Crypto.benchmarkClassic(path.path).orEmpty()
                }
                suspend fun workers(operation: String): String {
                    app.phase.value = "background"
                    status("running")
                    return WorkerBenchmark.run(
                        applicationContext, runDirectory,
                        intent?.getStringExtra("gm_url") ?: "http://172.20.250.58:8080",
                        intent?.getIntExtra("iterations", 5) ?: 5,
                        intent?.getLongExtra("period_ms", 120_000L) ?: 120_000L,
                        intent?.getBooleanExtra("download_keys", false) ?: false,
                        operation, ::progress,
                        (intent?.getStringExtra("offline_days") ?: "1,90").split(',').map { it.toInt() },
                    )
                }
                val result = when (mode) {
                    "auth", "update" -> client(mode)
                    "switch-e2e" -> workers("switch")
                    "update-e2e" -> workers("update")
                    "workers" -> workers("both")
                    "classic" -> classic()
                    "classic-e2e" -> classic() + workers("both")
                    "all" -> crypto() + workers("both")
                    "crypto" -> crypto()
                    else -> error("Unknown benchmark mode: $mode")
                }
                getSharedPreferences("DEFAULT", MODE_PRIVATE).edit().putString("result", result).apply()
                File(runDirectory, "results.jsonl").writeText(result)
                status("complete")
                progress("Benchmark complete: ${runDirectory.path}")
            } catch (e: CancellationException) {
                status("failed", "Benchmark canceled")
                progress("Benchmark canceled")
                throw e
            } catch (e: Exception) {
                status("failed", e.toString())
                Log.e("zk-ban-bench", "Benchmark failed", e)
                progress("Benchmark failed: ${e.message}")
            } finally {
                withContext(NonCancellable + Dispatchers.Main) {
                    releaseWakeLock()
                    app.running.value = false
                    app.phase.value = "idle"
                    manager.notify(1, notification(app.status.value, completed = true))
                    stopForeground(STOP_FOREGROUND_DETACH)
                    stopSelf()
                }
            }
        }
        return START_NOT_STICKY
    }

    private fun notification(text: String, completed: Boolean = false): Notification =
        Notification.Builder(this, if (completed) "benchmark-complete" else "benchmark")
        .setSmallIcon(android.R.drawable.stat_notify_sync)
        .setContentTitle("zk-BAN Benchmark")
        .setContentText(text)
        .setStyle(Notification.BigTextStyle().bigText(text))
        .setContentIntent(PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT))
        .setOngoing(app.running.value)
        .build()

    private fun progress(text: String) {
        app.status.value = text
        Log.i("zk-ban-worker-bench", text)
        getSystemService(NotificationManager::class.java).notify(1, notification(text))
    }

    private fun releaseWakeLock() {
        wakeLock?.let { if (it.isHeld) it.release() }
        wakeLock = null
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        app.benchmarkJob?.cancel()
        stopSelf()
    }

    override fun onDestroy() {
        app.benchmarkJob?.cancel()
        releaseWakeLock()
        super.onDestroy()
    }
}
