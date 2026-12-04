package com.akakou.zkbanandroid.bench

import android.content.Context
import android.content.Intent
import android.os.PowerManager
import android.os.SystemClock
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.lifecycle.Lifecycle
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.core.content.ContextCompat
import androidx.work.CoroutineWorker
import androidx.work.ListenableWorker
import androidx.work.WorkerFactory
import androidx.work.WorkerParameters
import androidx.work.testing.TestListenableWorkerBuilder
import androidx.work.workDataOf
import com.google.common.util.concurrent.ListenableFuture
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.flow.first
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.net.InetAddress
import java.net.ServerSocket
import java.net.URL
import com.akakou.zkbanandroid.SwitchWorker
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread

@RunWith(AndroidJUnit4::class)
class MeasuredWorkerTest {
    @Test
    fun foregroundKeepsScreenOnAndManualReopenStaysVisible() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val app = context.applicationContext as BenchmarkApplication
        val previousPhase = app.phase.value
        val previousRunning = app.running.value
        val previousTransition = app.backgroundTransitionToken
        val wasInteractive = context.getSystemService(PowerManager::class.java).isInteractive
        instrumentation.uiAutomation.executeShellCommand("appops set ${context.packageName} MANAGE_EXTERNAL_STORAGE allow").close()
        try {
            setScreenInteractive(true)
            app.running.value = true
            app.phase.value = "foreground"
            ActivityScenario.launch<MainActivity>(Intent(context, MainActivity::class.java)).use { activity ->
                activity.onActivity { it.setShowWhenLocked(true) }
                Thread.sleep(300)
                activity.onActivity {
                    assertTrue(it.window.attributes.flags and WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON != 0)
                }
                // Reopening after the initial automatic transition must stay visible,
                // including when Android recreates the activity.
                app.backgroundTransitionToken = app.runToken
                app.phase.value = "background"
                activity.recreate()
                Thread.sleep(300)
                activity.onActivity {
                    assertEquals(Lifecycle.State.RESUMED, it.lifecycle.currentState)
                    assertTrue(it.window.attributes.flags and WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON == 0)
                }
                assertTrue(app.visibility.snapshot.resumed)
            }
        } finally {
            app.phase.value = previousPhase
            app.running.value = previousRunning
            app.backgroundTransitionToken = previousTransition
            setScreenInteractive(wasInteractive)
        }
    }

    @Test
    fun foregroundTrackingDetectsBriefPausesAndScreenOff() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val visibility = (context.applicationContext as BenchmarkApplication).visibility
        val wasInteractive = context.getSystemService(PowerManager::class.java).isInteractive
        try {
            setScreenInteractive(true)
            ActivityScenario.launch<ComponentActivity>(Intent(context, ComponentActivity::class.java)).use { activity ->
                activity.onActivity { it.setShowWhenLocked(true) }
                activity.moveToState(Lifecycle.State.RESUMED)
                val before = visibility.snapshot
                assertTrue(before.resumed)
                activity.moveToState(Lifecycle.State.STARTED)
                assertTrue(!visibility.snapshot.resumed)
                activity.moveToState(Lifecycle.State.RESUMED)
                assertTrue(visibility.snapshot.resumed)
                assertTrue(visibility.snapshot.pauseCount > before.pauseCount)
                ScreenState(context).use { screen ->
                    val count = screen.screenOffCount
                    setScreenInteractive(false)
                    val deadline = SystemClock.elapsedRealtime() + 5000
                    while (screen.screenOffCount == count && SystemClock.elapsedRealtime() < deadline) Thread.sleep(50)
                    assertTrue(screen.screenOffCount > count)
                }
            }
        } finally {
            setScreenInteractive(wasInteractive)
        }
    }

    class NetworkWorker(
        context: Context,
        params: WorkerParameters,
        private val duringWork: () -> Unit = {},
    ) : CoroutineWorker(context, params) {
        override suspend fun doWork(): Result = withContext(Dispatchers.IO) {
            duringWork()
            if (inputData.getBoolean("retry", false)) return@withContext Result.retry()
            if (inputData.getBoolean("wake_screen", false)) {
                val instrumentation = InstrumentationRegistry.getInstrumentation()
                instrumentation.uiAutomation.executeShellCommand("input keyevent KEYCODE_WAKEUP").close()
                val power = applicationContext.getSystemService(PowerManager::class.java)
                val deadline = SystemClock.elapsedRealtime() + 5000
                while (!power.isInteractive && SystemClock.elapsedRealtime() < deadline) Thread.sleep(50)
                Thread.sleep(300)
            }
            if (inputData.getString("url").isNullOrEmpty()) return@withContext Result.success()
            val connection = URL(requireNotNull(inputData.getString("url"))).openConnection()
            connection.connectTimeout = 5000
            connection.readTimeout = 5000
            connection.getInputStream().use { check(it.readBytes().decodeToString() == "OK") }
            Result.success()
        }
    }

    private fun runWorker(
        measured: Boolean = true,
        retry: Boolean = false,
        url: String = "",
        calls: AtomicInteger = AtomicInteger(),
        attempt: Int = 0,
        requireScreenOff: Boolean = false,
        wakeScreen: Boolean = false,
        requireAppBackground: Boolean = false,
        expectedPeriod: Long = -1,
        duringWork: () -> Unit = {},
    ): ListenableWorker.Result {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val worker = TestListenableWorkerBuilder<MeasuredWorker>(instrumentation.targetContext)
            .setInputData(workDataOf("e2e" to measured, "retry" to retry, "url" to url,
                "require_screen_off" to requireScreenOff, "wake_screen" to wakeScreen,
                "require_app_background" to requireAppBackground, "expected_period" to expectedPeriod))
            .setRunAttemptCount(attempt)
            .setWorkerFactory(object : WorkerFactory() {
                override fun createWorker(context: Context, name: String, params: WorkerParameters): ListenableWorker =
                    MeasuredWorker(context, params, object : ListenableWorker(context, params) {
                        override fun startWork(): ListenableFuture<Result> {
                            calls.incrementAndGet()
                            return NetworkWorker(context, params, duringWork).startWork()
                        }
                    })
            }).build()
        lateinit var future: ListenableFuture<ListenableWorker.Result>
        instrumentation.runOnMainSync { future = worker.startWork() }
        return future.get(10, TimeUnit.SECONDS)
    }

    @Test
    fun includesHttpResponseWaitInLatency() {
        ServerSocket(0, 1, InetAddress.getByName("127.0.0.1")).use { server ->
            server.soTimeout = 5000
            val serving = thread {
                server.accept().use { socket ->
                    val input = socket.getInputStream().bufferedReader()
                    while (!input.readLine().isNullOrEmpty()) { /* Read HTTP headers. */ }
                    Thread.sleep(200)
                    socket.getOutputStream().write("HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nOK".toByteArray())
                }
            }
            val result = runWorker(url = "http://127.0.0.1:${server.localPort}")
            serving.join(5000)
            assertEquals(ListenableWorker.Result.success(result.outputData), result)
            val data = result.outputData
            assertEquals("success", data.getString("worker_result"))
            assertTrue(data.getLong("end_ns", 0) - data.getLong("start_ns", 0) >= 200_000_000L)
        }
    }

    @Test
    fun retryIsRecordedAsFailureWithoutAnotherAttempt() {
        val calls = AtomicInteger()
        val result = runWorker(retry = true, calls = calls)
        assertEquals(ListenableWorker.Result.failure(result.outputData), result)
        assertEquals("retry", result.outputData.getString("worker_result"))
        assertEquals(1, calls.get())
    }

    @Test
    fun scheduledSuccessorsDoNotRunTheProductionWorker() {
        val calls = AtomicInteger()
        assertEquals(ListenableWorker.Result.success(), runWorker(measured = false, calls = calls))
        assertEquals(0, calls.get())
    }

    @Test
    fun changedPeriodCannotBeMeasuredAsTheRequestedOfflineAge() {
        val calls = AtomicInteger()
        val result = runWorker(calls = calls, expectedPeriod = Long.MAX_VALUE)
        assertEquals("period_changed", result.outputData.getString("worker_result"))
        assertEquals(0, calls.get())
    }

    @Test
    fun interruptedSamplesCannotBecomeSuccessfulWarmRuns() {
        val calls = AtomicInteger()
        val result = runWorker(calls = calls, attempt = 1)
        assertEquals(ListenableWorker.Result.failure(result.outputData), result)
        assertEquals("interrupted", result.outputData.getString("worker_result"))
        assertEquals(0, calls.get())
    }

    @Test
    fun screenOffSamplesWaitForTheDisplayAndRejectScreenOn() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val power = instrumentation.targetContext.getSystemService(PowerManager::class.java)
        val wasInteractive = power.isInteractive
        val lock = power.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "zk-ban-bench:screen-test")
        lock.acquire(30_000)
        fun key(key: String) {
            instrumentation.uiAutomation.executeShellCommand("input keyevent $key").close()
            val expected = key == "KEYCODE_WAKEUP"
            val deadline = SystemClock.elapsedRealtime() + 5000
            while (power.isInteractive != expected && SystemClock.elapsedRealtime() < deadline) Thread.sleep(50)
            assertEquals(expected, power.isInteractive)
        }
        try {
            key("KEYCODE_WAKEUP")
            val calls = AtomicInteger()
            val rejected = runWorker(requireScreenOff = true, calls = calls)
            assertEquals("screen_on", rejected.outputData.getString("worker_result"))
            assertEquals(0, calls.get())
            key("KEYCODE_SLEEP")
            val result = runWorker(requireScreenOff = true, calls = calls)
            assertEquals(ListenableWorker.Result.success(result.outputData), result)
            assertTrue(result.outputData.getBoolean("screen_off_at_start", false))
            assertTrue(result.outputData.getBoolean("screen_off_at_end", false))
            assertEquals(1, calls.get())
            val interrupted = runWorker(requireScreenOff = true, wakeScreen = true)
            assertEquals(ListenableWorker.Result.failure(interrupted.outputData), interrupted)
            assertEquals("screen_on", interrupted.outputData.getString("worker_result"))
            assertTrue(interrupted.outputData.getBoolean("screen_on_during_run", false))
        } finally {
            key(if (wasInteractive) "KEYCODE_WAKEUP" else "KEYCODE_SLEEP")
            lock.release()
        }
    }

    @Test
    fun backgroundSamplesRejectVisibleActivitiesAndBriefReturnsToTheApp() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val wasInteractive = context.getSystemService(PowerManager::class.java).isInteractive
        try {
            setScreenInteractive(true)
            ActivityScenario.launch<ComponentActivity>(Intent(context, ComponentActivity::class.java)).use { activity ->
                // Exercise visibility without dismissing the device's keyguard.
                activity.onActivity { it.setShowWhenLocked(true) }
                activity.moveToState(Lifecycle.State.RESUMED)
                val calls = AtomicInteger()
                val visible = runWorker(requireAppBackground = true, calls = calls)
                assertEquals("app_visible", visible.outputData.getString("worker_result"))
                assertEquals(0, calls.get())

                // Paused activities remain visible, including in split-screen mode.
                activity.moveToState(Lifecycle.State.STARTED)
                assertEquals("app_visible", runWorker(requireAppBackground = true).outputData.getString("worker_result"))

                activity.moveToState(Lifecycle.State.CREATED)
                val hidden = runWorker(requireAppBackground = true, calls = calls)
                assertEquals(ListenableWorker.Result.success(hidden.outputData), hidden)
                assertTrue(hidden.outputData.getBoolean("app_background_at_start", false))
                assertTrue(hidden.outputData.getBoolean("app_background_at_end", false))
                assertEquals(1, calls.get())

                val interrupted = runWorker(requireAppBackground = true, duringWork = {
                    activity.moveToState(Lifecycle.State.RESUMED)
                    activity.moveToState(Lifecycle.State.CREATED)
                })
                assertEquals(ListenableWorker.Result.failure(interrupted.outputData), interrupted)
                assertEquals("app_visible", interrupted.outputData.getString("worker_result"))
                assertTrue(interrupted.outputData.getBoolean("app_background_at_end", false))
                assertTrue(interrupted.outputData.getBoolean("app_visible_during_run", false))
            }
        } finally {
            setScreenInteractive(wasInteractive)
        }
    }

    private fun setScreenInteractive(interactive: Boolean) {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val power = instrumentation.targetContext.getSystemService(PowerManager::class.java)
        val key = if (interactive) "KEYCODE_WAKEUP" else "KEYCODE_SLEEP"
        instrumentation.uiAutomation.executeShellCommand("input keyevent $key").close()
        val deadline = SystemClock.elapsedRealtime() + 5000
        while (power.isInteractive != interactive && SystemClock.elapsedRealtime() < deadline) Thread.sleep(50)
        assertEquals(interactive, power.isInteractive)
    }

    @Test
    fun samplesRequireBothScreenOffAndAppInBackground() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val power = context.getSystemService(PowerManager::class.java)
        val wasInteractive = power.isInteractive
        val lock = power.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "zk-ban-bench:background-test")
        lock.acquire(30_000)
        try {
            setScreenInteractive(true)
            ActivityScenario.launch<ComponentActivity>(Intent(context, ComponentActivity::class.java)).use { activity ->
                activity.moveToState(Lifecycle.State.CREATED)
                val calls = AtomicInteger()
                val screenOn = runWorker(requireScreenOff = true, requireAppBackground = true, calls = calls)
                assertEquals("screen_on", screenOn.outputData.getString("worker_result"))
                assertEquals(0, calls.get())

                setScreenInteractive(false)
                val hidden = runWorker(requireScreenOff = true, requireAppBackground = true, calls = calls)
                assertEquals(ListenableWorker.Result.success(hidden.outputData), hidden)
                assertTrue(hidden.outputData.getBoolean("screen_off_at_start", false))
                assertTrue(hidden.outputData.getBoolean("screen_off_at_end", false))
                assertTrue(hidden.outputData.getBoolean("app_background_at_start", false))
                assertTrue(hidden.outputData.getBoolean("app_background_at_end", false))
                assertEquals(1, calls.get())
            }
        } finally {
            setScreenInteractive(wasInteractive)
            lock.release()
        }
    }

    @Test
    fun workFromPreviousRunsCannotStartDuringAnotherMeasurement() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val app = context.applicationContext as BenchmarkApplication
        app.running.value = true
        try {
            val worker = TestListenableWorkerBuilder<MeasuredWorker>(context)
                .setInputData(workDataOf("e2e" to true, "run_token" to "previous-run"))
                .setWorkerFactory(object : WorkerFactory() {
                    override fun createWorker(context: Context, name: String, params: WorkerParameters): ListenableWorker? =
                        BenchmarkWorkerFactory().createWorker(context, SwitchWorker::class.java.name, params)
                }).build()
            lateinit var future: ListenableFuture<ListenableWorker.Result>
            instrumentation.runOnMainSync { future = worker.startWork() }
            assertEquals(ListenableWorker.Result.success(), future.get(5, TimeUnit.SECONDS))
        } finally {
            app.running.value = false
        }
    }

    @Test
    fun coordinatorReportsFailureAndFinishesWithoutLeavingARunningJob() = runBlocking {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val app = context.applicationContext as BenchmarkApplication
        app.status.value = "test-starting"
        ContextCompat.startForegroundService(context,
            Intent(context, BenchmarkService::class.java).putExtra("benchmark", "test-invalid"))
        withTimeout(10_000) {
            app.status.first { it.contains("Unknown benchmark mode: test-invalid") }
            app.running.first { !it }
            app.benchmarkJob?.join()
        }
        assertTrue(app.benchmarkJob?.isCompleted == true)
    }
}
