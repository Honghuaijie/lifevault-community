package org.lifevault.app.feature.uploads

import android.graphics.Bitmap
import android.media.MediaMetadataRetriever
import android.os.Build
import android.net.Uri
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.graphics.drawable.toBitmap
import coil.ImageLoader
import coil.memory.MemoryCache
import coil.request.*
import kotlinx.coroutines.*
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.Media
import org.lifevault.app.feature.viewer.MediaImage
import java.io.File

/** Each row resolves its own event and media, never the event's latest cover. */
@Composable
fun UploadTaskIdentity(task:UploadTaskEntity,destinations:UploadDestinationRepository,
    media:MediaRepository,loader:ImageLoader,decodeSlots:Semaphore) {
    var retry by remember(task.eventId) {mutableIntStateOf(0)}
    var destination by remember(task.eventId) {mutableStateOf<UploadDestination?>(null)}
    var failed by remember(task.eventId) {mutableStateOf(false)}
    LaunchedEffect(task.eventId,retry) {
        failed=false
        try {destination=destinations.get(task.eventId)}
        catch(e:CancellationException) {throw e}
        catch(_:Exception) {failed=true}
    }
    Row(horizontalArrangement=Arrangement.spacedBy(12.dp),verticalAlignment=Alignment.Top) {
        UploadPreview(task,media,loader,decodeSlots)
        Column(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(4.dp)) {
            Text(task.originalName,maxLines=2,overflow=androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            destination?.let {
                Text("计划：${it.planName}",style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
                Text("事件：${it.eventName}",style=MaterialTheme.typography.bodyMedium)
            } ?: if(failed) {
                Text("事件 #${task.eventId} · 信息暂不可用",style=MaterialTheme.typography.bodySmall)
                TextButton(onClick={retry++}) {Text("重试位置")}
            } else Text("正在读取上传位置…",style=MaterialTheme.typography.bodySmall)
        }
    }
}

@Composable
private fun UploadPreview(task:UploadTaskEntity,media:MediaRepository,loader:ImageLoader,slots:Semaphore) {
    val context=LocalContext.current.applicationContext
    val video=task.mimeType.startsWith("video/")
    val cacheKey=MemoryCache.Key("upload-preview:${task.accountId}:${task.taskId}:${task.fingerprint}")
    var preview by remember(cacheKey) {mutableStateOf(loader.memoryCache?.get(cacheKey)?.bitmap)}
    var loading by remember {mutableStateOf(false)}
    var attempt by remember {mutableIntStateOf(0)}
    LaunchedEffect(cacheKey,task.sourceUri,task.privatePath,attempt) {
        if(preview==null && (task.sourceUri!=null || task.privatePath!=null)) {
            loading=true
            try {
                preview=withContext(Dispatchers.IO) {slots.withPermit {
                    val bitmap=if(video) {
                        val retriever=MediaMetadataRetriever()
                        try {
                            if(task.privatePath!=null) retriever.setDataSource(task.privatePath)
                            else retriever.setDataSource(context,Uri.parse(task.sourceUri!!))
                            if(Build.VERSION.SDK_INT>=27) retriever.getScaledFrameAtTime(0,MediaMetadataRetriever.OPTION_CLOSEST_SYNC,192,192)
                            else retriever.getFrameAtTime(0,MediaMetadataRetriever.OPTION_CLOSEST_SYNC)?.let {frame ->
                                val scale=192f/maxOf(frame.width,frame.height)
                                Bitmap.createScaledBitmap(frame,(frame.width*scale).toInt().coerceAtLeast(1),
                                    (frame.height*scale).toInt().coerceAtLeast(1),true).also {if(it!==frame) frame.recycle()}
                            }
                        } finally {retriever.release()}
                    } else {
                        val source=task.privatePath?.let(::File) ?: Uri.parse(task.sourceUri!!)
                        val result=loader.execute(ImageRequest.Builder(context).data(source).size(192)
                            .allowHardware(false).diskCachePolicy(CachePolicy.DISABLED).memoryCachePolicy(CachePolicy.DISABLED).build())
                        (result as? SuccessResult)?.drawable?.toBitmap()
                    }
                    bitmap?.also {loader.memoryCache?.set(cacheKey,MemoryCache.Value(it))}
                }}
            } catch(e:CancellationException) {throw e}
            catch(_:Exception) { /* Preview failures never change the upload queue. */ }
            finally {loading=false}
        }
    }
    Box(Modifier.size(80.dp).clip(RoundedCornerShape(10.dp)).background(MaterialTheme.colorScheme.surfaceVariant),
        contentAlignment=Alignment.Center) {
        val image=preview
        when {
            image!=null -> Image(image.asImageBitmap(),if(video) "视频预览" else "照片预览",Modifier.fillMaxSize(),contentScale=ContentScale.Crop)
            task.state=="saved" && task.mediaId!=null -> {
                val saved=Media(task.mediaId,task.eventId,if(video) "video" else "image",task.processingStatus,
                    task.originalName,task.sizeBytes,"",task.mimeType)
                MediaImage(saved,saved.thumbnailUsage,media,loader,Modifier.fillMaxSize())
            }
            loading -> CircularProgressIndicator(Modifier.size(24.dp))
            else -> TextButton(onClick={attempt++},contentPadding=PaddingValues(4.dp)) {Text("预览重试",style=MaterialTheme.typography.labelSmall)}
        }
        if(video && image!=null) Text("视频",Modifier.align(Alignment.BottomStart)
            .background(MaterialTheme.colorScheme.surface.copy(alpha=.85f)).padding(horizontal=4.dp),style=MaterialTheme.typography.labelSmall)
    }
}
