package org.lifevault.app.core.background

import android.app.job.JobParameters
import android.app.job.JobService
import androidx.annotation.RequiresApi
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.sample

@RequiresApi(34)
@OptIn(FlowPreview::class)
class UidtUploadService : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val executions = mutableMapOf<JobParameters, Job>()

    override fun onStartJob(params: JobParameters): Boolean {
        val accountId = params.extras.getLong("accountId", 0)
        if (accountId <= 0) return false
        setNotification(params, UploadNotifications.ID, UploadNotifications.create(this), JOB_END_NOTIFICATION_POLICY_REMOVE)
        executions[params] = scope.launch {
            val progress = MutableStateFlow(0L to 0L)
            val notifications = launch {
                progress.sample(1000).collectLatest { (done, total) ->
                    setNotification(params, UploadNotifications.ID, UploadNotifications.create(this@UidtUploadService, done, total),
                        JOB_END_NOTIFICATION_POLICY_REMOVE)
                }
            }
            var retry = false
            try {
                val outcome = UploadRuntime.get(applicationContext).run(accountId) { _, done, total -> progress.value = done to total }
                retry = outcome == RunOutcome.RETRY || outcome == RunOutcome.ALREADY_RUNNING
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { retry = true }
            finally {
                notifications.cancel()
                executions.remove(params)
                if (isActive) jobFinished(params, retry)
            }
        }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        executions.remove(params)?.cancel()
        return params.stopReason != JobParameters.STOP_REASON_USER
    }
    override fun onDestroy() { scope.cancel(); super.onDestroy() }
}
