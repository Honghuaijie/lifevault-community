package org.lifevault.app.core.background

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import org.lifevault.app.MainActivity
import org.lifevault.app.R

object UploadNotifications {
    const val ID = 4201
    private const val CHANNEL = "uploads"
    fun create(context: Context, completed: Long = 0, total: Long = 0): Notification {
        context.getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, "影像上传", NotificationManager.IMPORTANCE_LOW))
        return Notification.Builder(context, CHANNEL).setSmallIcon(R.drawable.ic_launcher)
            .setContentTitle("正在上传影像").setContentText("点此查看上传进度")
            .setOngoing(true).setOnlyAlertOnce(true)
            .setProgress(100, if (total > 0) (100.0 * completed / total).toInt().coerceIn(0, 100) else 0, total <= 0)
            .setContentIntent(PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)).build()
    }
}
