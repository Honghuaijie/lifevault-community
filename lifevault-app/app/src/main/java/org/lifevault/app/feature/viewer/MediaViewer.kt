package org.lifevault.app.feature.viewer

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.pager.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import coil.ImageLoader
import kotlinx.coroutines.launch
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.Media

@Composable
fun MediaViewer(items:List<Media>,initialId:Long,total:Int,hasMore:Boolean,loading:Boolean,
    repository:MediaRepository,loader:ImageLoader,onMore:suspend ()->Unit,onClose:()->Unit,onDelete:(Long)->Unit,allowDelete:Boolean=true) {
    if(items.isEmpty()) return
    val controller=remember {ViewerState()}
    val viewing by controller.state.collectAsState()
    val pager=rememberPagerState(initialPage=items.indexOfFirst {it.id==initialId}.coerceAtLeast(0),pageCount={items.size})
    val scope=rememberCoroutineScope()
    var info by remember {mutableStateOf(false)}
    val current=items.getOrNull(pager.currentPage)
    LaunchedEffect(current?.id) {current?.let {controller.open(it)}}
    LaunchedEffect(pager.isScrollInProgress) {if(pager.isScrollInProgress) controller.stop()}
    val lifecycle=LocalLifecycleOwner.current.lifecycle
    DisposableEffect(lifecycle) {
        val observer=LifecycleEventObserver {_,event->if(event==Lifecycle.Event.ON_PAUSE || event==Lifecycle.Event.ON_STOP) controller.stop()}
        lifecycle.addObserver(observer)
        onDispose {lifecycle.removeObserver(observer);controller.close()}
    }
    Dialog(onDismissRequest=onClose,properties=DialogProperties(usePlatformDefaultWidth=false,decorFitsSystemWindows=false)) {
        val view=LocalView.current
        DisposableEffect(view) {
            val window=(view.parent as? DialogWindowProvider)?.window
            window?.let {
                @Suppress("DEPRECATION")
                it.statusBarColor=android.graphics.Color.BLACK
                @Suppress("DEPRECATION")
                it.navigationBarColor=android.graphics.Color.BLACK
                WindowCompat.getInsetsController(it,view).apply {isAppearanceLightStatusBars=false;isAppearanceLightNavigationBars=false}
            }
            onDispose {}
        }
        MaterialTheme(colorScheme=darkColorScheme()) {
            Column(Modifier.fillMaxSize().background(Color.Black).safeDrawingPadding()) {
                Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.SpaceBetween) {
                    TextButton(onClick=onClose) {Text("关闭")}
                    Text("${pager.currentPage+1} / ${total.coerceAtLeast(items.size)}",Modifier.padding(16.dp),color=Color.White)
                    TextButton(onClick={controller.stop();info=true}) {Text("信息")}
                }
                HorizontalPager(pager,key={items[it].id},userScrollEnabled=viewing.canSwipe,modifier=Modifier.weight(1f)) {index ->
                    val media=items[index]
                    if(index==pager.currentPage && viewing.id==media.id) key(media.id) {
                        if(media.mediaType=="video") VideoPane(media,repository,loader,controller,Modifier.fillMaxSize())
                        else PhotoPane(media,repository,loader,controller,Modifier.fillMaxSize())
                    } else MediaImage(media,media.thumbnailUsage,repository,loader,Modifier.fillMaxSize(),androidx.compose.ui.layout.ContentScale.Fit)
                }
                Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.SpaceBetween) {
                    TextButton(enabled=pager.currentPage>0,onClick={controller.stop();controller.zoom(1f);scope.launch {pager.scrollToPage(pager.currentPage-1)}}) {Text("上一项")}
                    if(!viewing.isVideo) TextButton(onClick={controller.zoom(if(viewing.scale>1f) 1f else 2.5f)}) {Text(if(viewing.scale>1f) "还原" else "放大")}
                    TextButton(enabled=!loading && (pager.currentPage<items.lastIndex || hasMore),onClick={
                        controller.stop();controller.zoom(1f)
                        scope.launch {
                            val next=nextMediaIndex(pager.currentPage,items.size,hasMore)
                            if(next!=null) pager.scrollToPage(next) else onMore()
                        }
                    }) {Text(if(loading) "加载中" else if(pager.currentPage==items.lastIndex && hasMore) "加载更多" else "下一项")}
                }
            }
            if(info && current!=null) AlertDialog(onDismissRequest={info=false},title={Text("影像信息")},text={
                Column(Modifier.verticalScroll(rememberScrollState()),verticalArrangement=Arrangement.spacedBy(12.dp)) {
                    Text(current.originalName)
                    Text(if(current.mediaType=="video") "视频" else "照片")
                    Text("%.2f MiB".format(current.sizeBytes/1048576.0))
                    Text(current.createdAt)
                    if(current.mimeType.isNotBlank()) Text(current.mimeType)
                }
            },confirmButton={TextButton(onClick={info=false}) {Text("关闭")}},dismissButton={if(allowDelete) TextButton(onClick={info=false;onDelete(current.id)}) {Text("删除",color=MaterialTheme.colorScheme.error)}})
        }
    }
}
