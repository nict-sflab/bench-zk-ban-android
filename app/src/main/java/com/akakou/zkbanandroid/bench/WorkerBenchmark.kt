package com.akakou.zkbanandroid.bench

import android.content.Context
import android.content.pm.ApplicationInfo
import android.os.Build
import android.util.Log
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequest
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkInfo
import androidx.work.WorkManager
import androidx.work.workDataOf
import com.akakou.zkbanandroid.Prover
import com.akakou.zkbanandroid.SwitchWorker
import com.akakou.zkbanandroid.UpdateWorker
import crypto.Crypto
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import org.json.JSONObject
import zkbancrypto.Zkbancrypto
import java.io.File
import java.util.Base64
import java.util.UUID

object WorkerBenchmark {
    suspend fun run(
        context: Context,
        outputDirectory: File,
        gmURL: String,
        iterations: Int = 5,
        periodMillis: Long = 120_000L,
        downloadKeys: Boolean = false,
        operation: String = "both",
        progress: (String) -> Unit = {},
        offlineDays: List<Int> = listOf(1, 90),
    ): String = withContext(Dispatchers.IO) {
        val operations = when (operation) {
            "switch", "update" -> listOf(operation)
            "both" -> listOf("switch", "update")
            else -> error("Unknown worker operation: $operation")
        }
        require(iterations > 0) { "iterations must be positive" }
        require(offlineDays.isNotEmpty() && offlineDays.all { it == 1 || it == 90 } &&
            offlineDays.distinct().size == offlineDays.size) { "offline_days must be 1, 90, or 1,90" }
        require(periodMillis >= 40 && periodMillis <= Long.MAX_VALUE / 1_000_000) { "Invalid period_ms" }
        require(gmURL.startsWith("http://") || gmURL.startsWith("https://")) { "Invalid gm_url" }
        check(outputDirectory.isDirectory || outputDirectory.mkdirs()) { "Could not create result directory" }
        val base = gmURL.trimEnd('/')
        val app = context.applicationContext as BenchmarkApplication
        Prover.configure(context, base, periodMillis)
        val manager = WorkManager.getInstance(context)
        val results = mutableListOf<String>()
        fun record(result: JSONObject) {
            val line = result.toString()
            results.add(line)
            Log.i("zk-ban-worker-bench", line)
            File(outputDirectory, "worker-e2e-results.jsonl").appendText(line + "\n")
        }
        try {
            cancelWorkers(manager)
            val clockOffsetMillis = Crypto.synchronizeWorkerClock(base)
            Log.i("zk-ban-worker-bench", "phase=align-gm-clock offset_ms=$clockOffsetMillis")
            if (downloadKeys) {
                Log.i("zk-ban-worker-bench", "phase=download-keys")
                Zkbancrypto.downloadProvingKeys("$base/proving-keys")
            }
            val gpk = Zkbancrypto.fetchGroupPublicKey("$base/group-public-key")
            for (operation in operations) {
                for (days in if (operation == "update") offlineDays else listOf(0)) {
                    repeat(iterations) { sample ->
                        val label = if (operation == "update") "update D=$days" else operation
                        Log.i("zk-ban-worker-bench", "operation=$operation offline_days=$days sample=${sample + 1} phase=prepare")
                        cancelWorkers(manager)
                        progress("$label ${sample + 1}/$iterations: Return to the home screen and turn off the screen. Keep the screen off and leave the app in the background until the benchmark finishes.")
                        do {
                            app.visibility.awaitBackground()
                            ScreenState(context).use { it.awaitOff() }
                        } while (app.visibility.snapshot.visible)
                        // Leave a full half-period for the measured worker and
                        // avoid the one-second precision limit of HTTP Date.
                        val intoPeriod = (System.currentTimeMillis() + clockOffsetMillis) % periodMillis
                        val boundaryMargin = minOf(2_000L, periodMillis / 10)
                        if (intoPeriod < boundaryMargin) {
                            delay(boundaryMargin - intoPeriod)
                        } else if (intoPeriod > periodMillis / 2) {
                            delay(periodMillis - intoPeriod + boundaryMargin)
                        }
                        // A new identity also prevents the GM from returning an
                        // already-issued next credential during the update sample.
                        val signer = if (operation == "update") {
                            Crypto.requestOfflineWorkerCredential(base, days.toLong())
                        } else {
                            Zkbancrypto.requestJoin("debug-${UUID.randomUUID()}", "$base/issue-credential")
                        }
                        val credentialPeriod = Crypto.workerCredentialPeriod(signer)
                        check(context.getSharedPreferences("default", Context.MODE_PRIVATE).edit()
                            .clear()
                            .putString("credential", Base64.getEncoder().encodeToString(signer))
                            .putString("gpk", Base64.getEncoder().encodeToString(gpk))
                            .commit()) { "Could not save benchmark credential" }
                        Crypto.resetWorkerCache(context.noBackupFilesDir.path)
                        val period = Zkbancrypto.getPeriod()
                        check(period - credentialPeriod == days.toLong()) { "Credential age changed during preparation; rerun this sample" }
                        progress("$label ${sample + 1}/$iterations: Benchmarking with the screen off and the app in the background")
                        val input = workDataOf("e2e" to true, "gm_url" to base,
                            "period_ms" to periodMillis, "require_screen_off" to true,
                            "require_app_background" to true, "run_token" to app.runToken,
                            "expected_period" to period)
                        val request: OneTimeWorkRequest = if (operation == "switch") {
                            OneTimeWorkRequestBuilder<SwitchWorker>()
                                .setInputData(input).build()
                        } else {
                            OneTimeWorkRequestBuilder<UpdateWorker>()
                                .setInputData(input).build()
                        }
                        manager.enqueueUniqueWork("$operation-worker", ExistingWorkPolicy.REPLACE, request).result.get()
                        val info = manager.getWorkInfoByIdFlow(request.id).filterNotNull().first { it.state.isFinished }
                        val start = info.outputData.getLong("start_ns", 0)
                        val end = info.outputData.getLong("end_ns", 0)
                        val updatedSigner = Base64.getDecoder().decode(context.getSharedPreferences("default", Context.MODE_PRIVATE)
                            .getString("credential", ""))
                        val updatedPeriod = Crypto.workerCredentialPeriod(updatedSigner)
                        val credentialUpdated = operation != "update" ||
                            (!updatedSigner.contentEquals(signer) && updatedPeriod >= period)
                        val periods = runCatching { Crypto.workerPeriodCount(context.noBackupFilesDir.path) }.getOrNull()
                        val success = info.state == WorkInfo.State.SUCCEEDED && end > start && start > 0 &&
                            credentialUpdated && periods != null && periods > 0
                        val workerResult = info.outputData.getString("worker_result") ?: "stopped"
                        val failureReason = when (workerResult) {
                            "screen_on" -> "This sample was invalidated because the screen turned on. Return to the home screen, turn off the screen, and run the benchmark again."
                            "app_visible" -> "This sample was invalidated because the app became visible. Return to the home screen, turn off the screen, and run the benchmark again."
                            "period_changed" -> "The GM period changed before the worker started; rerun this sample"
                            else -> if (!credentialUpdated) "Worker did not persist a credential for the recovery period"
                                else if (periods == null || periods <= 0) "Could not read T from the worker's sync proof cache"
                                else "$operation worker failed; see worker-e2e-results.jsonl and logcat"
                        }
                        val result = JSONObject()
                            .put("benchmark", "zkban-$operation-worker-e2e")
                            .put("scope", "worker-start-to-finish")
                            .put("operation", operation)
                            .put("execution_mode", "background")
                            .put("D", days)
                            .put("T", periods ?: JSONObject.NULL)
                            .put("T_source", "sync-proof-cache")
                            .put("offline_days", days)
                            .put("offline_periods", period - credentialPeriod)
                            .put("offline_simulation", if (operation == "update") "historical-credential" else "none")
                            .put("credential_period_before", credentialPeriod)
                            .put("credential_period_after", updatedPeriod)
                            .put("run_token", app.runToken)
                            .put("sample", sample + 1)
                            .put("iterations", 1)
                            .put("warmups", 0)
                            .put("cache", "empty")
                            .put("fresh_credential", true)
                            .put("includes_network", true)
                            .put("app_background_at_start", info.outputData.getBoolean("app_background_at_start", false))
                            .put("app_background_at_end", info.outputData.getBoolean("app_background_at_end", false))
                            .put("app_visible_during_run", info.outputData.getBoolean("app_visible_during_run", false))
                            .put("screen_off_at_start", info.outputData.getBoolean("screen_off_at_start", false))
                            .put("screen_off_at_end", info.outputData.getBoolean("screen_off_at_end", false))
                            .put("screen_on_during_run", info.outputData.getBoolean("screen_on_during_run", false))
                            .put("clock", "CLOCK_BOOTTIME")
                            .put("period_clock", "gm-http-date")
                            .put("period_clock_offset_ms", clockOffsetMillis)
                            .put("start_ns", if (start > 0) start else JSONObject.NULL)
                            .put("end_ns", if (end > 0) end else JSONObject.NULL)
                            .put("gm_url", base)
                            .put("period_ms", periodMillis)
                            .put("period", period)
                            .put("worker_id", request.id.toString())
                            .put("worker_state", info.state.name)
                            .put("worker_result", workerResult)
                            .put("device", Build.MODEL)
                            .put("sdk", Build.VERSION.SDK_INT)
                            .put("debuggable", context.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0)
                        if (success) {
                            result.put("ns_per_op", end - start)
                        } else {
                            result.put("error", failureReason)
                        }
                        record(result)
                        check(success) { failureReason }
                    }
                }
            }
        } catch (e: Exception) {
            record(JSONObject().put("benchmark", "zkban-worker-e2e").put("error", e.toString()))
            throw e
        } finally {
            cancelWorkers(manager)
            Log.i("zk-ban-worker-bench", "=== WORKER BENCHMARK SUMMARY BEGIN ===")
            results.forEach { Log.i("zk-ban-worker-bench", it) }
            Log.i("zk-ban-worker-bench", "=== WORKER BENCHMARK SUMMARY END ===")
        }
        results.joinToString("\n", postfix = "\n")
    }

    private fun cancelWorkers(manager: WorkManager) {
        manager.cancelUniqueWork("switch-worker").result.get()
        manager.cancelUniqueWork("update-worker").result.get()
    }
}
