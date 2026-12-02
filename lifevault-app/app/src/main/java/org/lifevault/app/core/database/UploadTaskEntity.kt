package org.lifevault.app.core.database

import androidx.room.Entity
import androidx.room.Index
import androidx.room.PrimaryKey

@Entity(tableName = "upload_tasks", indices = [Index(value = ["accountId", "state", "nextAttemptAt"])])
data class UploadTaskEntity(
    @PrimaryKey val taskId: String,
    val accountId: Long,
    val eventId: Long,
    val batchId: String = "",
    val originalName: String = "",
    val mimeType: String = "",
    val sizeBytes: Long = 0,
    val sourceUri: String? = null,
    val privatePath: String? = null,
    val persistedPermission: Boolean = false,
    val fingerprint: String? = null,
    val state: String = "preparing",
    val uploadSessionId: String? = null,
    val objectKey: String? = null,
    val bucket: String? = null,
    val region: String? = null,
    val multipartId: String? = null,
    val partSize: Long = 8L * 1024 * 1024,
    val mediaId: Long? = null,
    val confirmedBytes: Long = 0,
    val processingStatus: String = "pending",
    val retryCount: Int = 0,
    val nextAttemptAt: Long = 0,
    val errorCode: String? = null,
    val createdAt: Long = 0,
    val updatedAt: Long = 0,
)
