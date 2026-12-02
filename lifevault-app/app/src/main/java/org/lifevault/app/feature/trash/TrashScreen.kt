package org.lifevault.app.feature.trash

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import kotlinx.coroutines.launch
import org.lifevault.app.core.design.ContentState
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.model.Media
import org.lifevault.app.feature.events.NoteSummary
import org.lifevault.app.feature.settings.displayDate
import org.lifevault.app.feature.viewer.MediaImage
import org.lifevault.app.feature.viewer.MediaViewer

private data class DeleteConfirmation(val event: Boolean, val id: Long, val name: String)

@Composable
fun TrashScreen(model: TrashViewModel, media: MediaRepository, loader: ImageLoader, onChanged: suspend () -> Unit) {
    val state by model.state.collectAsState()
    val scope = rememberCoroutineScope()
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var expanded by rememberSaveable { mutableStateOf<Long?>(null) }
    var pending by remember { mutableStateOf<DeleteConfirmation?>(null) }
    var preview by remember { mutableStateOf<List<Media>>(emptyList()) }
    var initialId by remember { mutableLongStateOf(0) }
    val enabled = !state.busy && !state.stale
    LaunchedEffect(Unit) { model.refresh() }
    fun open(items: List<Media>, id: Long) { preview = items; initialId = id }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(20.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
        item {
            Text("删除内容保留 30 天，之后由服务端自动清理。", style = MaterialTheme.typography.bodyMedium)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                FilterChip(selected = tab == 0, onClick = { tab = 0 }, label = { Text("事件") })
                FilterChip(selected = tab == 1, onClick = { tab = 1 }, label = { Text("影像") })
                TextButton(enabled = !state.busy, onClick = { scope.launch { model.refresh() } }) { Text("刷新") }
            }
        }
        state.message?.let { message -> item { Text(message, color = MaterialTheme.colorScheme.primary) } }
        if(state.busy) item { ContentState("正在处理…", loading = true) }
        state.error?.let { message -> item { ContentState(message, onRetry = if(state.busy) null else { { scope.launch { model.refresh() }; Unit } }) } }
        val snapshot = state.snapshot
        if(snapshot != null) {
            if(tab == 0) {
                if(snapshot.events.isEmpty() && !state.busy && !state.stale) item { ContentState("暂无已删除事件") }
                items(snapshot.events, key = { "event:${it.event.id}" }) { item ->
                    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow), border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Text(item.event.name, style = MaterialTheme.typography.titleMedium)
                            Text(listOf(item.event.eventDate,item.event.location).filter { it.isNotBlank() }.joinToString(" · "))
                            Retention(item.deletedAt,item.purgeAt)
                            Row {
                                TextButton(onClick = { expanded = if(expanded == item.event.id) null else item.event.id }) { Text(if(expanded == item.event.id) "收起内容" else "查看内容") }
                                TextButton(enabled = enabled, onClick = { scope.launch { if(model.restore(item)) onChanged() } }) { Text("恢复") }
                            }
                            TextButton(enabled = enabled, onClick = { pending = DeleteConfirmation(true,item.event.id,item.event.name) }) {
                                Text("永久删除", color = MaterialTheme.colorScheme.error)
                            }
                            if(expanded == item.event.id) {
                                if(item.event.noteJson.isNotBlank()) NoteSummary(item.event.noteJson)
                                val contents = snapshot.media.filter { it.media.eventId == item.event.id }.map { it.media }
                                if(contents.isEmpty()) Text("该事件没有影像")
                                else {
                                    Text("包含 ${contents.size} 项影像；恢复事件不会恢复此前单独删除的影像。")
                                    // 展开内容提供入口，完整集合交由已有分页查看器滑动浏览。
                                    contents.take(4).forEach { image ->
                                        TextButton(onClick = { open(contents,image.id) }) { Text(image.originalName.ifBlank { "影像 #${image.id}" },maxLines = 2,overflow = TextOverflow.Ellipsis) }
                                    }
                                    if(contents.size > 4) TextButton(onClick = { open(contents,contents.first().id) }) { Text("查看全部影像") }
                                    TextButton(onClick = { tab = 1 }) { Text("前往影像分类处理单项") }
                                }
                            }
                        }
                    }
                }
            } else {
                if(snapshot.media.isEmpty() && !state.busy && !state.stale) item { ContentState("暂无已删除影像") }
                items(snapshot.media,key = { "media:${it.media.id}" }) { item ->
                    val parent = snapshot.events.firstOrNull { it.event.id == item.media.eventId }
                    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow), border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)) {
                        Column(Modifier.padding(16.dp),verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                Card(onClick = { open(listOf(item.media),item.media.id) }) {
                                    MediaImage(item.media,item.media.thumbnailUsage,media,loader,Modifier.size(72.dp))
                                }
                                Column(Modifier.weight(1f)) {
                                    Text(item.media.originalName.ifBlank { "影像 #${item.media.id}" },maxLines = 3,overflow = TextOverflow.Ellipsis)
                                    Text("所属事件：${snapshot.eventNames[item.media.eventId] ?: "未知事件"}",style = MaterialTheme.typography.bodySmall)
                                }
                            }
                            Retention(item.deletedAt,item.purgeAt)
                            if(parent != null) {
                                Text("请先恢复所属事件，再恢复影像。")
                                TextButton(onClick = { expanded = parent.event.id; tab = 0 }) { Text("前往恢复事件：${parent.event.name}") }
                            }
                            Row {
                                TextButton(enabled = enabled && parent == null, onClick = { scope.launch { if(model.restore(item)) onChanged() } }) { Text("恢复") }
                                TextButton(enabled = enabled, onClick = { pending = DeleteConfirmation(false,item.media.id,item.media.originalName) }) { Text("永久删除",color = MaterialTheme.colorScheme.error) }
                            }
                        }
                    }
                }
            }
        }
    }
    pending?.let { target ->
        AlertDialog(onDismissRequest = { pending = null },title = { Text("永久删除“${target.name}”") },
            text = { Text(if(target.event) "此操作无法恢复。事件中仍有影像时，需要先在影像分类中永久删除这些内容，再删除事件。"
                else "此操作会删除云端原文件，无法恢复。确认继续吗？") },
            confirmButton = { TextButton(enabled = enabled,onClick = {
                pending = null
                scope.launch { if(model.delete(target.event,target.id)) onChanged() }
            }) { Text("永久删除",color = MaterialTheme.colorScheme.error) } },
            dismissButton = { TextButton(onClick = { pending = null }) { Text("取消") } })
    }
    if(preview.isNotEmpty()) MediaViewer(preview,initialId,preview.size,false,false,media,loader,{},
        onClose = { preview = emptyList() },onDelete = {},allowDelete = false)
}

@Composable
private fun Retention(deletedAt: String, purgeAt: String) {
    Text("删除于 ${displayDate(deletedAt)}\n保留至 ${displayDate(purgeAt)}",style = MaterialTheme.typography.bodySmall)
}
