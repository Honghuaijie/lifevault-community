package org.lifevault.app.core.upload

import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.lifevault.app.core.database.UploadPartEntity
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.media.SeekableSource
import org.lifevault.app.core.model.Media
import org.junit.Assert.*
import org.junit.Test

class UploadEngineTest {
    private var task = UploadTaskEntity("task", 1, 2, sizeBytes = 8_388_611, state = "queued",
        mimeType = "video/mp4", fingerprint = "hash", uploadSessionId = "session", objectKey = "key",
        bucket = "bucket", region = "region", multipartId = "multipart")
    private var time = 1_000L
    private val parts = mutableMapOf<Int, RemotePart>()
    private val sent = mutableListOf<Int>()
    private var initCount = 0
    private var completeCount = 0
    private var released = false
    private var uploaded = false
    private var duplicate: Long? = null
    private var losePart = false
    private var loseConfirm = false
    private var loseComplete = false
    private var sourceMissing = false
    private var missingMultipart = false
    private var expiredCredential = false
    private var prepareCount = 0
    private var prepareFailure: Exception? = null
    private var changeKey = false
    private var offline = false
    private var renewOnce = false
    private var expireDuringPart = false
    private var readFailsAt: Long? = null
    private val usedCredentials = mutableListOf<Long>()
    private val media = Media(99, 2, "video", "pending", "video.mp4", task.sizeBytes, "")
    private val store = object : UploadTaskStore {
        override suspend fun load(taskId: String) = task
        override suspend fun save(task: UploadTaskEntity): Boolean { this@UploadEngineTest.task = task; return true }
        override suspend fun savePart(part: UploadPartEntity) = true
    }
    private val api = object : UploadApi {
        override suspend fun prepare(task: UploadTaskEntity): PreparedUpload {
            prepareCount++
            prepareFailure?.let { throw it }
            return PreparedUpload("session", ObjectScope("bucket", "region", if (changeKey && prepareCount > 1) "wrong" else "key"),
                UploadCredential("id", "secret", "token", if (expiredCredential || (renewOnce && prepareCount == 1)) 0 else Long.MAX_VALUE), uploaded, duplicate)
        }
        override suspend fun confirm(uploadId: String): Media {
            if (loseConfirm) { loseConfirm = false; throw IOException("confirmation response lost") }
            return media
        }
        override suspend fun getMedia(id: Long) = media
    }
    private val cos = object : CosMultipartClient {
        override suspend fun init(scope: ObjectScope, credential: UploadCredential, mimeType: String): String { initCount++; return "new" }
        override suspend fun listParts(scope: ObjectScope, credential: UploadCredential, multipartId: String): List<RemotePart> {
            if (missingMultipart) { missingMultipart = false; throw MissingMultipart() }
            return parts.values.toList()
        }
        override suspend fun uploadPart(scope: ObjectScope, credential: UploadCredential, multipartId: String,
            number: Int, bytes: ByteArray, progress: (Long) -> Unit): String {
            sent += number
            usedCredentials += credential.expiresAt
            if (expireDuringPart && number == 2) { expireDuringPart = false; throw IOException("simulated COS expired token") }
            parts[number] = RemotePart(number, "etag$number", bytes.size.toLong())
            if (losePart) { losePart = false; throw IOException("part response lost") }
            return "etag$number"
        }
        override suspend fun complete(scope: ObjectScope, credential: UploadCredential, multipartId: String, parts: List<RemotePart>) {
            completeCount++; uploaded = true
            if (loseComplete) { loseComplete = false; throw IOException("completion response lost") }
        }
    }
    private val sources = object : UploadSources {
        override suspend fun open(task: UploadTaskEntity): SeekableSource {
            if (sourceMissing) throw IOException("source missing")
            return object : SeekableSource {
            override val size = task.sizeBytes
            override fun read(offset: Long, length: Int): ByteArray {
                if (readFailsAt?.let { offset >= it } == true) throw IOException("source became unreadable")
                return ByteArray(length)
            }
            override fun close() = Unit
        }
        }
        override suspend fun release(task: UploadTaskEntity) { check(this@UploadEngineTest.task.state == "saved"); released = true }
    }
    private fun engine() = UploadEngine(store, api, cos, sources, { time }, { !offline })

    @Test fun invalidMediaParametersStopAutomaticRetriesAndRetainSource() = runBlocking {
        prepareFailure = org.lifevault.app.core.network.ApiFailure(code=40005, httpStatus=400,
            kind=org.lifevault.app.core.network.FailureKind.SERVER, message="invalid media")
        engine().run("task")
        assertEquals("failed", task.state)
        assertEquals("40005", task.errorCode)
        assertEquals(0, task.retryCount)
        assertEquals(0L, task.nextAttemptAt)
        assertFalse(released)
        engine().run("task")
        assertEquals(1, prepareCount)
        assertTrue(sent.isEmpty())
    }

    @Test fun expiredCredentialIsRenewedBeforeSendingAndKeepsRemoteParts() = runBlocking {
        renewOnce = true
        parts[1] = RemotePart(1, "first", 8_388_608)
        engine().run("task")
        assertEquals(2, prepareCount)
        assertEquals(listOf(2), sent)
        assertEquals(listOf(Long.MAX_VALUE), usedCredentials)
        assertEquals(0, initCount)
        assertEquals("saved", task.state)
    }

    @Test fun cosFailureDuringPartRetriesWithFreshAuthorizationAndRetainsCheckpoint() = runBlocking {
        expireDuringPart = true
        engine().run("task")
        assertEquals("waiting_retry", task.state)
        assertEquals(8_388_608L, task.confirmedBytes)
        assertFalse(released)
        time = task.nextAttemptAt + 1
        engine().run("task")
        assertEquals(2, prepareCount)
        assertEquals(listOf(1, 2, 2), sent)
        assertEquals(0, initCount)
        assertEquals("saved", task.state)
    }

    @Test fun readFailureAfterFirstPartStopsWithoutDiscardingCheckpointOrSource() = runBlocking {
        readFailsAt = 8_388_608
        engine().run("task")
        assertEquals("source_unavailable", task.state)
        assertEquals(8_388_608L, task.confirmedBytes)
        assertEquals("multipart", task.multipartId)
        assertEquals(listOf(1), sent)
        assertEquals(0, completeCount)
        assertFalse(released)
        engine().run("task")
        assertEquals(listOf(1), sent)
    }

    @Test fun confirmedRemotePartsAreSkipped() = runBlocking {
        parts[1] = RemotePart(1, "first", 8_388_608)
        engine().run("task")
        assertEquals(listOf(2), sent)
        assertEquals("saved", task.state)
        assertTrue(released)
    }
    @Test fun lostPartResponseIsRecoveredFromServerList() = runBlocking {
        losePart = true
        engine().run("task")
        assertEquals("waiting_retry", task.state)
        time = task.nextAttemptAt + 1
        engine().run("task")
        assertEquals(listOf(1, 2), sent)
        assertEquals(0, initCount)
        assertEquals("saved", task.state)
    }
    @Test fun lostConfirmationOnlyRetriesConfirmation() = runBlocking {
        loseConfirm = true
        engine().run("task")
        assertFalse(released)
        time = task.nextAttemptAt + 1
        engine().run("task")
        assertEquals(1, completeCount)
        assertEquals(listOf(1, 2), sent)
        assertEquals("saved", task.state)
    }
    @Test fun missingMultipartIsRecreated() = runBlocking {
        missingMultipart = true
        engine().run("task")
        assertEquals(1, initCount)
        assertEquals("saved", task.state)
    }
    @Test fun renewalCannotChangeObjectScope() = runBlocking {
        expiredCredential = true; changeKey = true
        engine().run("task")
        assertEquals("failed", task.state)
        assertTrue(sent.isEmpty())
    }
    @Test fun duplicateIsSavedWithoutUploading() = runBlocking {
        duplicate = 99
        engine().run("task")
        assertTrue(sent.isEmpty())
        assertEquals(0, completeCount)
        assertEquals(99L, task.mediaId)
        assertTrue(released)
    }
    @Test fun offlineDoesNotSpendRetryAttempt() = runBlocking {
        offline = true
        engine().run("task")
        assertEquals("waiting_network", task.state)
        assertEquals(0, task.retryCount)
        assertEquals(0, prepareCount)
    }
    @Test fun lostCompleteResponseUsesServerObjectBeforeAnyNewMultipart() = runBlocking {
        loseComplete = true
        engine().run("task")
        time = task.nextAttemptAt + 1
        sourceMissing = true // Already uploaded: confirmation must not depend on the source remaining readable.
        engine().run("task")
        assertEquals(1, completeCount)
        assertEquals(0, initCount)
        assertEquals("saved", task.state)
    }
    @Test fun missingSourceNeverUploadsAndPreservesCheckpoint() = runBlocking {
        sourceMissing = true
        engine().run("task")
        assertEquals("source_unavailable", task.state)
        assertEquals("multipart", task.multipartId)
        assertTrue(sent.isEmpty())
        assertFalse(released)
    }
}
