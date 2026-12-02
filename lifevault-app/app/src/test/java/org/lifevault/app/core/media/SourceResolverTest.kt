package org.lifevault.app.core.media

import java.io.ByteArrayInputStream
import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class SourceResolverTest {
    @get:Rule val temp = TemporaryFolder()
    private val access = FakeAccess()
    private fun resolver(referenced: Boolean = false) = SourceResolver(access,
        DurableSourceFiles(temp.root) { Long.MAX_VALUE }, 100) { referenced }

    @Test fun persistentSeekableSourceDoesNotCopyVideo() = runBlocking {
        val source = resolver().prepare("content://media/1")
        assertTrue(source.persistedPermission)
        assertNull(source.privatePath)
        assertTrue(temp.root.listFiles().orEmpty().isEmpty())
        assertArrayEquals(access.bytes, resolver().open(source).use { it.read(0, 3) })
    }

    @Test fun nonSeekableSourceUsesDurableCopy() = runBlocking {
        access.seekable = false
        val source = resolver().prepare("content://media/1")
        assertNotNull(source.privatePath)
        assertFalse(source.persistedPermission)
        assertArrayEquals(access.bytes, resolver().open(source).use { it.read(0, 3) })
    }

    @Test fun changedContentOrLostPermissionCannotResume() = runBlocking {
        val source = resolver().prepare("content://media/1")
        access.bytes = byteArrayOf(4, 5, 6)
        assertTrue(runCatching { resolver().open(source) }.exceptionOrNull() is IOException)
        access.allowed = false
        assertTrue(runCatching { resolver().open(source) }.exceptionOrNull() is IOException)
    }

    @Test fun sharedUriPermissionIsReleasedOnlyAfterLastReference() = runBlocking {
        val source = resolver().prepare("content://media/1")
        resolver(referenced = true).release(source)
        assertEquals(0, access.releases)
        resolver().release(source)
        assertEquals(1, access.releases)
    }

    private class FakeAccess : SourceAccess {
        var bytes = byteArrayOf(1, 2, 3)
        var seekable = true
        var allowed = true
        var releases = 0
        override fun metadata(uri: String) = SourceMetadata("photo.jpg", "image/jpeg", bytes.size.toLong())
        override fun persist(uri: String) = true
        override fun openStream(uri: String) = ByteArrayInputStream(bytes)
        override fun release(uri: String) { releases++ }
        override fun openSeekable(uri: String): SeekableSource {
            if (!allowed) throw SecurityException("permission lost")
            if (!seekable) throw IOException("pipe")
            return object : SeekableSource {
                override val size get() = bytes.size.toLong()
                override fun read(offset: Long, length: Int) = bytes.copyOfRange(offset.toInt(), offset.toInt() + length)
                override fun close() = Unit
            }
        }
    }
}
