package org.lifevault.app.core.upload

import java.io.File
import kotlinx.coroutines.runBlocking
import org.lifevault.app.core.media.SeekableSource
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class MediaFingerprintTest {
    @Test fun matchesExistingWebForBoundaryAndHugeFiles() = runBlocking {
        val fixtures = JSONObject(File("../docs/validation/fingerprint-fixtures.json").readText()).getJSONArray("cases")
        for (i in 0 until fixtures.length()) {
            val fixture = fixtures.getJSONObject(i)
            var totalRead = 0L
            val source = object : SeekableSource {
                override val size = fixture.getLong("size")
                override fun read(offset: Long, length: Int): ByteArray {
                    totalRead += length
                    require(offset >= 0 && offset + length <= size)
                    return ByteArray(length) { (((offset + it) * 31 + 17) % 256).toByte() }
                }
                override fun close() = Unit
            }
            assertEquals("size=${source.size}", fixture.getString("fingerprint"), MediaFingerprint.compute(source))
            assertTrue(totalRead <= 196608)
        }
    }

    @Test fun truncatedSourceCannotProduceFingerprint() = runBlocking {
        val source = object : SeekableSource {
            override val size = 100L
            override fun read(offset: Long, length: Int) = ByteArray(length - 1)
            override fun close() = Unit
        }
        assertTrue(runCatching { MediaFingerprint.compute(source) }.exceptionOrNull() is java.io.EOFException)
    }
}
