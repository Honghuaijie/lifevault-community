package org.lifevault.app.core.upload

import kotlinx.coroutines.flow.Flow
import org.lifevault.app.core.database.UploadDao
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.media.UploadSource
import java.util.UUID

class UploadRepository(private val dao: UploadDao, private val accountId: Long,
    private val ownerRunId: String, private val generation: Long,
    private val now: () -> Long = System::currentTimeMillis) {
    init { require(accountId > 0 && ownerRunId.isNotBlank()) }
    fun observe(accountId: Long): Flow<List<UploadTaskEntity>> {
        require(accountId == this.accountId)
        return dao.observe(accountId)
    }
    suspend fun enqueue(accountId: Long, eventId: Long, source: UploadSource): String {
        require(accountId == this.accountId && eventId > 0 && source.sizeBytes >= 0)
        require(!source.sourceUri.isNullOrBlank() || !source.privatePath.isNullOrBlank())
        val id = UUID.randomUUID().toString()
        val time = now()
        dao.insert(UploadTaskEntity(taskId = id, accountId = accountId, eventId = eventId,
            batchId = id, originalName = source.originalName, mimeType = source.mimeType,
            sizeBytes = source.sizeBytes, sourceUri = source.sourceUri, privatePath = source.privatePath,
            persistedPermission = source.persistedPermission, fingerprint = source.fingerprint,
            state = if (source.fingerprint == null) UploadState.PREPARING.stored else UploadState.QUEUED.stored,
            createdAt = time, updatedAt = time))
        return id
    }
    suspend fun transition(taskId: String, expected: UploadState, next: UploadState): Boolean {
        if (!expected.canTransitionTo(next)) return false
        return dao.transition(taskId, accountId, ownerRunId, generation, expected.stored, next.stored, now()) == 1
    }
    suspend fun pauseAccount(accountId: Long) {
        require(accountId == this.accountId)
        dao.pauseAccount(accountId, now())
    }
}
