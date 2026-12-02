package org.lifevault.app.core.database

import androidx.room.Entity
import androidx.room.ForeignKey

@Entity(tableName = "upload_parts", primaryKeys = ["taskId", "partNumber"], foreignKeys = [
    ForeignKey(entity = UploadTaskEntity::class, parentColumns = ["taskId"], childColumns = ["taskId"], onDelete = ForeignKey.CASCADE),
])
data class UploadPartEntity(val taskId: String, val partNumber: Int, val etag: String, val sizeBytes: Long)
