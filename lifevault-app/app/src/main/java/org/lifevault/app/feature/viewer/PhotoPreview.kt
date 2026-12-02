package org.lifevault.app.feature.viewer

import android.graphics.Bitmap
import coil.ImageLoader
import coil.memory.MemoryCache
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.Media

/** Synchronous first frame while signing/downloading the full photo. */
fun cachedPhotoPreview(loader:ImageLoader,repository:MediaRepository,media:Media):Bitmap? {
    val cache=loader.memoryCache ?: return null
    return cache[MemoryCache.Key(repository.imageKey(media,"original"))]?.bitmap
        ?: cache[MemoryCache.Key(repository.imageKey(media,media.thumbnailUsage))]?.bitmap
}
