package org.lifevault.app.core.upload

import java.io.IOException
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import org.lifevault.app.core.database.UploadPartEntity
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.model.Media
import org.lifevault.app.core.network.ApiFailure
import org.lifevault.app.core.network.FailureKind

class UploadEngine(private val store: UploadTaskStore, private val api: UploadApi,
    private val cos: CosMultipartClient, private val sources: UploadSources,
    private val now: () -> Long = System::currentTimeMillis,
    private val online: () -> Boolean = { true },
    private val progress: (String, Long, Long) -> Unit = { _, _, _ -> },
    private val phase: (String, UploadPhase, Int?) -> Unit = { _, _, _ -> },
    private val failure: (String, Exception) -> Unit = { _, _ -> }) {
    private class SourceFailure(cause: Exception) : IOException("Source unavailable", cause)
    companion object {
        private val slots = Semaphore(3)
        private val running = ConcurrentHashMap.newKeySet<String>()
    }

    suspend fun run(taskId: String) {
        if (!running.add(taskId)) return
        try { slots.withPermit { execute(taskId) } } finally { running.remove(taskId) }
    }

    private suspend fun execute(taskId: String) {
        var task = store.load(taskId) ?: return
        suspend fun save(value: UploadTaskEntity) {
            currentCoroutineContext().ensureActive()
            val updated = value.copy(updatedAt = now())
            if (!store.save(updated)) throw UploadLeaseLost()
            task = updated
        }
        suspend fun finish(media: Media) {
            require(media.id > 0 && media.eventId == task.eventId) { "Invalid confirmed media" }
            save(task.copy(state = "saved", mediaId = media.id, confirmedBytes = task.sizeBytes,
                processingStatus = media.processingStatus, errorCode = null, nextAttemptAt = 0))
            phase(taskId, UploadPhase.SAVED, null)
            try {
                sources.release(task)
                save(task.copy(privatePath = null, sourceUri = null, persistedPermission = false))
            } catch (_: IOException) { /* Retain source metadata so a later cleanup can retry. */ }
        }
        if (task.state == "saved") {
            if (task.privatePath != null || task.sourceUri != null) {
                sources.release(task)
                save(task.copy(privatePath = null, sourceUri = null, persistedPermission = false))
            }
            return
        }
        if (task.state in setOf("failed", "event_unavailable", "source_unavailable", "paused_auth")) return
        if (task.state == "waiting_retry" && now() < task.nextAttemptAt) return
        try {
            if (!online()) { save(task.copy(state = "waiting_network")); phase(taskId, UploadPhase.WAITING_NETWORK, null); return }
            phase(taskId, UploadPhase.AUTHORIZING, null)
            val prepared = api.prepare(task)
            if (prepared.duplicateMediaId != null) {
                require(!prepared.duplicateDeleted) { "Duplicate is in trash" }
                finish(api.getMedia(prepared.duplicateMediaId))
                return
            }
            val sessionId = requireNotNull(prepared.uploadId)
            val scope = requireNotNull(prepared.scope)
            require(sessionId.isNotBlank() && scope.key.isNotBlank())
            if (task.uploadSessionId != null) require(task.uploadSessionId == sessionId)
            if (task.objectKey != null) require(task.objectKey == scope.key && task.bucket == scope.bucket && task.region == scope.region)
            save(task.copy(uploadSessionId = sessionId, objectKey = scope.key, bucket = scope.bucket, region = scope.region))
            if (prepared.uploaded) {
                save(task.copy(state = "confirming"))
                phase(taskId, UploadPhase.CONFIRMING, null)
                finish(api.confirm(sessionId))
                return
            }
            var credential = requireNotNull(prepared.credential)
            suspend fun credential(): UploadCredential {
                currentCoroutineContext().ensureActive()
                if (credential.expiresAt - now() <= 120_000) {
                    val renewed = api.prepare(task)
                    require(renewed.uploadId == sessionId && renewed.scope == scope) { "Credential renewal changed scope" }
                    credential = requireNotNull(renewed.credential)
                    require(credential.expiresAt > now()) { "Credential expired" }
                }
                return credential
            }
            phase(taskId, UploadPhase.CHECKING_SOURCE, null)
            val source = try { sources.open(task) } catch (e: IOException) { throw SourceFailure(e) }
            source.use {
                if (it.size != task.sizeBytes) throw SourceFailure(IOException("Source size changed"))
                var multipart = task.multipartId
                val remote = mutableMapOf<Int, RemotePart>()
                phase(taskId, UploadPhase.CHECKING_PARTS, null)
                if (multipart != null) {
                    try {
                        cos.listParts(scope, credential(), multipart).forEach { part ->
                            val start = (part.number - 1L) * task.partSize
                            val expected = minOf(task.partSize, task.sizeBytes - start)
                            if (part.number in 1..10_000 && expected > 0 && part.size == expected && part.etag.isNotBlank()) remote[part.number] = part
                        }
                    } catch (_: MissingMultipart) { multipart = null }
                }
                if (multipart == null) {
                    multipart = cos.init(scope, credential(), task.mimeType)
                    require(multipart.isNotBlank())
                    val partSize = maxOf(8L * 1024 * 1024, (task.sizeBytes + 9_999) / 10_000)
                    save(task.copy(multipartId = multipart, partSize = partSize, confirmedBytes = 0))
                }
                require(task.partSize in 1..Int.MAX_VALUE.toLong() && task.sizeBytes > 0)
                val count = ((task.sizeBytes + task.partSize - 1) / task.partSize).toInt()
                require(count in 1..10_000)
                var completed = remote.values.sumOf { part -> part.size }
                save(task.copy(state = "uploading", confirmedBytes = completed, errorCode = null))
                progress(taskId, completed, task.sizeBytes)
                for (number in 1..count) {
                    currentCoroutineContext().ensureActive()
                    if (remote.containsKey(number)) continue
                    val offset = (number - 1L) * task.partSize
                    val length = minOf(task.partSize, task.sizeBytes - offset).toInt()
                    phase(taskId, UploadPhase.READING_PART, number)
                    val bytes = try { it.read(offset, length) } catch (e: IOException) { throw SourceFailure(e) }
                    if (bytes.size != length) throw SourceFailure(IOException("Source truncated"))
                    phase(taskId, UploadPhase.SENDING_PART, number)
                    val etag = cos.uploadPart(scope, credential(), multipart, number, bytes) { loaded ->
                        progress(taskId, completed + loaded.coerceIn(0, length.toLong()), task.sizeBytes)
                    }
                    require(etag.isNotBlank())
                    if (!store.savePart(UploadPartEntity(taskId, number, etag, length.toLong()))) throw UploadLeaseLost()
                    remote[number] = RemotePart(number, etag, length.toLong())
                    completed += length
                    save(task.copy(confirmedBytes = completed))
                }
                save(task.copy(state = "confirming"))
                phase(taskId, UploadPhase.MERGING, null)
                cos.complete(scope, credential(), multipart, remote.values.sortedBy { part -> part.number })
            }
            phase(taskId, UploadPhase.CONFIRMING, null)
            finish(api.confirm(sessionId))
        } catch (e: CancellationException) { phase(taskId, UploadPhase.CANCELLED, null); throw e }
        catch (e: UploadLeaseLost) { throw e }
        catch (e: Exception) {
            failure(taskId, e)
            if (task.state == "saved") throw e
            val state = when {
                e is SourceFailure -> "source_unavailable"
                e is ApiFailure && (e.kind == FailureKind.AUTHENTICATION || e.kind == FailureKind.SESSION_CHANGED) -> "paused_auth"
                e is ApiFailure && e.httpStatus == 404 -> "event_unavailable"
                e is ApiFailure && e.code == 40005 -> "failed"
                e is IllegalArgumentException -> "failed"
                !online() -> "waiting_network"
                else -> "waiting_retry"
            }
            val retry = state == "waiting_retry"
            save(task.copy(state = state, retryCount = task.retryCount + if (retry) 1 else 0,
                nextAttemptAt = if (retry) now() + UploadRetryPolicy.delayMillis(task.retryCount, kotlin.random.Random.nextDouble()) else 0,
                errorCode = if (e is ApiFailure) e.code?.toString() ?: e.kind.name else state.uppercase()))
            phase(taskId, when (state) {
                "waiting_retry" -> UploadPhase.WAITING_RETRY
                "waiting_network" -> UploadPhase.WAITING_NETWORK
                else -> UploadPhase.FAILED
            }, null)
        }
    }
}
