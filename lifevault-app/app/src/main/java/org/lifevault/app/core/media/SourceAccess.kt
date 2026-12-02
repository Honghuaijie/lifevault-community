package org.lifevault.app.core.media

import java.io.InputStream

data class SourceMetadata(val name: String, val mimeType: String, val size: Long?)

interface SourceAccess {
    fun metadata(uri: String): SourceMetadata
    fun persist(uri: String): Boolean
    fun openSeekable(uri: String): SeekableSource
    fun openStream(uri: String): InputStream
    fun release(uri: String)
}
