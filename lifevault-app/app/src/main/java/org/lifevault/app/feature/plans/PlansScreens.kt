package org.lifevault.app.feature.plans

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import org.lifevault.app.core.design.*
import org.lifevault.app.core.model.*

class PlansViewModel(val repository:PlansRepository) {
    val plans=PagedList<Plan>({it.id},repository::list)
    private val eventPages=mutableMapOf<Long,PagedList<Event>>()
    fun events(planId:Long)=eventPages.getOrPut(planId) {PagedList({it.id}) {repository.events(planId,it)}}
    suspend fun refreshAllChanged() { refreshChanged(*eventPages.keys.toLongArray()) }
    suspend fun refreshChanged(vararg planIds:Long) {
        plans.refresh()
        planIds.distinct().forEach {eventPages[it]?.refresh()}
    }
}

@Composable
fun PlansScreen(model:PlansViewModel,browse:BrowseState,loader:ImageLoader,onManage:(Long)->Unit={}) {
    PageList(model.plans,"plans",browse,"还没有计划",{it.id}) {plan ->
        PlanCard(plan,model.repository,loader,onManage={onManage(plan.id)}) {browse.openPlan(plan.id)}
    }
}

@Composable
fun PlanDetailScreen(planId:Long,model:PlansViewModel,browse:BrowseState,loader:ImageLoader,
    title:String,onEditPlan:()->Unit,onCreateEvent:()->Unit,onManage:(Long)->Unit={}) {
    PageList(model.events(planId),"events:$planId",browse,"这个计划还没有事件",{it.id},
        header={PlanDetailHeader(title,onEditPlan,onCreateEvent)}) {event ->
        EventCard(event,model.repository,loader,onManage={onManage(event.id)}) {browse.openEvent(planId,event.id)}
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PlanDetailHeader(title:String,onEditPlan:()->Unit,onCreateEvent:()->Unit) {
    Column(Modifier.fillMaxWidth(),verticalArrangement=Arrangement.spacedBy(12.dp)) {
        // The real plan name lives in the scrollable content, without a line limit.
        Text(title,style=MaterialTheme.typography.headlineSmall,
            modifier=Modifier.fillMaxWidth().semantics {heading()})
        FlowRow(horizontalArrangement=Arrangement.spacedBy(8.dp),verticalArrangement=Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick=onEditPlan) {Text("编辑计划")}
            Button(onClick=onCreateEvent) {Text("新建事件")}
        }
    }
}

@Composable
private fun <T> PageList(pager:PagedList<T>,route:String,browse:BrowseState,emptyLabel:String,id:(T)->Long,
    header:(@Composable ()->Unit)?=null,card:@Composable (T)->Unit) {
    val state by pager.state.collectAsState()
    val anchor=remember(route) {browse.anchor(route)}
    val list=rememberLazyListState(anchor.index,anchor.offset)
    val scope=rememberCoroutineScope()
    var restored by remember {mutableStateOf(false)}
    LaunchedEffect(pager) {
        if(!pager.state.value.loaded) pager.loadNext()
        while(pager.state.value.items.size<=anchor.index && pager.state.value.next!=null && !pager.state.value.error) pager.loadNext()
        restored=true
    }
    LaunchedEffect(list,restored) {
        if(restored) snapshotFlow {list.firstVisibleItemIndex to list.firstVisibleItemScrollOffset}.distinctUntilChanged().collect {(index,offset)->browse.saveAnchor(route,index,offset)}
    }
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(horizontal=20.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.SpaceBetween) {
            Text(if(state.loaded) if(route=="plans") "${state.total} 个计划 · 按最近更新时间排列" else "${state.total} 个事件 · 按发生日期倒序" else "",modifier=Modifier.weight(1f),style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
            TextButton(enabled=!state.loading,onClick={scope.launch {pager.refresh();list.scrollToItem(0)}}) {Text("刷新")}
        }
        if(!restored) Box(Modifier.fillMaxSize(),contentAlignment=Alignment.Center) {CircularProgressIndicator()}
        else LazyColumn(state=list,modifier=Modifier.fillMaxSize(),contentPadding=PaddingValues(start=20.dp,end=20.dp,bottom=24.dp),verticalArrangement=Arrangement.spacedBy(14.dp)) {
            if(header!=null) item(key="plan-header") {header()}
            items(state.items,key=id) { key(state.refreshVersion) { card(it) } }
            if(state.items.isEmpty() && !state.loading && !state.error) item {ContentState(emptyLabel)}
            item {
                LaunchedEffect(state.next,state.error) {if(state.next!=null && !state.error) pager.loadNext()}
                Column(Modifier.fillMaxWidth(),horizontalAlignment=Alignment.CenterHorizontally) {
                    if(state.loading) CircularProgressIndicator(Modifier.padding(16.dp).size(24.dp))
                    else if(state.error) {
                        Text("加载失败，请检查网络",color=MaterialTheme.colorScheme.error)
                        TextButton(onClick={scope.launch {pager.retry()}}) {Text("重试")}
                    } else if(state.next!=null) {
                        TextButton(onClick={scope.launch {pager.loadNext()}}) {Text("加载更多")}
                    }
                }
            }
        }
    }
}
