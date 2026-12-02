package org.lifevault.app.core.database

import androidx.room.Room
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.*
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.lifevault.app.core.upload.UploadRepository
import org.lifevault.app.core.upload.UploadState
import org.lifevault.app.core.media.UploadSource

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [28])
class UploadDatabaseTest {
    private lateinit var database: UploadDatabase
    private val context get() = RuntimeEnvironment.getApplication()
    private fun open() = Room.databaseBuilder(context, UploadDatabase::class.java, "upload-test.db").build()
    @Before fun setup() { context.deleteDatabase("upload-test.db"); database = open() }
    @After fun cleanup() { database.close(); context.deleteDatabase("upload-test.db") }

    @Test fun reopeningPreservesMultipartAndParts() = runBlocking {
        database.uploads().insert(UploadTaskEntity(taskId = "task", accountId = 1, eventId = 2,
            multipartId = "remote-multipart"))
        database.uploads().savePart(UploadPartEntity("task", 1, "etag", 8_388_608))
        database.close()
        database = open()
        assertEquals("remote-multipart", database.uploads().list(1).single().multipartId)
        assertEquals("etag", database.uploads().parts("task").single().etag)
    }

    @Test fun userRetryIsScopedAndKeepsMultipartCheckpoint() = runBlocking {
        val dao=database.uploads()
        dao.insert(UploadTaskEntity("retry",1,2,state="failed",multipartId="keep",confirmedBytes=42))
        dao.savePart(UploadPartEntity("retry",1,"etag",42))
        assertEquals(0,dao.requestTransferRetry("retry",2,100))
        assertEquals(1,dao.requestTransferRetry("retry",1,100))
        assertEquals("queued",dao.get("retry",1)!!.state)
        assertEquals("keep",dao.get("retry",1)!!.multipartId)
        assertEquals(42L,dao.get("retry",1)!!.confirmedBytes)
        assertEquals(1,dao.parts("retry").size)
        assertEquals(0,dao.requestTransferRetry("retry",1,101))
    }
    @Test fun reselectedSourceMustMatchIdentityAndKeepsRemoteProgress() = runBlocking {
        val dao=database.uploads()
        dao.insert(UploadTaskEntity("source",1,2,state="source_unavailable",fingerprint="original",sizeBytes=100,multipartId="keep",confirmedBytes=40))
        assertEquals(0,dao.replaceSource("source",1,"different",100,"content://new",null,true,100))
        assertEquals(0,dao.replaceSource("source",2,"original",100,"content://new",null,true,100))
        assertEquals(1,dao.replaceSource("source",1,"original",100,"content://new",null,true,100))
        val task=dao.get("source",1)!!
        assertEquals("queued",task.state);assertEquals("keep",task.multipartId)
        assertEquals(40L,task.confirmedBytes);assertEquals("content://new",task.sourceUri)
    }
    @Test fun savedFilesCannotBeRequeuedAndStalePollCannotOverwriteNewStatus() = runBlocking {
        val dao=database.uploads()
        dao.insert(UploadTaskEntity("poll",1,2,state="saved",mediaId=9,processingStatus="pending"))
        assertEquals(0,dao.requestTransferRetry("poll",1,100))
        assertEquals(1,dao.updateProcessing("poll",1,"pending","failed",101))
        assertEquals(0,dao.updateProcessing("poll",1,"pending","ready",102))
        assertEquals(0,dao.updateProcessing("poll",2,"failed","ready",103))
        assertEquals("failed",dao.get("poll",1)!!.processingStatus)
        assertEquals("saved",dao.get("poll",1)!!.state)
    }
    @Test fun processRestartRemovesDeadLeaseAndRetryDelayWithoutLosingParts() = runBlocking {
        val dao = database.uploads()
        dao.insert(UploadTaskEntity("restart", 1, 2, state = "waiting_retry", multipartId = "keep", confirmedBytes = 8_388_608,
            nextAttemptAt = 900_000, sourceUri = "content://media/1", persistedPermission = true))
        dao.insert(UploadTaskEntity("signed-out", 2, 3, state = "paused_auth"))
        dao.savePart(UploadPartEntity("restart", 1, "etag", 8_388_608))
        dao.acquireLease(1, "dead-process", 1, 100, 30_100)
        database.close()
        database = open()
        val reopened = database.uploads()
        reopened.recoverAfterProcessStart(200)
        assertTrue(reopened.acquireLease(1, "new-process", 1, 200, 30_200))
        val task = reopened.list(1).single()
        assertEquals("queued", task.state)
        assertEquals(0L, task.nextAttemptAt)
        assertEquals("keep", task.multipartId)
        assertEquals(8_388_608L, task.confirmedBytes)
        assertEquals("content://media/1", task.sourceUri)
        assertEquals("etag", reopened.parts("restart").single().etag)
        assertEquals("paused_auth", reopened.list(2).single().state)
    }

    @Test fun accountsCannotReadEachOthersTasks() = runBlocking {
        database.uploads().insert(UploadTaskEntity(taskId = "a", accountId = 1, eventId = 2))
        database.uploads().insert(UploadTaskEntity(taskId = "b", accountId = 2, eventId = 3))
        assertEquals(listOf("a"), database.uploads().list(1).map { it.taskId })
    }

    @Test fun onlyOneWorkerAcquiresLeaseAndExpiredOwnerCannotWrite() = runBlocking {
        val dao = database.uploads()
        dao.insert(UploadTaskEntity(taskId = "task", accountId = 1, eventId = 2, state = "queued"))
        val results = (1..8).map { n -> async(Dispatchers.IO) {
            dao.acquireLease(1, "worker$n", 1, 100, 200)
        } }.awaitAll()
        assertEquals(1, results.count { it })
        val old = dao.lease(1)!!
        assertFalse(dao.acquireLease(1, "new", 2, 199, 400))
        assertTrue(dao.acquireLease(1, "new", 2, 201, 400))
        assertEquals(0, dao.transition("task", 1, old.ownerRunId, 1, "queued", "uploading", 202))
        assertEquals(1, dao.transition("task", 1, "new", 2, "queued", "uploading", 202))
        assertEquals(0, dao.transition("task", 1, "new", 1, "uploading", "saved", 203))
    }

    @Test fun pausingAccountKeepsMultipartAndDoesNotPauseOtherAccount() = runBlocking {
        val dao = database.uploads()
        dao.insert(UploadTaskEntity(taskId = "a", accountId = 1, eventId = 2, state = "uploading", multipartId = "keep"))
        dao.insert(UploadTaskEntity(taskId = "b", accountId = 2, eventId = 2, state = "uploading"))
        dao.pauseAccount(1, 200)
        assertEquals("paused_auth", dao.list(1).single().state)
        assertEquals("keep", dao.list(1).single().multipartId)
        assertEquals("uploading", dao.list(2).single().state)
    }

    @Test fun repositoryRejectsCrossAccountAndCannotSkipConfirmation() = runBlocking {
        val dao = database.uploads()
        val repository = UploadRepository(dao, 1, "worker", 1) { 100 }
        val source = UploadSource("video.mp4", "video/mp4", 10, sourceUri = "content://media/1", fingerprint = "hash")
        assertTrue(runCatching { repository.enqueue(2, 3, source) }.isFailure)
        val id = repository.enqueue(1, 3, source)
        assertEquals("queued", dao.list(1).single().state)
        assertFalse(repository.transition(id, UploadState.QUEUED, UploadState.UPLOADING))
        dao.acquireLease(1, "worker", 1, 100, 200)
        assertTrue(repository.transition(id, UploadState.QUEUED, UploadState.UPLOADING))
        assertFalse(repository.transition(id, UploadState.UPLOADING, UploadState.SAVED))
        assertEquals("uploading", dao.list(1).single().state)
    }

    @Test fun checkpointWritesRequireLiveLeaseAndPreserveStringSession() = runBlocking {
        val dao = database.uploads()
        val task = UploadTaskEntity("task", 1, 2)
        dao.insert(task)
        dao.acquireLease(1, "worker", 4, 100, 200)
        assertFalse(dao.checkpoint(task.copy(accountId = 2), "worker", 4, 101))
        assertFalse(dao.checkpoint(task, "old", 4, 101))
        assertTrue(dao.checkpoint(task.copy(uploadSessionId = "uuid-session", multipartId = "multipart"), "worker", 4, 101))
        assertEquals("uuid-session", dao.list(1).single().uploadSessionId)
        assertFalse(dao.checkpointPart(1, "worker", 4, 201, UploadPartEntity("task", 1, "late", 3)))
        assertTrue(dao.parts("task").isEmpty())
        assertTrue(dao.checkpointPart(1, "worker", 4, 102, UploadPartEntity("task", 1, "valid", 3)))
        dao.checkpoint(dao.list(1).single().copy(multipartId = "replacement"), "worker", 4, 103)
        assertTrue(dao.parts("task").isEmpty())
    }
}
