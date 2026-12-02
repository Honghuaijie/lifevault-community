package org.lifevault.app.core.background

import java.util.UUID
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.network.SessionState

interface UploadRunStore {
    suspend fun acquire(accountId: Long, owner: String, generation: Long, now: Long, expires: Long): Boolean
    suspend fun heartbeat(accountId: Long, owner: String, generation: Long, now: Long, expires: Long): Boolean
    suspend fun release(accountId: Long, owner: String, generation: Long)
    suspend fun tasks(accountId: Long): List<UploadTaskEntity>
    suspend fun resume(task: UploadTaskEntity, owner: String, generation: Long, now: Long): Boolean
}

enum class RunOutcome { COMPLETE, RETRY, SIGNED_OUT, ALREADY_RUNNING }

class UploadRunner(private val store: UploadRunStore, private val session: StateFlow<SessionState>,
    private val execute: suspend (String, String, Long) -> Unit,
    private val online: () -> Boolean,
    private val now: () -> Long = System::currentTimeMillis,
    private val heartbeatMillis: Long = 10_000,
    private val queueChanges: StateFlow<Long> = kotlinx.coroutines.flow.MutableStateFlow(0L)) {
    private class SessionEnded : CancellationException()
    private class LeaseEnded : CancellationException()

    suspend fun run(accountId: Long): RunOutcome {
        val identity = session.value
        if (identity.account?.id != accountId) return RunOutcome.SIGNED_OUT
        val owner = UUID.randomUUID().toString()
        val generation = identity.generation
        if (!store.acquire(accountId, owner, generation, now(), now() + 30_000)) return RunOutcome.ALREADY_RUNNING
        try {
            return coroutineScope {
                val runJob = currentCoroutineContext().job
                val authWatch = launch {
                    session.first { it.account?.id != accountId || it.generation != generation }
                    runJob.cancel(SessionEnded())
                }
                val heartbeat = launch {
                    while (true) {
                        delay(heartbeatMillis)
                        if (!store.heartbeat(accountId, owner, generation, now(), now() + 30_000)) {
                            runJob.cancel(LeaseEnded())
                            return@launch
                        }
                    }
                }
                try {
                    // Only revive auth-paused tasks once, after a matching login has been restored.
                    store.tasks(accountId).filter { it.state == "paused_auth" }.forEach {
                        if (!store.resume(it, owner, generation, now())) throw LeaseEnded()
                    }
                    drain(accountId, owner, generation)
                } finally {
                    authWatch.cancel()
                    heartbeat.cancel()
                }
            }
        } catch (_: SessionEnded) {
            currentCoroutineContext().ensureActive()
            return RunOutcome.SIGNED_OUT
        } catch (_: LeaseEnded) {
            currentCoroutineContext().ensureActive()
            return RunOutcome.RETRY
        } finally {
            withContext(NonCancellable) { store.release(accountId, owner, generation) }
        }
    }

    private suspend fun drain(accountId: Long, owner: String, generation: Long): RunOutcome {
        while (true) {
            currentCoroutineContext().ensureActive()
            if (session.value.account?.id != accountId || session.value.generation != generation) throw SessionEnded()
            // Capture before reading the queue so an enqueue during the scan is not lost.
            val revision = queueChanges.value
            val tasks = store.tasks(accountId)
            val pending = tasks.filter { it.state in setOf("preparing", "queued", "uploading", "confirming", "waiting_network", "waiting_retry") ||
                (it.state == "saved" && (it.sourceUri != null || it.privatePath != null)) }
            if (pending.isEmpty()) return if (tasks.any { it.state == "paused_auth" }) RunOutcome.SIGNED_OUT else RunOutcome.COMPLETE
            if (!online()) return RunOutcome.RETRY
            val due = pending.filter { it.state != "waiting_retry" || it.nextAttemptAt <= now() }.take(3)
            if (due.isEmpty()) {
                val waitMillis = (pending.minOf { it.nextAttemptAt } - now()).coerceIn(1, 300_000)
                withTimeoutOrNull(waitMillis) { queueChanges.first { it != revision } }
                continue
            }
            coroutineScope { due.map { task -> async { execute(task.taskId, owner, generation) } }.awaitAll() }
        }
    }
}
