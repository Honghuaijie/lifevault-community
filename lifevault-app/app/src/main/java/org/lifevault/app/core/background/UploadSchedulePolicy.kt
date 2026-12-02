package org.lifevault.app.core.background

enum class UploadExecutor { FOREGROUND_WORKER, USER_INITIATED_JOB }
enum class QueueAction { KEEP_RUNNING, RESTART, APPEND }
data class UploadScheduleSpec(val executor: UploadExecutor, val uniqueName: String, val allowMetered: Boolean)
object UploadSchedulePolicy {
    fun action(reason: ScheduleReason, isRunning: Boolean): QueueAction = when {
        reason == ScheduleReason.USER_UPLOAD -> QueueAction.APPEND
        isRunning -> QueueAction.KEEP_RUNNING
        else -> QueueAction.RESTART
    }
    fun forAccount(sdk: Int, accountId: Long): UploadScheduleSpec {
        require(accountId > 0)
        return UploadScheduleSpec(if (sdk >= 34) UploadExecutor.USER_INITIATED_JOB else UploadExecutor.FOREGROUND_WORKER,
            "uploads-account-$accountId", allowMetered = true)
    }
}
