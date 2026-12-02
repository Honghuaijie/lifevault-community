package org.lifevault.app.core.media

import java.io.File
import java.io.InputStream
import java.io.FileOutputStream
import java.io.IOException
import java.io.RandomAccessFile
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

class DurableSourceFiles(private val directory: File, private val freeBytes: () -> Long = { directory.usableSpace }) {
    suspend fun copy(input: InputStream, expectedSize: Long?, maxBytes: Long): File = withContext(Dispatchers.IO) {
        require(maxBytes > 0 && (expectedSize == null || expectedSize >= 0))
        if (!directory.isDirectory && !directory.mkdirs()) throw IOException("无法创建上传文件目录")
        input.use { source ->
            if (expectedSize != null && (expectedSize > maxBytes || expectedSize > freeBytes())) {
                throw IOException("文件过大或手机剩余空间不足")
            }
            val destination = File(directory, UUID.randomUUID().toString())
            val pending = File(directory, "${destination.name}.part")
            try {
                var copied = 0L
                FileOutputStream(pending).use { output ->
                    val buffer = ByteArray(64 * 1024)
                    while (true) {
                        currentCoroutineContext().ensureActive()
                        val count = source.read(buffer)
                        if (count < 0) break
                        if (count == 0) continue
                        if (copied > maxBytes - count || freeBytes() < count) throw IOException("文件过大或手机剩余空间不足")
                        output.write(buffer, 0, count)
                        copied += count
                    }
                    if (expectedSize != null && copied != expectedSize) throw IOException("源文件大小已变化")
                    output.fd.sync()
                }
                Files.move(pending.toPath(), destination.toPath(), StandardCopyOption.ATOMIC_MOVE)
                destination
            } finally {
                if (pending.exists()) pending.delete()
            }
        }
    }
    fun open(path: String): SeekableSource = FileSeekableSource(owned(path))
    fun delete(path: String) { val file = owned(path); if (file.exists() && !file.delete()) throw IOException("无法清理上传副本") }
    private fun owned(path: String): File {
        val file = File(path).canonicalFile
        require(file.parentFile == directory.canonicalFile && !file.name.endsWith(".part")) { "Invalid private source path" }
        return file
    }
}

class FileSeekableSource(file: File) : SeekableSource {
    private val handle = RandomAccessFile(file, "r")
    override val size: Long get() = handle.length()
    @Synchronized override fun read(offset: Long, length: Int): ByteArray {
        require(offset >= 0 && length >= 0)
        handle.seek(offset)
        return ByteArray(length).also { handle.readFully(it) }
    }
    override fun close() { handle.close() }
}
