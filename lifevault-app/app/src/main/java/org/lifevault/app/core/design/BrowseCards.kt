package org.lifevault.app.core.design

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.ImageLoader
import coil.compose.AsyncImage
import coil.request.ImageRequest
import kotlinx.coroutines.CancellationException
import org.lifevault.app.core.model.*
import org.lifevault.app.feature.plans.PlansRepository

@Composable
fun CoverImage(cover:EventCover?,repository:PlansRepository,loader:ImageLoader,modifier:Modifier=Modifier) {
    var retry by remember(cover) {mutableIntStateOf(0)}
    val url by produceState<String?>(null,cover,retry) {
        value=null
        if(cover!=null && cover.displayMediaId>0) {
            try {value=repository.coverUrl(cover)}
            catch(e:CancellationException) {throw e}
            catch(_:Exception) {value=null}
        }
    }
    Box(modifier.background(MaterialTheme.colorScheme.primaryContainer.copy(alpha=.35f))) {
        if(url!=null) AsyncImage(model=ImageRequest.Builder(LocalContext.current).data(url).crossfade(true).build(),
            imageLoader=loader,contentDescription=null,contentScale=ContentScale.Crop,modifier=Modifier.fillMaxSize(),
            onError={if(retry==0) retry=1})
    }
}

@Composable
fun PlanCard(plan:Plan,repository:PlansRepository,loader:ImageLoader,onManage:()->Unit={},onOpen:()->Unit) {
    var info by remember {mutableStateOf(false)}
    Card(border=BorderStroke(1.dp,MaterialTheme.colorScheme.outlineVariant),colors=CardDefaults.cardColors(containerColor=Color.White),shape=RoundedCornerShape(20.dp),modifier=Modifier.fillMaxWidth()) {
        Row(Modifier.clickable(onClick=onOpen).padding(12.dp),verticalAlignment=Alignment.CenterVertically) {
            val covers=mosaicCovers(plan.covers)
            Column(Modifier.size(100.dp).clip(RoundedCornerShape(14.dp)),verticalArrangement=Arrangement.spacedBy(3.dp)) {
                if(covers.isEmpty()) Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.primaryContainer.copy(alpha=.25f)))
                else covers.chunked(if(covers.size==4) 2 else covers.size).forEach {row ->
                    Row(Modifier.weight(1f),horizontalArrangement=Arrangement.spacedBy(3.dp)) {
                        row.forEach {cover->CoverImage(cover,repository,loader,Modifier.weight(1f).fillMaxHeight())}
                    }
                }
            }
            Spacer(Modifier.width(16.dp))
            Column(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(7.dp)) {
                Text(plan.name,style=MaterialTheme.typography.titleMedium,maxLines=2)
                if(plan.description.isNotBlank()) Text(plan.description,style=MaterialTheme.typography.bodySmall,maxLines=2,color=MaterialTheme.colorScheme.onSurfaceVariant)
                Text("${plan.eventCount} 个事件",style=MaterialTheme.typography.labelMedium,color=MaterialTheme.colorScheme.primary)
            }
            MoreMenu("${plan.name}的更多操作",onOpen,{info=true},onManage)
        }
    }
    if(info) AlertDialog(onDismissRequest={info=false},title={Text(plan.name)},text={Text(plan.description.ifBlank {"暂无简介"})},confirmButton={TextButton(onClick={info=false}) {Text("关闭")}})
}

@Composable
fun EventCard(event:Event,repository:PlansRepository,loader:ImageLoader,onManage:()->Unit={},onOpen:()->Unit) {
    Card(border=BorderStroke(1.dp,MaterialTheme.colorScheme.outlineVariant),colors=CardDefaults.cardColors(containerColor=Color.White),shape=RoundedCornerShape(20.dp),modifier=Modifier.fillMaxWidth()) {
        Column(Modifier.clickable(onClick=onOpen)) {
            Box {
                CoverImage(event.cover,repository,loader,Modifier.fillMaxWidth().aspectRatio(1.7f))
                Surface(color=Color.White.copy(alpha=.92f),shape=RoundedCornerShape(9.dp),modifier=Modifier.align(Alignment.TopStart).padding(14.dp)) {
                    Text(event.eventDate,style=MaterialTheme.typography.labelMedium,modifier=Modifier.padding(horizontal=10.dp,vertical=6.dp))
                }
                if(event.cover?.displayMediaType=="video") Icon(Icons.Default.PlayArrow,"视频封面",tint=Color.White,modifier=Modifier.align(Alignment.BottomEnd).padding(16.dp).size(28.dp))
            }
            Row(Modifier.padding(start=16.dp,end=6.dp,top=8.dp,bottom=12.dp),verticalAlignment=Alignment.CenterVertically) {
                Column(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(4.dp)) {
                    Text(event.name,style=MaterialTheme.typography.titleMedium)
                    if(event.location.isNotBlank()) Text(event.location,style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
                }
                MoreMenu("${event.name}的更多操作",onOpen,onOpen,onManage)
            }
        }
    }
}

@Composable
private fun MoreMenu(label:String,onOpen:()->Unit,onInfo:()->Unit,onManage:()->Unit) {
    var expanded by remember {mutableStateOf(false)}
    Box {
        IconButton(onClick={expanded=true}) {Icon(Icons.Default.MoreVert,label)}
        DropdownMenu(expanded=expanded,onDismissRequest={expanded=false}) {
            DropdownMenuItem(text={Text("打开")},onClick={expanded=false;onOpen()})
            DropdownMenuItem(text={Text("查看信息")},onClick={expanded=false;onInfo()})
            DropdownMenuItem(text={Text("编辑与管理")},onClick={expanded=false;onManage()})
        }
    }
}
