package com.akakou.zkbanandroid.bench

import android.app.Activity
import android.app.Application
import android.os.Bundle
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first

internal class AppVisibility : Application.ActivityLifecycleCallbacks {
    data class Snapshot(val visible: Boolean = false, val foregroundCount: Int = 0,
        val resumed: Boolean = false, val pauseCount: Int = 0)

    private val startedActivities = mutableSetOf<Activity>()
    private val resumedActivities = mutableSetOf<Activity>()
    private val state = MutableStateFlow(Snapshot())
    val snapshot: Snapshot get() = state.value

    suspend fun awaitForeground() { state.first { it.resumed } }

    suspend fun awaitBackground() {
        while (true) {
            val hidden = state.first { !it.visible }
            delay(500)
            if (state.value == hidden) return
        }
    }

    override fun onActivityStarted(activity: Activity) {
        if (startedActivities.add(activity)) {
            val previous = state.value
            state.value = previous.copy(visible = true,
                foregroundCount = previous.foregroundCount + if (previous.visible) 0 else 1)
        }
    }

    override fun onActivityStopped(activity: Activity) {
        startedActivities.remove(activity)
        state.value = state.value.copy(visible = startedActivities.isNotEmpty())
    }

    override fun onActivityDestroyed(activity: Activity) = onActivityStopped(activity)
    override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) = Unit
    override fun onActivityResumed(activity: Activity) {
        resumedActivities.add(activity)
        state.value = state.value.copy(resumed = true)
    }
    override fun onActivityPaused(activity: Activity) {
        resumedActivities.remove(activity)
        val previous = state.value
        val resumed = resumedActivities.isNotEmpty()
        state.value = previous.copy(resumed = resumed,
            pauseCount = previous.pauseCount + if (previous.resumed && !resumed) 1 else 0)
    }
    override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) = Unit
}
