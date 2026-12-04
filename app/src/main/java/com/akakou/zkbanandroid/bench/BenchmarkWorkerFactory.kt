package com.akakou.zkbanandroid.bench

import android.content.Context
import android.os.SystemClock
import androidx.concurrent.futures.CallbackToFutureAdapter
import androidx.work.ListenableWorker
import androidx.work.WorkerFactory
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import com.akakou.zkbanandroid.Prover
import com.akakou.zkbanandroid.SwitchWorker
import com.akakou.zkbanandroid.UpdateWorker
import com.google.common.util.concurrent.ListenableFuture
import java.util.concurrent.Executor
import zkbancrypto.Zkbancrypto

class BenchmarkWorkerFactory : WorkerFactory() {
    override fun createWorker(context: Context, name: String, params: WorkerParameters): ListenableWorker? {
        val worker = when (name) {
            SwitchWorker::class.java.name -> SwitchWorker(context, params)
            UpdateWorker::class.java.name -> UpdateWorker(context, params)
            else -> return null
        }
        val app = context.applicationContext as BenchmarkApplication
        val enabled = params.inputData.getBoolean("e2e", false) && app.running.value &&
            params.inputData.getString("run_token") == app.runToken
        if (enabled) {
            Prover.configure(context, requireNotNull(params.inputData.getString("gm_url")),
                params.inputData.getLong("period_ms", 120_000L))
        }
        return MeasuredWorker(context, params, worker, enabled)
    }
}

internal class MeasuredWorker(
    context: Context,
    params: WorkerParameters,
    private val worker: ListenableWorker,
    private val enabled: Boolean = true,
) : ListenableWorker(context, params) {
    private var running: ListenableFuture<Result>? = null

    override fun startWork(): ListenableFuture<Result> = CallbackToFutureAdapter.getFuture { completion ->
        // Production workers schedule their successor. Only explicitly requested
        // samples execute, so those successors cannot warm the next sample's cache.
        if (!enabled || !inputData.getBoolean("e2e", false)) {
            completion.set(Result.success())
        } else if (runAttemptCount != 0) {
            completion.set(Result.failure(workDataOf("worker_result" to "interrupted")))
        } else if (inputData.getLong("expected_period", -1) >= 0 &&
            inputData.getLong("expected_period", -1) != Zkbancrypto.getPeriod()) {
            completion.set(Result.failure(workDataOf("worker_result" to "period_changed")))
        } else {
            val visibility = if (inputData.getBoolean("require_app_background", false)) {
                (applicationContext.applicationContext as BenchmarkApplication).visibility
            } else null
            val visibilityAtStart = visibility?.snapshot
            val startedInBackground = visibilityAtStart?.visible == false
            val screen = if (inputData.getBoolean("require_screen_off", false)) ScreenState(applicationContext) else null
            val startedOff = screen?.isOff ?: false
            val screenOnCount = screen?.screenOnCount ?: 0
            if ((screen != null && !startedOff) || (visibility != null && !startedInBackground)) {
                screen?.close()
                completion.set(Result.failure(workDataOf(
                    "worker_result" to if (screen != null && !startedOff) "screen_on" else "app_visible",
                    "screen_off_at_start" to startedOff,
                    "app_background_at_start" to startedInBackground)))
                return@getFuture "worker-e2e:$id"
            }
            val start = SystemClock.elapsedRealtimeNanos()
            try {
                val future = worker.startWork()
                running = future
                completion.addCancellationListener({ future.cancel(true) }, Executor { it.run() })
                future.addListener({
                    val end = SystemClock.elapsedRealtimeNanos()
                    try {
                        val result = future.get()
                        val endedOff = screen?.isOff ?: false
                        val screenOnDuringRun = screen != null && screen.screenOnCount != screenOnCount
                        val validScreen = screen == null || (endedOff && !screenOnDuringRun)
                        val visibilityAtEnd = visibility?.snapshot
                        val endedInBackground = visibilityAtEnd?.visible == false
                        val appVisibleDuringRun = visibility != null &&
                            visibilityAtEnd?.foregroundCount != visibilityAtStart?.foregroundCount
                        val validVisibility = visibility == null || (endedInBackground && !appVisibleDuringRun)
                        val success = result == Result.success(result.outputData) && validScreen && validVisibility
                        val status = when {
                            !validScreen -> "screen_on"
                            !validVisibility -> "app_visible"
                            success -> "success"
                            result == Result.retry() -> "retry"
                            else -> "failure"
                        }
                        val data = workDataOf("start_ns" to start, "end_ns" to end, "worker_result" to status,
                            "screen_off_at_start" to startedOff, "screen_off_at_end" to endedOff,
                            "screen_on_during_run" to screenOnDuringRun,
                            "app_background_at_start" to startedInBackground,
                            "app_background_at_end" to endedInBackground,
                            "app_visible_during_run" to appVisibleDuringRun)
                        // A retry is a failed sample; never include backoff or a
                        // second attempt in a successful latency measurement.
                        completion.set(if (success) Result.success(data) else Result.failure(data))
                    } catch (e: Exception) {
                        completion.setException(e)
                    } finally {
                        screen?.close()
                    }
                }, Executor { it.run() })
            } catch (e: Exception) {
                screen?.close()
                completion.setException(e)
            }
        }
        "worker-e2e:$id"
    }

    override fun onStopped() {
        running?.cancel(true)
    }
}
