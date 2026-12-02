package org.lifevault.app.core.upload

import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.database.UploadPartEntity
import org.lifevault.app.core.media.SeekableSource
import org.lifevault.app.core.model.Media

data class ObjectScope(val bucket: String, val region: String, val key: String)
class UploadCredential(val secretId: String, val secretKey: String, val token: String, val expiresAt: Long)
data class PreparedUpload(val uploadId: String?, val scope: ObjectScope?, val credential: UploadCredential?,
    val uploaded: Boolean = false, val duplicateMediaId: Long? = null, val duplicateDeleted: Boolean = false)
data class RemotePart(val number: Int, val etag: String, val size: Long)
class MissingMultipart : java.io.IOException("NoSuchUpload")
class UploadLeaseLost : IllegalStateException("Upload execution lease lost")

interface UploadApi {
    suspend fun prepare(task: UploadTaskEntity): PreparedUpload
    suspend fun confirm(uploadId: String): Media
    suspend fun getMedia(id: Long): Media
}
interface CosMultipartClient {
    suspend fun init(scope: ObjectScope, credential: UploadCredential, mimeType: String): String
    suspend fun listParts(scope: ObjectScope, credential: UploadCredential, multipartId: String): List<RemotePart>
    suspend fun uploadPart(scope: ObjectScope, credential: UploadCredential, multipartId: String,
        number: Int, bytes: ByteArray, progress: (Long) -> Unit): String
    suspend fun complete(scope: ObjectScope, credential: UploadCredential, multipartId: String, parts: List<RemotePart>)
}
interface UploadTaskStore {
    suspend fun load(taskId: String): UploadTaskEntity?
    /** Every write must validate the active account, owner and generation lease. */
    suspend fun save(task: UploadTaskEntity): Boolean
    suspend fun savePart(part: UploadPartEntity): Boolean
}
interface UploadSources {
    suspend fun open(task: UploadTaskEntity): SeekableSource
    suspend fun release(task: UploadTaskEntity)
}
