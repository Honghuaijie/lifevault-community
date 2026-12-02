package org.lifevault.app.feature.uploads

import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.upload.UploadObservation

enum class UploadFilter(val label:String) { ALL("全部"), ACTIVE("上传中"), SAVED("已保存"), ATTENTION("需处理") }
enum class RetryAction { TRANSFER, PROCESSING_INFO, RESELECT, SIGN_IN, NONE }
data class UploadSummary(val totalTasks:Int,val completedTasks:Int,val savedMedia:Int,val duplicateTasks:Int,val unconfirmedTasks:Int)
fun uploadSummary(tasks:List<UploadTaskEntity>,eventId:Long?):UploadSummary {
    val scoped=tasks.filter {eventId==null || it.eventId==eventId}
    val completed=scoped.filter {it.state=="saved"}
    val confirmed=completed.filter {it.mediaId!=null}
    val savedMedia=confirmed.distinctBy {it.eventId to it.mediaId}.size
    return UploadSummary(scoped.size,completed.size,savedMedia,confirmed.size-savedMedia,completed.size-confirmed.size)
}
fun sharedSavedMediaTaskCount(task:UploadTaskEntity,tasks:List<UploadTaskEntity>):Int =
    if(task.state!="saved" || task.mediaId==null) 0 else tasks.count {
        it.state=="saved" && it.eventId==task.eventId && it.mediaId==task.mediaId
    }
fun retryAction(task:UploadTaskEntity):RetryAction = when {
    task.state=="saved" && task.processingStatus=="failed" -> RetryAction.PROCESSING_INFO
    task.state in setOf("failed","waiting_retry","waiting_network","event_unavailable") -> RetryAction.TRANSFER
    task.state=="source_unavailable" -> RetryAction.RESELECT
    task.state=="paused_auth" -> RetryAction.SIGN_IN
    else -> RetryAction.NONE
}
fun filterUploads(tasks:List<UploadTaskEntity>,filter:UploadFilter,eventId:Long?):List<UploadTaskEntity> = tasks.filter {
    (eventId==null || it.eventId==eventId) && when(filter) {
        UploadFilter.ALL -> true
        UploadFilter.SAVED -> it.state=="saved"
        UploadFilter.ACTIVE -> it.state in setOf("preparing","queued","uploading","confirming","waiting_retry","waiting_network")
        UploadFilter.ATTENTION -> retryAction(it)!=RetryAction.NONE
    }
}
fun uploadedBytes(task:UploadTaskEntity,live:UploadObservation?):Long = when {
    task.state=="saved" -> task.sizeBytes
    task.state in setOf("uploading","confirming") && live!=null && live.total==task.sizeBytes -> live.bytes
    else -> task.confirmedBytes
}.coerceIn(0,task.sizeBytes.coerceAtLeast(0))
