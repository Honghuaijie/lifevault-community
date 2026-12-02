package org.lifevault.app.core.update

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import androidx.work.*
import java.io.File
import java.util.UUID
import kotlinx.coroutines.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import org.lifevault.app.MainActivity
import org.lifevault.app.R

class UpdateDownloads(private val context: Context) {
    private val prefs = context.getSharedPreferences("app-updates", Context.MODE_PRIVATE)
    val manager: WorkManager = WorkManager.getInstance(context)
    fun recordCheck(manifest: UpdateManifest?) {
        manifest?.let(::validateUpdateManifest)
        if (manifest == selected()) return
        // A successful check is authoritative, including a withdrawn release.
        val edit = prefs.edit().remove("work")
        if (manifest == null) edit.remove("manifest") else edit.putString("manifest", manifest.toJson())
        check(edit.commit()) { "无法保存更新信息，请重试" }
    }
    fun selected(): UpdateManifest? = runCatching { parseUpdateManifest(prefs.getString("manifest", null)!!) }.getOrNull()
    fun workId(): UUID? = runCatching { UUID.fromString(prefs.getString("work", null)) }.getOrNull()
    fun file(manifest: UpdateManifest) = File(context.cacheDir, "verified-updates/${manifest.sha256.lowercase()}.apk")
    fun start(manifest: UpdateManifest): UUID {
        validateUpdateManifest(manifest)
        val json = manifest.toJson()
        require(json.toByteArray().size <= 9000) { "更新说明过长，请稍后重试" }
        val request = OneTimeWorkRequestBuilder<UpdateDownloadWorker>()
            .setInputData(workDataOf("manifest" to json))
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 15, java.util.concurrent.TimeUnit.SECONDS)
            .build()
        // Persist before enqueue. A killed process can reopen the selected release and explicitly retry.
        check(prefs.edit().putString("manifest", json).putString("work", request.id.toString()).commit())
        manager.enqueueUniqueWork(WORK, ExistingWorkPolicy.REPLACE, request)
        return request.id
    }
    companion object { const val WORK = "lifevault-app-update" }
}

class UpdateDownloadWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result = withContext(Dispatchers.IO) {
        // Replacement work waits until the previous cancelled writer has closed its file.
        writer.withLock {
            val manifest = runCatching { parseUpdateManifest(inputData.getString("manifest")!!) }
                .getOrElse { return@withLock Result.failure(workDataOf("error" to "更新信息无效，请重新检查更新")) }
            val file = UpdateDownloads(applicationContext).file(manifest)
            val etag = File(file.path + ".etag")
            try {
                val foreground = notification()
                setForeground(if (Build.VERSION.SDK_INT >= 29)
                    ForegroundInfo(4202, foreground, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
                    else ForegroundInfo(4202, foreground))
                val job = currentCoroutineContext()
                var last = 0L
                httpUpdateDownloader().download(manifest, file, etag) { done ->
                    job.ensureActive()
                    val now = android.os.SystemClock.elapsedRealtime()
                    if (now - last >= 300 || done == manifest.apkSize) {
                        last = now
                        setProgressAsync(workDataOf("done" to done, "total" to manifest.apkSize))
                    }
                }
                job.ensureActive()
                if (!UpdateInstaller(applicationContext).verify(file, manifest)) {
                    file.delete(); etag.delete()
                    return@withLock Result.failure(workDataOf("error" to "安装包校验失败，请重新下载"))
                }
                Result.success()
            } catch (e: CancellationException) { throw e }
            catch (_: java.io.IOException) {
                if (runAttemptCount < 3) Result.retry()
                else Result.failure(workDataOf("error" to "下载中断，已保留进度，可继续下载"))
            } catch (_: Exception) {
                Result.failure(workDataOf("error" to "暂时无法完成更新，请重试"))
            }
        }
    }
    private fun notification(): Notification {
        val context = applicationContext
        context.getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel("app-updates", "应用更新", NotificationManager.IMPORTANCE_LOW))
        return Notification.Builder(context, "app-updates").setSmallIcon(R.drawable.ic_launcher)
            .setContentTitle("正在下载 LifeVault 更新").setContentText("下载完成后，在“我的”中确认安装")
            .setOngoing(true).setOnlyAlertOnce(true).setProgress(0, 0, true)
            .setContentIntent(PendingIntent.getActivity(context, 14, Intent(context, MainActivity::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)).build()
    }
    companion object { private val writer = Mutex() }
}
