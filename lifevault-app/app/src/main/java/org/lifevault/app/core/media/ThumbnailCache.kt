package org.lifevault.app.core.media

import android.content.Context
import coil.disk.DiskCache

/** One cache instance per directory; original photos and videos never enter this cache. */
object ThumbnailCache {
    @Volatile private var cache:DiskCache?=null
    @Synchronized fun get(context:Context):DiskCache = cache ?: DiskCache.Builder()
        .directory(java.io.File(context.cacheDir,"media-thumbnails"))
        .maxSizeBytes(128L*1024*1024).build().also {cache=it}
}
