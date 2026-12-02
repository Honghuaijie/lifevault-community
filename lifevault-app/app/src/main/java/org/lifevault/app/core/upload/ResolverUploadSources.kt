package org.lifevault.app.core.upload

import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.media.SourceResolver
import org.lifevault.app.core.media.UploadSource

class ResolverUploadSources(private val resolver: SourceResolver) : UploadSources {
    private fun source(task: UploadTaskEntity) = UploadSource(task.originalName, task.mimeType, task.sizeBytes,
        task.sourceUri, task.privatePath, task.persistedPermission, task.fingerprint)
    override suspend fun open(task: UploadTaskEntity) = resolver.open(source(task))
    override suspend fun release(task: UploadTaskEntity) { resolver.release(source(task)) }
}
