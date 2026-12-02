package org.lifevault.app.feature.uploads

import kotlinx.coroutines.*
import org.lifevault.app.core.background.UploadRuntime
import org.lifevault.app.core.upload.*

/** Account-bound operations; the screen only requests actions, the scheduler runs transfers. */
class UploadTaskActions(private val runtime:UploadRuntime,private val accountId:Long,private val generation:Long) {
    private val dao=runtime.database.uploads()
    private val api=ServerUploadApi(runtime.api)
    private var pollOffset=0
    private val pollRetryAt=mutableMapOf<String,Long>()
    private fun checkSession() {
        val identity=runtime.session.session.value
        check(identity.account?.id==accountId && identity.generation==generation)
    }
    suspend fun retry(id:String):Boolean = withContext(Dispatchers.IO) {
        checkSession()
        val task=dao.get(id,accountId) ?: return@withContext false
        when(retryAction(task)) {
            RetryAction.TRANSFER -> dao.requestTransferRetry(id,accountId,System.currentTimeMillis())==1
            else -> false
        }
    }
    suspend fun reselect(id:String,uri:String):Boolean = withContext(Dispatchers.IO) {
        checkSession()
        val old=dao.get(id,accountId) ?: return@withContext false
        if(old.state!="source_unavailable") return@withContext false
        val source=runtime.sources.prepare(uri)
        var kept=false
        try {
            // Navigation cancellation must not release a source already committed to the queue.
            withContext(NonCancellable) {
                checkSession()
                kept=dao.replaceSource(id,accountId,source.fingerprint.orEmpty(),source.sizeBytes,
                    source.sourceUri,source.privatePath,source.persistedPermission,System.currentTimeMillis())==1
                if(kept) try {ResolverUploadSources(runtime.sources).release(old)}
                    catch(_:java.io.IOException) { /* Queue already preserved. */ }
                    catch(_:SecurityException) { /* The old grant may already be revoked. */ }
            }
            kept
        } finally {if(!kept) withContext(NonCancellable) {runtime.sources.release(source)}}
    }
    suspend fun refreshProcessing():Boolean = withContext(Dispatchers.IO) {
        checkSession()
        val pending=dao.list(accountId).filter {it.state=="saved" && it.mediaId!=null && it.processingStatus in setOf("pending","processing")}
        if(pending.isEmpty()) return@withContext true
        if(!runtime.online()) return@withContext false
        val now=System.currentTimeMillis()
        pollRetryAt.keys.retainAll(pending.map {it.taskId}.toSet())
        var okay=pending.none {(pollRetryAt[it.taskId]?:0)>now}
        // Server processing continues independently; poll only while the App is visible.
        val candidates=pending.filter {(pollRetryAt[it.taskId]?:0)<=now}
        val start=if(candidates.isEmpty()) 0 else pollOffset%candidates.size
        val batch=(candidates.drop(start)+candidates.take(start)).take(20)
        pollOffset=if(candidates.isEmpty()) 0 else (start+batch.size)%candidates.size
        for(task in batch) {
            try {
                checkSession()
                val media=api.getMedia(task.mediaId!!)
                checkSession()
                pollRetryAt.remove(task.taskId)
                if(media.id==task.mediaId && media.eventId==task.eventId && media.processingStatus!=task.processingStatus)
                    dao.updateProcessing(task.taskId,accountId,task.processingStatus,media.processingStatus,System.currentTimeMillis())
            } catch(e:CancellationException) {throw e}
            catch(_:Exception) {okay=false;pollRetryAt[task.taskId]=System.currentTimeMillis()+60_000}
        }
        okay
    }
}
