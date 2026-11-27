package dev.agentfold.app.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import dev.agentfold.app.MainActivity

class AgentfoldService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureChannel()
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val n: Notification = NotificationCompat.Builder(this, CHANNEL)
            .setContentTitle("Agentfold")
            .setContentText("Listening for agent approvals")
            .setSmallIcon(android.R.drawable.stat_notify_sync)
            .setContentIntent(open)
            .setOngoing(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
        startForeground(42, n)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    private fun ensureChannel() {
        if (Build.VERSION.SDK_INT >= 26) {
            val mgr = getSystemService(NotificationManager::class.java)
            mgr.createNotificationChannel(
                NotificationChannel(CHANNEL, "Agentfold", NotificationManager.IMPORTANCE_DEFAULT),
            )
            mgr.createNotificationChannel(
                NotificationChannel(CHANNEL_ALERT, "Agentfold alerts", NotificationManager.IMPORTANCE_HIGH),
            )
        }
    }

    companion object {
        const val CHANNEL = "agentfold"
        const val CHANNEL_ALERT = "agentfold_alert"

        fun alertPermission(
            context: android.content.Context,
            sessionId: String,
            requestId: String,
            outcome: String,
            title: String,
            body: String,
        ) {
            val noteId = ("perm:$requestId").hashCode()
            val mgr = context.getSystemService(NotificationManager::class.java)
            if (Build.VERSION.SDK_INT >= 26 && mgr.getNotificationChannel(CHANNEL_ALERT) == null) {
                mgr.createNotificationChannel(
                    NotificationChannel(CHANNEL_ALERT, "Agentfold alerts", NotificationManager.IMPORTANCE_HIGH),
                )
            }
            val allow = Intent(context, AllowOnceReceiver::class.java).apply {
                putExtra("session", sessionId)
                putExtra("request", requestId)
                putExtra("outcome", outcome)
                putExtra("note", noteId)
            }
            val action = PendingIntent.getBroadcast(
                context,
                noteId,
                allow,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val open = PendingIntent.getActivity(
                context, noteId + 1, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val n = NotificationCompat.Builder(context, CHANNEL_ALERT)
                .setContentTitle(title)
                .setContentText(body)
                .setSmallIcon(android.R.drawable.stat_sys_warning)
                .setContentIntent(open)
                .addAction(0, "Allow once", action)
                .setAutoCancel(true)
                .build()
            mgr.notify(noteId, n)
        }

        fun alert(context: android.content.Context, title: String, body: String) {
            val mgr = context.getSystemService(NotificationManager::class.java)
            if (Build.VERSION.SDK_INT >= 26 && mgr.getNotificationChannel(CHANNEL_ALERT) == null) {
                mgr.createNotificationChannel(
                    NotificationChannel(CHANNEL_ALERT, "Agentfold alerts", NotificationManager.IMPORTANCE_HIGH),
                )
            }
            val open = PendingIntent.getActivity(
                context, 1, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val n = NotificationCompat.Builder(context, CHANNEL_ALERT)
                .setContentTitle(title)
                .setContentText(body)
                .setSmallIcon(android.R.drawable.stat_sys_warning)
                .setContentIntent(open)
                .setAutoCancel(true)
                .setOnlyAlertOnce(true)
                .build()
            mgr.notify((title + body).hashCode(), n)
        }

        fun showRunning(context: android.content.Context, title: String?) {
            val mgr = context.getSystemService(NotificationManager::class.java)
            if (Build.VERSION.SDK_INT >= 26 && mgr.getNotificationChannel(CHANNEL) == null) {
                mgr.createNotificationChannel(
                    NotificationChannel(CHANNEL, "Agentfold", NotificationManager.IMPORTANCE_DEFAULT),
                )
            }
            val open = PendingIntent.getActivity(
                context, 0, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val text = if (title.isNullOrBlank()) "Listening for agent approvals" else "Working · $title"
            val n = NotificationCompat.Builder(context, CHANNEL)
                .setContentTitle("Agentfold")
                .setContentText(text)
                .setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentIntent(open)
                .setOngoing(true)
                .setPriority(NotificationCompat.PRIORITY_LOW)
                .build()
            mgr.notify(42, n)
        }

        fun notifyNeedsYou(service: Service, title: String, body: String) {
            val open = PendingIntent.getActivity(
                service, 1, Intent(service, MainActivity::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val n = NotificationCompat.Builder(service, CHANNEL_ALERT)
                .setContentTitle(title)
                .setContentText(body)
                .setSmallIcon(android.R.drawable.stat_sys_warning)
                .setContentIntent(open)
                .setAutoCancel(true)
                .build()
            service.getSystemService(NotificationManager::class.java).notify(43, n)
        }
    }
}
