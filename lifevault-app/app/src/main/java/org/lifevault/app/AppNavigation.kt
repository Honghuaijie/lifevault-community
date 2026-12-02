package org.lifevault.app

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Add
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.unit.sp
import androidx.compose.material.icons.filled.Person
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import org.lifevault.app.feature.auth.LoginScreen
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import coil.ImageLoader
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.distinctUntilChanged
import org.lifevault.app.core.background.*
import org.lifevault.app.feature.plans.*
import org.lifevault.app.feature.events.*
import org.lifevault.app.feature.viewer.EventMediaScreen
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.core.media.ThumbnailCache
import org.lifevault.app.feature.uploads.UploadTaskActions
import okhttp3.OkHttpClient
import okhttp3.CookieJar
import org.lifevault.app.feature.settings.*
import org.lifevault.app.feature.trash.*

@Composable
fun AppNavigation(debugTools:@Composable (UploadRuntime)->Unit={}) {
    val context=LocalContext.current
    var runtime by remember {mutableStateOf<UploadRuntime?>(null)}
    var failed by remember {mutableStateOf(false)}
    var attempt by remember {mutableIntStateOf(0)}
    LaunchedEffect(attempt) {
        failed=false
        try {runtime=UploadRuntime.get(context)}
        catch(e:CancellationException) {throw e}
        catch(_:Exception) {failed=true}
    }
    var showUpdate by rememberSaveable { mutableStateOf(false) }
    val loaded=runtime
    if(loaded==null) {
        if(failed) TextButton(onClick={attempt++}) {Text("无法打开本地数据，点击重试")}
        else CircularProgressIndicator()
    } else {
        val session by loaded.session.session.collectAsState()
        if(session.account==null) LoginScreen(loaded)
        else key(session.account!!.id,session.generation) {AuthenticatedApp(loaded,debugTools) { showUpdate = true }}
        if (showUpdate) UpdateSheet(loaded) { showUpdate = false }
    }
}

@OptIn(ExperimentalMaterial3Api::class,coil.annotation.ExperimentalCoilApi::class)
@Composable
private fun AuthenticatedApp(runtime:UploadRuntime,debugTools:@Composable (UploadRuntime)->Unit,onUpdate:()->Unit) {
    val context=LocalContext.current
    val scope=rememberCoroutineScope()
    val session by runtime.session.session.collectAsState()
    val accountId=session.account?.id ?: return
    val browse=rememberSaveable(saver=Saver<BrowseState,ArrayList<String>>(save={it.save()},restore={BrowseState.restore(it)})) {BrowseState()}
    val route by browse.route.collectAsState()
    val model=remember {PlansViewModel(PlansRepository(runtime.api))}
    val accountBusy by runtime.session.accountOperation.busy.collectAsState()
    val accountRepository=remember {AccountRepository(runtime.api::request)}
    val accountActions=remember {AccountActions(runtime.session, UploadProcessState::isHeld, runtime::resumeUploadsAfterRejectedPassword, runtime::pauseUploads)}
    val trash=remember {TrashViewModel(TrashRepository(runtime.api::request))}
    LaunchedEffect(accountId,session.generation) { UploadProcessState.resumeAccountForSession(accountId,session.generation) }
    val writer=remember {EventsRepository(runtime.api)}
    val mediaRevisions=remember {mutableStateMapOf<Long,Int>()}
    LaunchedEffect(accountId) {
        var previous:Map<String,Pair<Long,String>>?=null
        runtime.database.uploads().observe(accountId).map {list ->
            list.filter {it.state=="saved"}.associate {it.taskId to (it.eventId to it.processingStatus)}
        }.distinctUntilChanged().collect {saved ->
            val before=previous;previous=saved
            if(before!=null) {
                val changed=saved.filter {(id,value)->before[id]!=value}.values.map {it.first}.distinct()
                val plans=mutableSetOf<Long>()
                for(eventId in changed) {
                    mediaRevisions[eventId]=(mediaRevisions[eventId]?:0)+1
                    try {plans+=model.repository.event(eventId).planId}
                    catch(e:CancellationException) {throw e} catch(_:Exception) { /* The event may have been removed. */ }
                }
                if(changed.isNotEmpty()) model.refreshChanged(*plans.toLongArray())
            }
        }
    }
    var editing by rememberSaveable {mutableStateOf<String?>(null)}
    var revision by remember {mutableIntStateOf(0)}
    val feedback=remember {SnackbarHostState()}
    val media=remember {MediaRepository(accountId,runtime.api)}
    val thumbnails=remember {ThumbnailCache.get(context.applicationContext)}
    val loader=remember {ImageLoader.Builder(context.applicationContext).diskCache(thumbnails)
        .okHttpClient(OkHttpClient.Builder().cookieJar(CookieJar.NO_COOKIES).followSslRedirects(false).build()).build()}
    DisposableEffect(loader) {onDispose {media.urls.close();loader.shutdown();loader.memoryCache?.clear();thumbnails.clear()}}
    val scheduler=remember {UploadScheduler(context.applicationContext)}
    val lifecycle=LocalLifecycleOwner.current.lifecycle
    var visible by remember {mutableStateOf(lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED))}
    val uploadActions=remember {UploadTaskActions(runtime,accountId,session.generation)}
    var processingStatusFailed by remember {mutableStateOf(false)}
    LaunchedEffect(visible) {
        while(visible) {
            try {processingStatusFailed=!uploadActions.refreshProcessing()}
            catch(e:CancellationException) {throw e}
            catch(_:Exception) {processingStatusFailed=true}
            delay(5000)
        }
    }
    DisposableEffect(lifecycle) {
        val observer=LifecycleEventObserver {_,_->visible=lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)}
        lifecycle.addObserver(observer)
        onDispose {lifecycle.removeObserver(observer)}
    }
    LaunchedEffect(visible) {
        if(visible) {
            val tasks=withContext(Dispatchers.IO) {runtime.database.uploads().list(accountId)}
            if(tasks.any {it.state in setOf("queued","preparing","uploading","confirming","waiting_retry","waiting_network","paused_auth") ||
                (it.state=="saved" && (it.sourceUri!=null || it.privatePath!=null))}) scheduler.schedule(accountId,ScheduleReason.APP_VISIBLE)
        }
    }
    BackHandler(route!="plans") {if(!accountBusy) browse.back()}
    val mine=route in setOf("mine","account","trash")
    val planId=route.split(':').getOrNull(1)?.toLongOrNull()
    val title by produceState(if(route=="plans") "我的计划" else if(mine) "我的" else if(route=="uploads") "上传任务" else "事件",route,revision) {
        value=when {
            route=="plans" -> "我的计划"
            route=="mine" -> "我的"
            route=="account" -> "账号设置"
            route=="trash" -> "回收站"
            route=="uploads" -> "上传任务"
            route.startsWith("events:") -> try {model.repository.plan(planId!!).name} catch(e:CancellationException) {throw e} catch(_:Exception) {"事件"}
            else -> "事件详情"
        }
    }
    Scaffold(snackbarHost={SnackbarHost(feedback)},topBar={
        if(route in setOf("plans","mine")) Row(Modifier.fillMaxWidth().padding(start=24.dp,end=16.dp,top=16.dp,bottom=8.dp),
            verticalAlignment=androidx.compose.ui.Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("LIFEVAULT",style=MaterialTheme.typography.labelSmall,color=MaterialTheme.colorScheme.primary,letterSpacing=2.sp)
                Text(title,style=MaterialTheme.typography.headlineMedium)
            }
            if(route=="plans") FilledIconButton(onClick={editing="plan:0"},shape=CircleShape,modifier=Modifier.size(48.dp)) {Icon(Icons.Default.Add,"新建计划")}
        } else CenterAlignedTopAppBar(title={Text(if(route.startsWith("events:")) "计划详情" else title,style=MaterialTheme.typography.titleSmall,maxLines=1)},
            navigationIcon={IconButton(enabled=!accountBusy,onClick={browse.back()}) {Icon(Icons.AutoMirrored.Filled.ArrowBack,"返回")}},
            actions={when {
                route.startsWith("events:") -> IconButton(onClick={editing="event:0:$planId"}) {Icon(Icons.Default.Add,"新建事件")}
                route.startsWith("event:") -> TextButton(onClick={editing="event:${route.split(':')[2]}:$planId"}) {Text("编辑")}
            }})
    },bottomBar={
        if(route in setOf("plans","mine") || route.startsWith("events:")) NavigationBar(containerColor=MaterialTheme.colorScheme.surfaceContainerLow,tonalElevation=0.dp) {
            NavigationBarItem(selected=!mine,onClick={browse.go("plans")},icon={Icon(Icons.Default.Home,null)},label={Text("计划")})
            NavigationBarItem(selected=mine,onClick={browse.go("mine")},icon={Icon(Icons.Default.Person,null)},label={Text("我的")})
        }
    }) {padding ->
        Box(Modifier.fillMaxSize().padding(padding)) {
            key(route) {
                when {
                    route=="plans" -> PlansScreen(model,browse,loader) {editing="plan:$it"}
                    route.startsWith("events:") -> PlanDetailScreen(planId!!,model,browse,loader,
                        title=title,onEditPlan={editing="plan:$planId"},onCreateEvent={editing="event:0:$planId"}) {editing="event:$it:$planId"}
                    route.startsWith("event:") -> key(revision) {EventMediaScreen(route.split(':')[2].toLong(),model.repository,media,loader,
                        refreshSignal=mediaRevisions[route.split(':')[2].toLong()]?:0,
                        onChanged={scope.launch {model.refreshChanged(planId!!)}},onUpload={browse.go("uploads")},
                        onFeedback={message -> scope.launch {feedback.showSnackbar(message)}})}
                    route=="uploads" -> UploadScreen(runtime,media,loader,browse.uploadTarget()?.first,browse.uploadTarget()?.second,processingStatusFailed) {debugTools(runtime)}
                    route=="account" -> AccountScreen(accountRepository,accountActions::logout,accountActions::changePassword,onBusy={},operationBusy=accountBusy)
                    route=="trash" -> TrashScreen(trash,media,loader) {
                        model.refreshAllChanged()
                        revision++
                    }
                    else -> MyScreen(session.account?.username.orEmpty(),
                        onAccount={browse.go("account")},onTrash={browse.go("trash")},onUploads={browse.go("uploads")},onUpdate=onUpdate)
                }
            }
        }
    }
    editing?.let {target -> key(target) {
        ManagementEditor(target,model.repository,writer,onClose={editing=null},onDone={result ->
            editing=null;revision++
            when(result.kind) {
                "planDeleted" -> browse.go("plans")
                "eventDeleted" -> browse.openPlan(result.planId)
                "eventMoved","eventSaved" -> browse.openEvent(result.planId,result.id)
                "planSaved" -> browse.openPlan(result.id)
            }
            scope.launch {
                model.refreshChanged(result.oldPlanId,result.planId)
                feedback.showSnackbar(when(result.kind) {"planDeleted"->"计划已删除";"eventDeleted"->"事件已移入回收站";"eventMoved"->"事件已移动";else->"已保存"})
            }
        })
    }}
}
