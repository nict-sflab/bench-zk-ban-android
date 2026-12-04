package com.akakou.zkbanandroid.bench

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.PowerManager
import androidx.core.content.ContextCompat
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import java.io.Closeable
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicBoolean

internal class ScreenState(private val context: Context) : Closeable {
    private val power = context.getSystemService(PowerManager::class.java)
    private val interactive = MutableStateFlow(power.isInteractive)
    private val turnOns = AtomicInteger()
    private val turnOffs = AtomicInteger()
    private val closed = AtomicBoolean()
    val isOff: Boolean get() = !power.isInteractive
    val screenOnCount: Int get() = turnOns.get()
    val screenOffCount: Int get() = turnOffs.get()
    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action == Intent.ACTION_SCREEN_ON) turnOns.incrementAndGet()
            if (intent.action == Intent.ACTION_SCREEN_OFF) turnOffs.incrementAndGet()
            interactive.value = power.isInteractive
        }
    }

    init {
        ContextCompat.registerReceiver(context, receiver, IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_SCREEN_OFF)
        }, ContextCompat.RECEIVER_NOT_EXPORTED)
        interactive.value = power.isInteractive
    }

    suspend fun awaitOff() {
        while (true) {
            interactive.first { !it }
            delay(500)
            if (isOff) return
        }
    }

    override fun close() {
        if (closed.compareAndSet(false, true)) context.unregisterReceiver(receiver)
    }
}
