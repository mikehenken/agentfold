package dev.agentfold.app.service

import android.app.NotificationManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import dev.agentfold.app.data.BridgeClient
import dev.agentfold.app.data.HostStore
import kotlinx.coroutines.runBlocking

class AllowOnceReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val pending = goAsync()
        val session = intent.getStringExtra("session").orEmpty()
        val request = intent.getStringExtra("request").orEmpty()
        val outcome = intent.getStringExtra("outcome").orEmpty().ifBlank { "allow-once" }
        val note = intent.getIntExtra("note", 0)
        Thread {
            try {
                val host = HostStore(context.applicationContext).active()
                runBlocking {
                    BridgeClient(host.baseUrl, host.token).resolvePermission(session, request, outcome)
                }
                context.getSystemService(NotificationManager::class.java).cancel(note)
            } catch (_: Exception) {
            } finally {
                pending.finish()
            }
        }.start()
    }
}
