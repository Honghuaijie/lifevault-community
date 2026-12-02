package org.lifevault.app.feature.viewer

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.Image
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import coil.ImageLoader
import coil.compose.AsyncImage
import coil.request.CachePolicy
import coil.request.ImageRequest
import kotlinx.coroutines.CancellationException
import org.lifevault.app.core.media.*
import org.lifevault.app.core.model.Media

@Composable
fun MediaImage(media:Media,usage:String,repository:MediaRepository,loader:ImageLoader,
    modifier:Modifier=Modifier,fit:ContentScale=ContentScale.Crop,onDimensions:(Int,Int)->Unit={_,_->}) {
    key(media.id,media.resourceVersion,usage) {
        var attempt by remember {mutableIntStateOf(0)}
        var budget by remember {mutableStateOf(MediaRetryBudget())}
        var url by remember {mutableStateOf<String?>(null)}
        var failed by remember {mutableStateOf(false)}
        var decoded by remember {mutableStateOf(false)}
        val original=usage=="original"
        // Resolve synchronously: the first visible frame must not wait for URL signing.
        val preview=remember(loader) {if(original) cachedPhotoPreview(loader,repository,media) else null}
        LaunchedEffect(preview) {preview?.let {onDimensions(it.width,it.height)}}
        val ready=usage=="original" || media.processingStatus=="ready"
        LaunchedEffect(attempt,ready) {
            if(ready) {
                failed=false;decoded=false;url=null
                try {url=repository.url(media,usage).url}
                catch(e:CancellationException) {throw e}
                catch(_:Exception) {failed=true}
            }
        }
        Box(modifier,contentAlignment=Alignment.Center) {
            if(original && !decoded) {
                if(preview!=null) Image(preview.asImageBitmap(),contentDescription=null,
                    modifier=Modifier.fillMaxSize(),contentScale=fit)
                else if(media.processingStatus=="ready") MediaImage(media,media.thumbnailUsage,repository,loader,
                    Modifier.fillMaxSize(),fit,onDimensions)
            }
            if(!ready) Text(if(media.processingStatus=="failed") "封面失败" else "处理中",style=MaterialTheme.typography.labelSmall)
            else if(failed) TextButton(onClick={budget=MediaRetryBudget();repository.invalidate(media,usage);attempt++}) {Text("加载失败，重试")}
            else if(url!=null) {
                val context=LocalContext.current
                val request=remember(url,attempt) {ImageRequest.Builder(context).data(url)
                    .memoryCacheKey(repository.imageKey(media,usage))
                    .diskCacheKey(repository.imageKey(media,usage))
                    .diskCachePolicy(if(usage=="original") CachePolicy.DISABLED else CachePolicy.ENABLED).build()}
                AsyncImage(request,contentDescription=if(media.mediaType=="video") "视频" else "照片",imageLoader=loader,
                    modifier=Modifier.fillMaxSize(),contentScale=fit,
                    onLoading={decoded=false},
                    onSuccess={decoded=true;onDimensions(it.result.drawable.intrinsicWidth,it.result.drawable.intrinsicHeight)},
                    onError={
                        if(budget.renew()) {repository.invalidate(media,usage);url=null;attempt++}
                        else failed=true
                    })
            }
            // A signed URL is not a decoded image: retain progress through download and decode.
            if(ready && !failed && !decoded) CircularProgressIndicator(color=if(original) Color.White else MaterialTheme.colorScheme.primary)
        }
    }
}
