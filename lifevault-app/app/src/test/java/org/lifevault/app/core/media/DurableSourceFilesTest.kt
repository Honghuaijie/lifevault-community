package org.lifevault.app.core.media

import java.io.ByteArrayInputStream
import java.io.IOException
import java.io.InputStream
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class DurableSourceFilesTest {
    @get:Rule val temp = TemporaryFolder()
    @Test fun spaceRunningOutMidCopyRemovesPartialFileAndClosesSource() = runBlocking {
        var checks = 0
        var closed = false
        val input = object : ByteArrayInputStream(ByteArray(128 * 1024)) {
            override fun close() { closed = true; super.close() }
        }
        val files = DurableSourceFiles(temp.root) { if (++checks <= 2) Long.MAX_VALUE else 0L }
        val failure = runCatching { files.copy(input, 128L * 1024, 256L * 1024) }.exceptionOrNull()
        assertTrue(failure is IOException)
        assertTrue(checks >= 3)
        assertTrue(closed)
        assertTrue(temp.root.listFiles().orEmpty().isEmpty())
    }
    @Test fun completedCopySurvivesReopening() = runBlocking {
        val files = DurableSourceFiles(temp.root) { Long.MAX_VALUE }
        val stored = files.copy(ByteArrayInputStream(byteArrayOf(1, 2, 3)), 3, 100)
        assertTrue(stored.isFile)
        assertEquals(3L, FileSeekableSource(stored).use { it.size })
        val reloaded = DurableSourceFiles(temp.root) { Long.MAX_VALUE }
        assertArrayEquals(byteArrayOf(1, 2, 3), reloaded.open(stored.absolutePath).use { it.read(0, 3) })
    }

    @Test fun interruptedCopyLeavesNoPublishedOrPartialFile() = runBlocking {
        val input = object : InputStream() { override fun read(): Int = throw IOException("source lost") }
        assertTrue(runCatching { DurableSourceFiles(temp.root) { Long.MAX_VALUE }.copy(input, 10, 100) }.exceptionOrNull() is IOException)
        assertTrue(temp.root.listFiles().orEmpty().isEmpty())
    }

    @Test fun insufficientSpaceAndSizeMismatchNeverPublish() = runBlocking {
        assertTrue(runCatching { DurableSourceFiles(temp.root) { 2L }.copy(ByteArrayInputStream(ByteArray(3)), 3, 100) }.exceptionOrNull() is IOException)
        assertTrue(runCatching { DurableSourceFiles(temp.root) { Long.MAX_VALUE }.copy(ByteArrayInputStream(ByteArray(3)), 4, 100) }.exceptionOrNull() is IOException)
        assertTrue(temp.root.listFiles().orEmpty().isEmpty())
    }

    @Test fun externalPrivatePathIsRejected() {
        val files = DurableSourceFiles(temp.newFolder("owned")) { Long.MAX_VALUE }
        assertTrue(runCatching { files.open(temp.newFile("outside").absolutePath) }.exceptionOrNull() is IllegalArgumentException)
    }
}
