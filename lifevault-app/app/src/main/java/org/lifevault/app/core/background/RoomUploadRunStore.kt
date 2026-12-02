package org.lifevault.app.core.background

import org.lifevault.app.core.database.UploadDao
import org.lifevault.app.core.database.UploadTaskEntity

class RoomUploadRunStore(private val dao: UploadDao) : UploadRunStore {
    override suspend fun acquire(accountId: Long, owner: String, generation: Long, now: Long, expires: Long) =
        dao.acquireLease(accountId, owner, generation, now, expires)
    override suspend fun heartbeat(accountId: Long, owner: String, generation: Long, now: Long, expires: Long) =
        dao.heartbeat(accountId, owner, generation, now, expires) == 1
    override suspend fun release(accountId: Long, owner: String, generation: Long) { dao.releaseLease(accountId, owner, generation) }
    override suspend fun tasks(accountId: Long) = dao.list(accountId)
    override suspend fun resume(task: UploadTaskEntity, owner: String, generation: Long, now: Long) =
        dao.checkpoint(task.copy(state = if (task.fingerprint == null) "preparing" else "queued", nextAttemptAt = 0, errorCode = null,
            updatedAt = now), owner, generation, now)
}
