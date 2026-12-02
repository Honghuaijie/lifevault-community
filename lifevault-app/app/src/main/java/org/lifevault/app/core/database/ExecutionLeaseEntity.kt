package org.lifevault.app.core.database

import androidx.room.Entity
import androidx.room.PrimaryKey

@Entity(tableName = "execution_leases")
data class ExecutionLeaseEntity(@PrimaryKey val accountId: Long, val ownerRunId: String,
    val generation: Long, val heartbeatAt: Long, val expiresAt: Long)
