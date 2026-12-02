package org.lifevault.app.core.media

import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.lifevault.app.core.upload.MediaFingerprint

class SourceResolver(private val access: SourceAccess, private val files: DurableSourceFiles,
    private val maxBytes: Long, private val isUriReferenced: suspend (String) -> Boolean) {
    suspend fun prepare(uri: String): UploadSource = withContext(Dispatchers.IO) {
        val metadata = access.metadata(uri)
        if (metadata.size != null && metadata.size > maxBytes) throw IOException("文件超过上传大小限制")
        val persisted = access.persist(uri)
        if (persisted) {
            val handle = try { access.openSeekable(uri) } catch (_: IOException) { null }
            if (handle != null) return@withContext handle.use {
                if (it.size > maxBytes) throw IOException("文件超过上传大小限制")
                UploadSource(metadata.name, metadata.mimeType, it.size, sourceUri = uri,
                    persistedPermission = true, fingerprint = MediaFingerprint.compute(it))
            }
        }
        val copied = files.copy(access.openStream(uri), metadata.size, maxBytes)
        try {
            val source = files.open(copied.absolutePath).use {
                UploadSource(metadata.name, metadata.mimeType, it.size, privatePath = copied.absolutePath,
                    fingerprint = MediaFingerprint.compute(it))
            }
            if (persisted && !isUriReferenced(uri)) access.release(uri)
            source
        } catch (error: Exception) {
            files.delete(copied.absolutePath)
            throw error
        }
    }

    suspend fun open(source: UploadSource): SeekableSource = withContext(Dispatchers.IO) {
        val handle = try {
            when {
                source.privatePath != null -> files.open(source.privatePath)
                source.sourceUri != null && source.persistedPermission -> access.openSeekable(source.sourceUri)
                else -> throw IOException("源文件没有可恢复的读取权限")
            }
        } catch (error: SecurityException) {
            throw IOException("源文件读取权限已失效", error)
        }
        try {
            if (handle.size != source.sizeBytes || source.fingerprint == null ||
                MediaFingerprint.compute(handle) != source.fingerprint) throw IOException("源文件已变化，请重新选择原文件")
            handle
        } catch (error: Exception) {
            handle.close()
            throw error
        }
    }

    suspend fun release(source: UploadSource) = withContext(Dispatchers.IO) {
        source.privatePath?.let { files.delete(it) }
        source.sourceUri?.let { if (source.persistedPermission && !isUriReferenced(it)) access.release(it) }
    }
}
