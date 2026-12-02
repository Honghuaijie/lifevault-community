package org.lifevault.app.core.database

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Transaction
import androidx.room.Update
import kotlinx.coroutines.flow.Flow

@Dao
abstract class UploadDao {
    @Query("""UPDATE upload_tasks SET state='queued', nextAttemptAt=0, errorCode=NULL, updatedAt=:now
        WHERE taskId=:taskId AND accountId=:accountId AND state IN ('failed','waiting_retry','waiting_network','event_unavailable')""")
    abstract suspend fun requestTransferRetry(taskId:String,accountId:Long,now:Long):Int
    @Query("""UPDATE upload_tasks SET state='queued', sourceUri=:uri, privatePath=:path, persistedPermission=:persisted,
        nextAttemptAt=0, errorCode=NULL, updatedAt=:now WHERE taskId=:taskId AND accountId=:accountId
        AND state='source_unavailable' AND fingerprint=:fingerprint AND sizeBytes=:size""")
    abstract suspend fun replaceSource(taskId:String,accountId:Long,fingerprint:String,size:Long,uri:String?,path:String?,persisted:Boolean,now:Long):Int
    @Query("""UPDATE upload_tasks SET processingStatus=:status, updatedAt=:now
        WHERE taskId=:taskId AND accountId=:accountId AND state='saved' AND processingStatus=:expected
        AND sourceUri IS NULL AND privatePath IS NULL""")
    abstract suspend fun updateProcessing(taskId:String,accountId:Long,expected:String,status:String,now:Long):Int
    @Query("DELETE FROM execution_leases")
    protected abstract suspend fun clearProcessLeases()
    @Query("""UPDATE upload_tasks SET state = 'queued', nextAttemptAt = 0, updatedAt = :now
        WHERE state IN ('uploading','confirming','waiting_retry','waiting_network')""")
    protected abstract suspend fun resetInterruptedTasks(now: Long)
    /** Once only, before publishing the process-wide runtime. All upload services use this process. */
    @Transaction open suspend fun recoverAfterProcessStart(now: Long) {
        clearProcessLeases()
        resetInterruptedTasks(now)
    }
    @Query("SELECT * FROM upload_tasks WHERE taskId = :taskId AND accountId = :accountId")
    abstract suspend fun get(taskId: String, accountId: Long): UploadTaskEntity?
    @Update protected abstract suspend fun update(task: UploadTaskEntity)
    @Query("DELETE FROM upload_parts WHERE taskId = :taskId")
    protected abstract suspend fun clearParts(taskId: String)
    private suspend fun ownsLease(accountId: Long, owner: String, generation: Long, now: Long): Boolean {
        val lease = lease(accountId) ?: return false
        return lease.ownerRunId == owner && lease.generation == generation && lease.expiresAt > now
    }
    @Transaction open suspend fun checkpoint(task: UploadTaskEntity, owner: String, generation: Long, now: Long): Boolean {
        if (!ownsLease(task.accountId, owner, generation, now)) return false
        val previous = get(task.taskId, task.accountId) ?: return false
        if (previous.multipartId != task.multipartId) clearParts(task.taskId)
        update(task)
        return true
    }
    @Transaction open suspend fun checkpointPart(accountId: Long, owner: String, generation: Long, now: Long, part: UploadPartEntity): Boolean {
        if (!ownsLease(accountId, owner, generation, now) || get(part.taskId, accountId) == null) return false
        savePart(part)
        return true
    }
    @Query("SELECT COUNT(*) FROM upload_tasks WHERE sourceUri = :uri AND state != 'saved'")
    abstract suspend fun sourceReferences(uri: String): Int
    @Insert abstract suspend fun insert(task: UploadTaskEntity)
    @Insert(onConflict = OnConflictStrategy.REPLACE) abstract suspend fun savePart(part: UploadPartEntity)
    @Query("SELECT * FROM upload_tasks WHERE accountId = :accountId ORDER BY createdAt, taskId")
    abstract suspend fun list(accountId: Long): List<UploadTaskEntity>
    @Query("SELECT * FROM upload_tasks WHERE accountId = :accountId ORDER BY createdAt, taskId")
    abstract fun observe(accountId: Long): Flow<List<UploadTaskEntity>>
    @Query("SELECT * FROM upload_parts WHERE taskId = :taskId ORDER BY partNumber")
    abstract suspend fun parts(taskId: String): List<UploadPartEntity>
    @Query("SELECT * FROM execution_leases WHERE accountId = :accountId")
    abstract suspend fun lease(accountId: Long): ExecutionLeaseEntity?
    @Insert(onConflict = OnConflictStrategy.REPLACE)
    protected abstract suspend fun putLease(value: ExecutionLeaseEntity)

    @Transaction
    open suspend fun acquireLease(accountId: Long, owner: String, generation: Long, now: Long, expires: Long): Boolean {
        require(accountId > 0 && owner.isNotBlank() && expires > now)
        val existing = lease(accountId)
        if (existing != null && existing.expiresAt > now) return false
        putLease(ExecutionLeaseEntity(accountId, owner, generation, now, expires))
        return true
    }

    @Query("""UPDATE upload_tasks SET state = :next, updatedAt = :now
        WHERE taskId = :taskId AND accountId = :accountId AND state = :expected
        AND EXISTS (SELECT 1 FROM execution_leases WHERE accountId = :accountId
            AND ownerRunId = :owner AND generation = :generation AND expiresAt > :now)""")
    abstract suspend fun transition(taskId: String, accountId: Long, owner: String, generation: Long, expected: String, next: String, now: Long): Int

    @Query("""UPDATE execution_leases SET heartbeatAt = :now, expiresAt = :expires
        WHERE accountId = :accountId AND ownerRunId = :owner AND generation = :generation AND expiresAt > :now""")
    abstract suspend fun heartbeat(accountId: Long, owner: String, generation: Long, now: Long, expires: Long): Int

    @Query("DELETE FROM execution_leases WHERE accountId = :accountId AND ownerRunId = :owner AND generation = :generation")
    abstract suspend fun releaseLease(accountId: Long, owner: String, generation: Long): Int

    @Query("DELETE FROM execution_leases WHERE accountId = :accountId")
    protected abstract suspend fun revokeLease(accountId: Long)

    @Query("""UPDATE upload_tasks SET state = 'paused_auth', updatedAt = :now WHERE accountId = :accountId
        AND state IN ('preparing','queued','uploading','confirming','waiting_network','waiting_retry')""")
    protected abstract suspend fun markPaused(accountId: Long, now: Long)

    @Transaction open suspend fun pauseAccount(accountId: Long, now: Long) {
        revokeLease(accountId)
        markPaused(accountId, now)
    }
}
