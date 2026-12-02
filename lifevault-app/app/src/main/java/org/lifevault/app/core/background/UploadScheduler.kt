package org.lifevault.app.core.background

import android.app.job.JobInfo
import android.app.job.JobScheduler
import android.content.ComponentName
import android.content.Context
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.PersistableBundle
import androidx.work.*

enum class ScheduleReason { USER_UPLOAD, APP_VISIBLE, RETRY }
enum class ScheduleResult { SCHEDULED, DEFERRED }

class UploadScheduler(private val context: Context) {
    // Call while an Activity is visible. Rejection leaves the durable queue intact for its next visit.
    fun schedule(accountId: Long, reason: ScheduleReason): ScheduleResult {
        if (UploadProcessState.installing || UploadProcessState.isHeld(accountId)) return ScheduleResult.DEFERRED
        if (reason == ScheduleReason.USER_UPLOAD || reason == ScheduleReason.RETRY)
            UploadProcessState.notifyQueueChanged(accountId)
        val spec = UploadSchedulePolicy.forAccount(Build.VERSION.SDK_INT, accountId)
        val action = UploadSchedulePolicy.action(reason, UploadProcessState.isRunning(accountId))
        if (action == QueueAction.KEEP_RUNNING) return ScheduleResult.SCHEDULED
        return try {
            if (Build.VERSION.SDK_INT >= 34) {
                val scheduler = context.getSystemService(JobScheduler::class.java).forNamespace(spec.uniqueName)
                val extras = PersistableBundle().apply { putLong("accountId", accountId); putString("reason", reason.name) }
                val request = JobInfo.Builder(1, ComponentName(context, UidtUploadService::class.java))
                    .setUserInitiated(true).setRequiredNetwork(NetworkRequest.Builder()
                        .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).build())
                    .setExtras(extras).build()
                if (scheduler.schedule(request) == JobScheduler.RESULT_SUCCESS) ScheduleResult.SCHEDULED else ScheduleResult.DEFERRED
            } else {
                val request = OneTimeWorkRequestBuilder<ForegroundUploadWorker>()
                    .setInputData(workDataOf("accountId" to accountId))
                    .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()).build()
                // A visible reopen must not wait behind an old process's retry chain.
                // New selections still append, avoiding the last-scan enqueue race.
                val policy = if (action == QueueAction.RESTART) ExistingWorkPolicy.REPLACE else ExistingWorkPolicy.APPEND_OR_REPLACE
                WorkManager.getInstance(context).enqueueUniqueWork(spec.uniqueName, policy, request)
                ScheduleResult.SCHEDULED
            }
        } catch (_: IllegalStateException) { ScheduleResult.DEFERRED }
        catch (_: SecurityException) { ScheduleResult.DEFERRED }
    }

    fun cancel(accountId: Long) {
        val spec = UploadSchedulePolicy.forAccount(Build.VERSION.SDK_INT, accountId)
        if (Build.VERSION.SDK_INT >= 34) context.getSystemService(JobScheduler::class.java).forNamespace(spec.uniqueName).cancel(1)
        WorkManager.getInstance(context).cancelUniqueWork(spec.uniqueName)
    }
}
