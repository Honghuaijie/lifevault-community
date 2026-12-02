package org.lifevault.app.feature.viewer

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import androidx.media3.common.*
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.datasource.HttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.ui.PlayerView
import coil.ImageLoader
import kotlinx.coroutines.CancellationException
import org.lifevault.app.core.media.*
import org.lifevault.app.core.model.Media

@androidx.annotation.OptIn(UnstableApi::class)
@Composable
fun VideoPane(media:Media,repository:MediaRepository,loader:ImageLoader,controller:ViewerState,modifier:Modifier) {
    val viewing by controller.state.collectAsState()
    var position by remember(media.id) {mutableLongStateOf(0L)}
    var attempt by remember(media.id) {mutableIntStateOf(0)}
    var budget by remember(media.id) {mutableStateOf(MediaRetryBudget())}
    var url by remember(media.id) {mutableStateOf<String?>(null)}
    var failed by remember(media.id) {mutableStateOf(false)}
    LaunchedEffect(viewing.playing,attempt) {
        url=null
        if(viewing.playing) {
            failed=false
            try {url=repository.url(media,"original").url}
            catch(e:CancellationException) {throw e}
            catch(_:Exception) {failed=true}
        }
    }
    Box(modifier,contentAlignment=Alignment.Center) {
        if(!viewing.playing || failed) {
            MediaImage(media,media.thumbnailUsage,repository,loader,Modifier.fillMaxSize(),androidx.compose.ui.layout.ContentScale.Fit)
            Button(onClick={failed=false;budget=MediaRetryBudget();repository.invalidate(media,"original");attempt++;controller.play()}) {
                Text(if(failed) "播放失败，点击重试" else "播放")
            }
        } else if(url==null) CircularProgressIndicator()
        else key(url,attempt) {
            val context=LocalContext.current
            val player=remember {
                ExoPlayer.Builder(context).setMediaSourceFactory(DefaultMediaSourceFactory(
                    DefaultHttpDataSource.Factory().setAllowCrossProtocolRedirects(false))).build()
            }
            DisposableEffect(player) {
                val listener=object:Player.Listener {
                    override fun onPlaybackStateChanged(state:Int) {
                        if(state==Player.STATE_ENDED) {position=0;controller.stop()}
                    }
                    override fun onPlayerError(error:PlaybackException) {
                        position=player.currentPosition
                        val http=generateSequence<Throwable>(error) {it.cause}.filterIsInstance<HttpDataSource.InvalidResponseCodeException>().firstOrNull()
                        if(http?.responseCode in listOf(401,403) && budget.renew()) {
                            repository.invalidate(media,"original");url=null;attempt++
                        } else failed=true
                    }
                }
                player.addListener(listener)
                player.setAudioAttributes(AudioAttributes.DEFAULT,true)
                player.setHandleAudioBecomingNoisy(true)
                player.setMediaItem(MediaItem.fromUri(url!!));player.seekTo(position)
                player.prepare();player.playWhenReady=true
                onDispose {
                    if(player.playbackState!=Player.STATE_ENDED) position=player.currentPosition
                    player.removeListener(listener);player.stop();player.release()
                }
            }
            AndroidView(factory={PlayerView(it).apply {this.player=player;keepScreenOn=true}},
                modifier=Modifier.fillMaxSize(),onRelease={it.player=null})
        }
    }
}
