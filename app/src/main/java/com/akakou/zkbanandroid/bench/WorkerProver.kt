package com.akakou.zkbanandroid

import android.content.Context
import android.os.Environment
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import zkbancrypto.Zkbancrypto
import java.util.Base64

// The shared workers only need these two operations from the production Prover.
class Prover {
    companion object {
        var PERIOD_MILLIS = 120_000L
            private set
        private val credentialMutex = Mutex()
        private var gmURLBase = "http://172.20.250.58:8080"

        fun configure(context: Context, gmURL: String, periodMillis: Long) {
            gmURLBase = gmURL.trimEnd('/')
            PERIOD_MILLIS = periodMillis
            Zkbancrypto.setPath(Environment.getExternalStorageDirectory().path + "/zk-ban/")
            Zkbancrypto.setCachePath(context.noBackupFilesDir.path)
            Zkbancrypto.setPeriodUnit(periodMillis * 1_000_000)
        }

        fun hasCredential(context: Context): Boolean =
            context.getSharedPreferences("default", Context.MODE_PRIVATE).contains("credential")
    }

    suspend fun switch(context: Context) = credentialMutex.withLock {
        val preferences = context.getSharedPreferences("default", Context.MODE_PRIVATE)
        val gpkRaw = Base64.getDecoder().decode(preferences.getString("gpk", ""))
        val signerRaw = Base64.getDecoder().decode(preferences.getString("credential", ""))
        Zkbancrypto.switch_(signerRaw, gpkRaw, gmURLBase)
    }

    suspend fun update(context: Context) = credentialMutex.withLock {
        val preferences = context.getSharedPreferences("default", Context.MODE_PRIVATE)
        val gpkRaw = Base64.getDecoder().decode(preferences.getString("gpk", ""))
        val signerRaw = Base64.getDecoder().decode(preferences.getString("credential", ""))
        val newSignerRaw = Zkbancrypto.requestUpdate(signerRaw, gpkRaw, "${gmURLBase}/update-credential")
        if (newSignerRaw.contentEquals(signerRaw)) return@withLock
        check(preferences.edit()
            .putString("credential", Base64.getEncoder().encodeToString(newSignerRaw))
            .commit()) { "Could not save updated credential" }
    }
}
