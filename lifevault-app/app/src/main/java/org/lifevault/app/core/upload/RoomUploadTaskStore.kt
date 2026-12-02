package org.lifevault.app.core.upload

import org.lifevault.app.core.database.UploadDao
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.database.UploadPartEntity

class RoomUploadTaskStore(private val dao: UploadDao, private val accountId: Long,
    private val owner: String, private val generation: Long, private val now: () -> Long = System::currentTimeMillis) : UploadTaskStore {
    override suspend fun load(taskId: String) = dao.get(taskId, accountId)
    override suspend fun save(task: UploadTaskEntity): Boolean = task.accountId == accountId && dao.checkpoint(task, owner, generation, now())
    override suspend fun savePart(part: UploadPartEntity) = dao.checkpointPart(accountId, owner, generation, now(), part)
}
