package org.lifevault.app.feature.viewer

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.draw.clip
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import coil.memory.MemoryCache
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.*
import org.lifevault.app.feature.plans.*

@OptIn(ExperimentalFoundationApi::class,coil.annotation.ExperimentalCoilApi::class)
@Composable
fun EventMediaScreen(id:Long,plans:PlansRepository,repository:MediaRepository,loader:ImageLoader,
    refreshSignal:Int=0,onChanged:()->Unit,onUpload:()->Unit,onFeedback:(String)->Unit={}) {
    val pages=remember(id) {PagedList<Media>({it.id}) {repository.list(id,it)}}
    val state by pages.state.collectAsState()
    val grid=rememberLazyGridState()
    val scope=rememberCoroutineScope()
    var event by remember(id) {mutableStateOf<Event?>(null)}
    var eventFailed by remember {mutableStateOf(false)}
    var refresh by remember {mutableIntStateOf(0)}
    var selected by remember {mutableStateOf(emptySet<Long>())}
    var selecting by remember {mutableStateOf(false)}
    BackHandler(enabled=selecting) {
        selected=emptySet()
        selecting=false
    }
    var removed by remember {mutableStateOf(emptySet<Long>())}
    var viewing by remember {mutableStateOf<Long?>(null)}
    var deleting by remember {mutableStateOf(emptySet<Long>())}
    var busy by remember {mutableStateOf(false)}
    var deleteFailed by remember {mutableStateOf(false)}
    var pendingCover by remember(id) {mutableStateOf<Long?>(null)}
    var coverSaving by remember(id) {mutableStateOf(false)}
    var coverFailed by remember(id) {mutableStateOf(false)}
    var eventRequestEpoch by remember(id) {mutableIntStateOf(0)}
    var appliedSignal by remember {mutableIntStateOf(refreshSignal)}
    LaunchedEffect(refreshSignal,viewing==null,grid.firstVisibleItemIndex==0) {
        if(refreshSignal!=appliedSignal && viewing==null && grid.firstVisibleItemIndex==0) {
            appliedSignal=refreshSignal;refresh++;pages.refresh()
        }
    }
    val items=state.items.filterNot {it.id in removed}
    val total=(state.total-state.items.count {it.id in removed}).coerceAtLeast(0)
    LaunchedEffect(id) {pages.loadNext()}
    LaunchedEffect(id,refresh,coverSaving) {
        if(coverSaving) return@LaunchedEffect
        val epoch=eventRequestEpoch
        eventFailed=false
        try {
            val loaded=plans.event(id)
            if(epoch==eventRequestEpoch) event=loaded
        } catch(e:CancellationException) {throw e}
        catch(_:Exception) {if(epoch==eventRequestEpoch) eventFailed=true}
    }
    val singleSelected=items.singleOrNull {it.id==selected.singleOrNull()}
    Column(Modifier.fillMaxSize()) {
        EventMediaHeader(event,eventFailed,total,selecting,selected.size,state.loading,!busy && !coverSaving,
            refreshSignal!=appliedSignal,onRetryEvent={refresh++},
            onSelect={selecting=!selecting;selected=emptySet()},
            onRefresh={selected=emptySet();appliedSignal=refreshSignal;refresh++;scope.launch {pages.refresh();grid.scrollToItem(0)}},
            onSelectAll={selected=items.map {it.id}.toSet()},onDelete={deleting=selected;deleteFailed=false},
            coverAction={TextButton(enabled=!busy && !coverSaving && singleSelected?.processingStatus=="ready" &&
                singleSelected.uploadStatus in setOf("uploaded","confirmed"),onClick={pendingCover=singleSelected?.id;coverFailed=false}) {Text("设为封面")}},
            onResetCover={pendingCover=0;coverFailed=false})
        LazyVerticalGrid(GridCells.Fixed(3),state=grid,modifier=Modifier.weight(1f),
            contentPadding=PaddingValues(horizontal=16.dp,vertical=8.dp),verticalArrangement=Arrangement.spacedBy(4.dp),horizontalArrangement=Arrangement.spacedBy(4.dp)) {
            items(items,key={it.id}) {media ->
                Box(Modifier.aspectRatio(1f).clip(MaterialTheme.shapes.extraSmall).background(MaterialTheme.colorScheme.surfaceVariant).combinedClickable(
                    onClick={if(selecting) selected=if(media.id in selected) selected-media.id else selected+media.id else viewing=media.id},
                    onLongClick={selecting=true;selected=selected+media.id})) {
                    MediaImage(media,media.thumbnailUsage,repository,loader,Modifier.fillMaxSize())
                    if(event?.cover?.displayMediaId==media.id) Surface(color=MaterialTheme.colorScheme.primary,
                        shape=MaterialTheme.shapes.extraSmall,modifier=Modifier.align(Alignment.TopStart).padding(6.dp)) {
                        Text("封面",style=MaterialTheme.typography.labelSmall,modifier=Modifier.padding(horizontal=6.dp,vertical=3.dp))
                    }
                    if(media.mediaType=="video") Text("▶",Modifier.align(Alignment.BottomStart).background(MaterialTheme.colorScheme.surface.copy(alpha=.85f)).padding(6.dp))
                    if(selecting) Checkbox(checked=media.id in selected,onCheckedChange={checked->selected=if(checked) selected+media.id else selected-media.id},
                        modifier=Modifier.align(Alignment.TopEnd).semantics {contentDescription="选择影像：${media.originalName}"})
                }
            }
            item(key="footer",span={GridItemSpan(maxLineSpan)}) {
                // Keep the effect alive while loading; removing it would cancel its own page request.
                LaunchedEffect(state.next,state.refreshVersion) {if(state.loaded && state.next!=null && !state.error) pages.loadNext()}
                Box(Modifier.fillMaxWidth().padding(20.dp),contentAlignment=Alignment.Center) {
                    when {
                        state.loading -> CircularProgressIndicator()
                        state.error -> TextButton(onClick={scope.launch {pages.retry()}}) {Text("加载失败，点击重试")}
                        state.loaded && items.isEmpty() -> Text("这个事件还没有影像")
                        state.next!=null -> TextButton(onClick={scope.launch {pages.loadNext()}}) {Text("加载更多")}
                    }
                }
            }
        }
        Surface(color=MaterialTheme.colorScheme.surfaceContainerLow) {
            Button(onClick=onUpload,shape=MaterialTheme.shapes.medium,modifier=Modifier.fillMaxWidth().padding(horizontal=16.dp,vertical=12.dp).heightIn(min=48.dp)) {Text("＋ 上传照片 / 视频")}
        }
    }
    viewing?.let {initial ->
        MediaViewer(items,initial,total,state.next!=null,state.loading,repository,loader,onMore={pages.retry()},
            onClose={viewing=null},onDelete={deleting=setOf(it);deleteFailed=false})
    }
    pendingCover?.let {target ->
        AlertDialog(onDismissRequest={if(!coverSaving) pendingCover=null},
            title={Text(if(target==0L) "恢复自动封面？" else "设置事件封面？")},
            text={Column(verticalArrangement=Arrangement.spacedBy(12.dp)) {
                Text(if(target==0L) "恢复后，将按最新可用影像自动选择封面。" else "将选中的影像设为事件封面？以后上传新影像也会保留你的选择。")
                if(coverFailed) Text("封面设置失败，请重试。",color=MaterialTheme.colorScheme.error)
            }},dismissButton={TextButton(enabled=!coverSaving,onClick={pendingCover=null}) {Text("取消")}},
            confirmButton={TextButton(enabled=!coverSaving,onClick={
                // A fast save can start and finish within one frame: flag-based cancellation alone
                // would miss it. Invalidate every pre-write GET before dispatching the write.
                eventRequestEpoch++
                coverSaving=true;coverFailed=false
                scope.launch {
                    try {
                        event=plans.setCover(id,target)
                        pendingCover=null
                        onChanged()
                        onFeedback(if(target==0L) "已恢复自动封面" else "封面已更新")
                    } catch(e:CancellationException) {throw e} catch(_:Exception) {coverFailed=true}
                    finally {coverSaving=false;refresh++}
                }
            }) {Text(if(coverSaving) "正在保存…" else if(target==0L) "确认恢复" else "确认设置")}})
    }
    if(deleting.isNotEmpty()) AlertDialog(onDismissRequest={if(!busy) deleting=emptySet()},title={Text("删除 ${deleting.size} 项影像？")},
        text={Text(if(deleteFailed) "部分或全部影像未能删除，请重试。未确认删除的项目仍保留。" else "确认后将从这个事件中删除所选影像。")},
        dismissButton={TextButton(enabled=!busy,onClick={deleting=emptySet()}) {Text("取消")}},
        confirmButton={TextButton(enabled=!busy,onClick={
            busy=true;deleteFailed=false
            scope.launch {
                try {
                    val confirmed=repository.delete(deleting)
                    removed=removed+confirmed;selected=remainingSelection(selected,confirmed)
                    // The viewer may have swiped away from its initial ID; close it after deletion.
                    if(confirmed.isNotEmpty()) viewing=null
                    state.items.filter {it.id in confirmed}.forEach {media ->
                        listOf("thumbnail","cover","original").forEach {usage ->
                            repository.invalidate(media,usage)
                            loader.memoryCache?.remove(MemoryCache.Key(repository.imageKey(media,usage)))
                            loader.diskCache?.remove(repository.imageKey(media,usage))
                        }
                    }
                    deleting=remainingSelection(deleting,confirmed);deleteFailed=deleting.isNotEmpty()
                    if(confirmed.isNotEmpty()) {onChanged();refresh++;pages.refresh()}
                } catch(e:CancellationException) {throw e} catch(_:Exception) {deleteFailed=true}
                finally {busy=false}
            }
        }) {Text(if(busy) "正在删除…" else "删除",color=MaterialTheme.colorScheme.error)}})
}
