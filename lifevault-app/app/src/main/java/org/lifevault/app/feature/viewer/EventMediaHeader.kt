package org.lifevault.app.feature.viewer

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import org.lifevault.app.core.model.Event
import org.lifevault.app.feature.events.NoteSummary

/** Outside the lazy grid: browsing media never moves event information or actions. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun EventMediaHeader(event:Event?,eventFailed:Boolean,total:Int,selecting:Boolean,selectedCount:Int,
    loading:Boolean,enabled:Boolean,hasNewMedia:Boolean,onRetryEvent:()->Unit,onSelect:()->Unit,
    onRefresh:()->Unit,onSelectAll:()->Unit,onDelete:()->Unit,
    coverAction:(@Composable ()->Unit)?=null,onResetCover:(()->Unit)?=null) {
    Column(Modifier.fillMaxWidth().padding(start=24.dp,end=24.dp,top=8.dp,bottom=4.dp),verticalArrangement=Arrangement.spacedBy(4.dp)) {
        event?.let {
            Text(it.name,style=MaterialTheme.typography.headlineSmall,maxLines=2,overflow=TextOverflow.Ellipsis)
            Text(listOf(it.eventDate,it.location).filter(String::isNotBlank).joinToString(" · "),
                style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines=2,overflow=TextOverflow.Ellipsis)
            NoteSummary(it.noteJson,expandInDialog=true)
            if(it.coverMediaId>0 && onResetCover!=null) TextButton(enabled=enabled,onClick=onResetCover) {Text("恢复自动封面")}
        }
        if(eventFailed) TextButton(onClick=onRetryEvent,enabled=enabled) {Text("事件信息加载失败，重试")}
        if(hasNewMedia) Text("有新影像已保存，可刷新查看",style=MaterialTheme.typography.bodySmall)
        Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically) {
            Text(if(selecting) "已选 $selectedCount 项" else "影像 · $total 项",modifier=Modifier.weight(1f))
            TextButton(enabled=enabled,onClick=onSelect) {Text(if(selecting) "取消选择" else "选择")}
            TextButton(enabled=enabled && !loading,onClick=onRefresh) {Text("刷新")}
        }
        if(selecting) FlowRow(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.SpaceBetween) {
            TextButton(enabled=enabled,onClick=onSelectAll) {Text("全选已加载")}
            coverAction?.invoke()
            TextButton(enabled=enabled && selectedCount>0,onClick=onDelete) {Text("删除",color=MaterialTheme.colorScheme.error)}
        }
    }
    HorizontalDivider(color=MaterialTheme.colorScheme.outlineVariant)
}
