package org.lifevault.app.core.media

interface SeekableSource : java.io.Closeable {
    val size: Long
    /** Return exactly length bytes, or throw if the source was truncated or lost. */
    fun read(offset: Long, length: Int): ByteArray
}
