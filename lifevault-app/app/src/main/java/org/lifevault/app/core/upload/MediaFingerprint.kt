package org.lifevault.app.core.upload

import org.lifevault.app.core.media.SeekableSource
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.EOFException
import java.security.MessageDigest

object MediaFingerprint {
    suspend fun compute(source: SeekableSource): String = withContext(Dispatchers.IO) {
        val size = source.size
        require(size >= 0)
        val sample = 65536L
        val ranges = if (size <= sample * 3) listOf(0L to size.toInt()) else listOf(
            0L to sample.toInt(), (size - sample) / 2 to sample.toInt(), (size - sample) to sample.toInt(),
        )
        val digest = MessageDigest.getInstance("SHA-256")
        digest.update("lifevault-media-fingerprint-v1\u0000$size\u0000".toByteArray(Charsets.UTF_8))
        ranges.forEach { (offset, length) ->
            val bytes = source.read(offset, length)
            if (bytes.size != length) throw EOFException("Source changed while computing fingerprint")
            digest.update(bytes)
        }
        digest.digest().joinToString("") { "%02x".format(it.toInt() and 255) }
    }
}
