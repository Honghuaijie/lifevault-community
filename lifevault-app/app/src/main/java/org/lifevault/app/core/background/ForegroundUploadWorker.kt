package org.lifevault.app.core.background

import android.content.Context
import android.content.pm.ServiceInfo
import android.os.Build
import androidx.work.CoroutineWorker
import androidx.work.ForegroundInfo
import androidx.work.WorkerParameters
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.sample
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch

@OptIn(FlowPreview::class)
class ForegroundUploadWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    private fun info(done: Long = 0, total: Long = 0): ForegroundInfo {
        val notification = UploadNotifications.create(applicationContext, done, total)
        return if (Build.VERSION.SDK_INT >= 29) ForegroundInfo(UploadNotifications.ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
            else ForegroundInfo(UploadNotifications.ID, notification)
    }
    override suspend fun doWork(): Result = coroutineScope {
        val accountId = inputData.getLong("accountId", 0)
        if (accountId <= 0) return@coroutineScope Result.failure()
        try {
            setForeground(info())
            val progress = MutableStateFlow(0L to 0L)
            val notifications = launch { progress.sample(1000).collectLatest { (done, total) -> setForeground(info(done, total)) } }
            try {
                when (UploadRuntime.get(applicationContext).run(accountId) { _, done, total -> progress.value = done to total }) {
                    RunOutcome.RETRY, RunOutcome.ALREADY_RUNNING -> Result.retry()
                    else -> Result.success()
                }
            } finally { notifications.cancel() }
        } catch (e: CancellationException) { throw e }
        catch (_: SecurityException) { Result.failure() }
        catch (_: IllegalStateException) { Result.failure() }
        catch (_: Exception) { Result.retry() }
    }
}
