package org.lifevault.app.feature.viewer

import android.graphics.Bitmap
import coil.ImageLoader
import coil.memory.MemoryCache
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.Media
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[28])
class PhotoPreviewTest {
    private val media=Media(2,1,"image","ready","test.jpg",100,"",updatedAt="v1")
    private fun repository(account:Long)=MediaRepository(account,{_,_,_->error("First frame must not wait for a network request")})
    @Test fun firstFrameUsesLoadedThumbnailWhileOriginalIsMissingThenPrefersCachedOriginal() {
        val loader=ImageLoader.Builder(RuntimeEnvironment.getApplication()).diskCache(null).build()
        try {
            val repo=repository(1)
            val thumbnail=Bitmap.createBitmap(32,32,Bitmap.Config.ARGB_8888)
            loader.memoryCache!!.set(MemoryCache.Key(repo.imageKey(media,"thumbnail")),MemoryCache.Value(thumbnail))
            assertSame(thumbnail,cachedPhotoPreview(loader,repo,media))
            val original=Bitmap.createBitmap(64,64,Bitmap.Config.ARGB_8888)
            loader.memoryCache!!.set(MemoryCache.Key(repo.imageKey(media,"original")),MemoryCache.Value(original))
            assertSame(original,cachedPhotoPreview(loader,repo,media))
        } finally {loader.shutdown()}
    }
    @Test fun placeholderNeverUsesAnotherAccountOrAnOlderResourceVersion() {
        val loader=ImageLoader.Builder(RuntimeEnvironment.getApplication()).diskCache(null).build()
        try {
            val repo=repository(1)
            loader.memoryCache!!.set(MemoryCache.Key(repo.imageKey(media,"thumbnail")),MemoryCache.Value(Bitmap.createBitmap(32,32,Bitmap.Config.ARGB_8888)))
            assertNull(cachedPhotoPreview(loader,repository(2),media))
            assertNull(cachedPhotoPreview(loader,repo,media.copy(updatedAt="v2")))
        } finally {loader.shutdown()}
    }
}
