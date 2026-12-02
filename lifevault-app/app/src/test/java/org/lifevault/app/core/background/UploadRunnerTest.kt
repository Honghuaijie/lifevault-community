package org.lifevault.app.core.background

import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.model.Account
import org.lifevault.app.core.network.SessionState
import org.junit.Assert.*
import org.junit.Test

class UploadRunnerTest {
    private class Store : UploadRunStore {
        var held = false
        var released = 0
        var heartbeatAllowed = true
        var onTasks: (() -> Unit)? = null
        val items = mutableListOf(UploadTaskEntity("one", 1, 2, state = "queued", fingerprint = "hash"))
        override suspend fun acquire(accountId: Long, owner: String, generation: Long, now: Long, expires: Long): Boolean {
            if (held) return false
            held = true
            return true
        }
        override suspend fun heartbeat(accountId: Long, owner: String, generation: Long, now: Long, expires: Long) = heartbeatAllowed
        override suspend fun release(accountId: Long, owner: String, generation: Long) { held = false; released++ }
        override suspend fun tasks(accountId: Long): List<UploadTaskEntity> {
            val snapshot = items.filter { it.accountId == accountId }
            onTasks?.invoke()
            return snapshot
        }
        override suspend fun resume(task: UploadTaskEntity, owner: String, generation: Long, now: Long): Boolean {
            items[items.indexOfFirst { it.taskId == task.taskId }] = task.copy(state = "queued")
            return true
        }
    }
    private fun session() = MutableStateFlow(SessionState(Account(1, "test"), 7))

    @Test fun `new selection wakes runner while old task waits for retry`() = runBlocking {
        val store = Store()
        store.items[0] = store.items[0].copy(state="waiting_retry", nextAttemptAt=301_000)
        val changes = MutableStateFlow(0L)
        val saved = CompletableDeferred<Unit>()
        val runner = UploadRunner(store, session(), { id, _, _ ->
            assertEquals("new", id)
            val index = store.items.indexOfFirst { it.taskId == id }
            store.items[index] = store.items[index].copy(state="saved")
            saved.complete(Unit)
        }, {true}, now={1000}, queueChanges=changes)
        val job = launch(start=CoroutineStart.UNDISPATCHED) { runner.run(1) }
        try {
            store.items += UploadTaskEntity("new", 1, 2, state="queued")
            changes.value++
            withTimeout(2000) { saved.await() }
            assertEquals("waiting_retry", store.items[0].state)
        } finally { job.cancelAndJoin() }
    }

    @Test fun `enqueue between queue scan and wait does not lose wakeup`() = runBlocking {
        val store = Store()
        store.items[0] = store.items[0].copy(state="waiting_retry", nextAttemptAt=301_000)
        val changes = MutableStateFlow(0L)
        val saved = CompletableDeferred<Unit>()
        var scans = 0
        store.onTasks = {
            scans++
            if (scans == 2) {
                store.items += UploadTaskEntity("new", 1, 2, state="queued")
                changes.value++
            }
        }
        val runner = UploadRunner(store, session(), { id, _, _ ->
            assertEquals("new", id)
            val index = store.items.indexOfFirst { it.taskId == id }
            store.items[index] = store.items[index].copy(state="saved")
            saved.complete(Unit)
        }, {true}, now={1000}, queueChanges=changes)
        val job = launch { runner.run(1) }
        try { withTimeout(2000) { saved.await() } } finally { job.cancelAndJoin() }
    }

    @Test fun `another account is never executed`() = runBlocking {
        val store = Store()
        val runner = UploadRunner(store, session(), { _, _, _ -> fail() }, { true })
        assertEquals(RunOutcome.SIGNED_OUT, runner.run(2))
        assertFalse(store.held)
    }
    @Test fun `live lease prevents duplicate execution`() = runBlocking {
        val store = Store().apply { held = true }
        val runner = UploadRunner(store, session(), { _, _, _ -> fail() }, { true })
        assertEquals(RunOutcome.ALREADY_RUNNING, runner.run(1))
        assertEquals(0, store.released)
    }
    @Test fun `restored account resumes paused tasks and ignores other accounts`() = runBlocking {
        val store = Store()
        store.items[0] = store.items[0].copy(state = "paused_auth", multipartId = "keep")
        store.items += UploadTaskEntity("other", 2, 3)
        val ran = mutableListOf<String>()
        val runner = UploadRunner(store, session(), { id, _, generation ->
            assertEquals(7L, generation)
            assertEquals("keep", store.items[0].multipartId)
            assertEquals("queued", store.items[0].state)
            ran += id
            store.items[0] = store.items[0].copy(state = "saved")
        }, { true })
        assertEquals(RunOutcome.COMPLETE, runner.run(1))
        assertEquals(listOf("one"), ran)
        assertEquals(1, store.released)
    }
    @Test fun `offline defers without entering engine and releases lease`() = runBlocking {
        val store = Store()
        assertEquals(RunOutcome.RETRY, UploadRunner(store, session(), { _, _, _ -> fail() }, { false }).run(1))
        assertEquals(1, store.released)
    }
    @Test fun `session change cancels transfer and releases lease`() = runBlocking {
        val store = Store()
        val session = session()
        val entered = CompletableDeferred<Unit>()
        var cancelled = false
        val runner = UploadRunner(store, session, { _, _, _ ->
            entered.complete(Unit)
            try { awaitCancellation() } finally { cancelled = true }
        }, { true })
        val job = async { runner.run(1) }
        withTimeout(2_000) { entered.await() }
        session.value = SessionState(null, 8)
        assertEquals(RunOutcome.SIGNED_OUT, withTimeout(2_000) { job.await() })
        assertTrue(cancelled)
        assertEquals(1, store.released)
    }
    @Test fun `system cancellation propagates but releases lease`() = runBlocking {
        val store = Store()
        val entered = CompletableDeferred<Unit>()
        val job = launch {
            UploadRunner(store, session(), { _, _, _ -> entered.complete(Unit); awaitCancellation() }, { true }).run(1)
        }
        withTimeout(2_000) { entered.await() }
        job.cancelAndJoin()
        assertEquals(1, store.released)
    }
    @Test fun `expired lease cancels running transfer`() = runBlocking {
        val store = Store().apply { heartbeatAllowed = false }
        var cancelled = false
        val runner = UploadRunner(store, session(), { _, _, _ ->
            try { awaitCancellation() } finally { cancelled = true }
        }, { true }, heartbeatMillis = 5)
        assertEquals(RunOutcome.RETRY, withTimeout(2_000) { runner.run(1) })
        assertTrue(cancelled)
        assertEquals(1, store.released)
    }
}
