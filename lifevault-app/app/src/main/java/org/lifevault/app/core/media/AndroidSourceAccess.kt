package org.lifevault.app.core.media

import android.content.ContentResolver
import android.content.Intent
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.OpenableColumns
import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.nio.ByteBuffer

class AndroidSourceAccess(private val resolver: ContentResolver) : SourceAccess {
    private fun uri(value: String): Uri = Uri.parse(value).also { require(it.scheme == "content") }

    override fun metadata(uri: String): SourceMetadata {
        val parsed = uri(uri)
        var name = ""
        var size: Long? = null
        resolver.query(parsed, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use {
            if (it.moveToFirst()) {
                val nameColumn = it.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                val sizeColumn = it.getColumnIndex(OpenableColumns.SIZE)
                if (nameColumn >= 0) name = it.getString(nameColumn).orEmpty()
                if (sizeColumn >= 0 && !it.isNull(sizeColumn)) size = it.getLong(sizeColumn).takeIf { bytes -> bytes >= 0 }
            }
        }
        return SourceMetadata(name, resolver.getType(parsed).orEmpty(), size)
    }

    override fun persist(uri: String): Boolean = try {
        resolver.takePersistableUriPermission(uri(uri), Intent.FLAG_GRANT_READ_URI_PERMISSION)
        true
    } catch (_: SecurityException) { false }

    override fun openStream(uri: String): InputStream = resolver.openInputStream(uri(uri))
        ?: throw IOException("无法读取所选文件")

    override fun openSeekable(uri: String): SeekableSource {
        val descriptor = resolver.openFileDescriptor(uri(uri), "r") ?: throw IOException("无法读取所选文件")
        val stream = ParcelFileDescriptor.AutoCloseInputStream(descriptor)
        try {
            val channel = stream.channel
            channel.position(0)
            val size = channel.size()
            return object : SeekableSource {
                override val size: Long get() = channel.size()
                override fun read(offset: Long, length: Int): ByteArray {
                    require(offset >= 0 && length >= 0)
                    val result = ByteArray(length)
                    val buffer = ByteBuffer.wrap(result)
                    var position = offset
                    while (buffer.hasRemaining()) {
                        val read = channel.read(buffer, position)
                        if (read <= 0) throw EOFException("源文件读取不完整")
                        position += read
                    }
                    return result
                }
                override fun close() { stream.close() }
            }.also { if (size < 0) throw IOException("文件不支持随机读取") }
        } catch (error: Exception) {
            stream.close()
            throw error
        }
    }

    override fun release(uri: String) {
        try { resolver.releasePersistableUriPermission(uri(uri), Intent.FLAG_GRANT_READ_URI_PERMISSION) }
        catch (_: SecurityException) { /* Permission may already have been revoked by the provider. */ }
    }
}
