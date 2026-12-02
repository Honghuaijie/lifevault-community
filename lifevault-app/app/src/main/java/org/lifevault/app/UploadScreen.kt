package org.lifevault.app

import android.Manifest
import android.os.Build
import android.content.pm.PackageManager
import android.content.ClipData
import android.content.ClipboardManager
import androidx.core.content.ContextCompat
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import kotlinx.coroutines.*
import org.lifevault.app.core.background.*
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.media.MediaPicker
import org.lifevault.app.core.upload.UploadRepository
import org.lifevault.app.core.upload.UploadObservation
import org.lifevault.app.core.upload.UploadPhase
import org.lifevault.app.feature.uploads.*
import org.json.JSONObject
import org.lifevault.app.core.design.VaultPanel
import java.net.URLEncoder

@Composable
fun UploadScreen(runtime: UploadRuntime, media:org.lifevault.app.core.media.MediaRepository, loader:coil.ImageLoader, initialPlanId: Long? = null, initialEventId: Long? = null, processingStatusFailed:Boolean=false, extra: @Composable () -> Unit = {}) {
    val context = LocalContext.current
    val session by runtime.session.session.collectAsState()
    val scope = rememberCoroutineScope()
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val scheduler = remember { UploadScheduler(context.applicationContext) }
    val accountId = session.account?.id
    var visible by remember { mutableStateOf(lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) }
    DisposableEffect(lifecycle) {
        val observer = LifecycleEventObserver { _, _ -> visible = lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED) }
        lifecycle.addObserver(observer)
        onDispose { lifecycle.removeObserver(observer) }
    }
    Column(Modifier.fillMaxSize().padding(horizontal = 20.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        extra()
        if (accountId == null) {
            var username by remember { mutableStateOf("") }
            var password by remember { mutableStateOf("") }
            var busy by remember { mutableStateOf(false) }
            var message by remember { mutableStateOf("") }
            OutlinedTextField(username, { username = it }, label = { Text("账号") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(password, { password = it }, label = { Text("密码") }, visualTransformation = PasswordVisualTransformation(),
                singleLine = true, modifier = Modifier.fillMaxWidth())
            Button(enabled = !busy && username.isNotBlank() && password.isNotEmpty(), modifier = Modifier.fillMaxWidth(), onClick = {
                busy = true
                scope.launch {
                    try { withContext(Dispatchers.IO) { runtime.session.login(username.trim(), password) }; password = "" }
                    catch (e: CancellationException) { throw e }
                    catch (_: Exception) { message = "登录失败，请检查账号、密码和网络" }
                    finally { busy = false }
                }
            }) { Text(if (busy) "正在登录…" else "登录") }
            if (message.isNotBlank()) Text(message, color = MaterialTheme.colorScheme.error)
        } else key(accountId, session.generation) {
            UploadSelection(runtime, accountId, session.generation, visible, scheduler, initialPlanId, initialEventId,processingStatusFailed,media,loader)
        }
    }
}

private data class Choice(val id: Long, val name: String)

@Composable
private fun ColumnScope.UploadSelection(runtime: UploadRuntime, accountId: Long, generation: Long, visible: Boolean, scheduler: UploadScheduler, initialPlanId: Long?, initialEventId: Long?,statusFailed:Boolean,media:org.lifevault.app.core.media.MediaRepository,loader:coil.ImageLoader) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val tasks by remember(accountId) { runtime.database.uploads().observe(accountId) }.collectAsState(emptyList())
    val observations by runtime.telemetry.observations.collectAsState()
    val networkAvailable=runtime.online()
    var tick by remember { mutableLongStateOf(System.nanoTime() / 1_000_000) }
    LaunchedEffect(visible) {
        while (visible) { tick = System.nanoTime() / 1_000_000; delay(1000) }
    }
    var plan by remember { mutableStateOf<Choice?>(null) }
    var event by remember { mutableStateOf<Choice?>(null) }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }
    var selectionType by remember { mutableStateOf<String?>(null) }
    var choices by remember { mutableStateOf(emptyList<Choice>()) }
    var nextToken by remember { mutableStateOf("") }
    var loading by remember { mutableStateOf(false) }
    val actions=remember(accountId,generation) {UploadTaskActions(runtime,accountId,generation)}
    val destinations=remember(accountId,generation) {
        val plans=org.lifevault.app.feature.plans.PlansRepository(runtime.api)
        UploadDestinationRepository(plans::event,plans::plan)
    }
    val decodeSlots=remember {kotlinx.coroutines.sync.Semaphore(2)}
    var filter by rememberSaveable {mutableStateOf(UploadFilter.ALL)}
    var onlyCurrent by rememberSaveable {mutableStateOf(initialEventId!=null)}
    var actionId by remember {mutableStateOf<String?>(null)}
    var reselectId by rememberSaveable {mutableStateOf<String?>(null)}
    var processingInfo by remember {mutableStateOf(false)}
    val sourcePicker=rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) {uri ->
        val id=reselectId;reselectId=null
        if(uri!=null && id!=null) {
            actionId=id
            scope.launch {
                var resumed=false
                try {
                    resumed=actions.reselect(id,uri.toString())
                    message=if(resumed) "已核对原文件，继续上传" else "文件与原任务不匹配，或任务状态已变化，请重新确认"
                } catch(e:CancellationException) {throw e}
                catch(_:Exception) {message="无法读取所选文件，请检查读取权限和手机剩余空间"}
                finally {if(runtime.session.session.value.account?.id==accountId) scheduler.schedule(accountId,ScheduleReason.USER_UPLOAD);actionId=null}
            }
        }
    }
    fun act(task:UploadTaskEntity) {
        when(retryAction(task)) {
            RetryAction.RESELECT -> {reselectId=task.taskId;sourcePicker.launch(MediaPicker.request())}
            RetryAction.SIGN_IN -> scope.launch {
                withContext(Dispatchers.IO) {runtime.session.clearLocalSession();runtime.database.uploads().pauseAccount(accountId,System.currentTimeMillis())}
                scheduler.cancel(accountId)
            }
            RetryAction.PROCESSING_INFO -> processingInfo=true
            RetryAction.TRANSFER -> {
                actionId=task.taskId
                scope.launch {
                    var queued=false
                    try {queued=actions.retry(task.taskId);message=if(queued) "已安排重试" else "任务状态已变化或正在收尾，请稍后再试"}
                    catch(e:CancellationException) {throw e}
                    catch(_:Exception) {message="未能安排重试，请稍后再试"}
                    finally {if(runtime.session.session.value.account?.id==accountId) scheduler.schedule(accountId,ScheduleReason.USER_UPLOAD);actionId=null}
                }
            }
            else -> Unit
        }
    }
    LaunchedEffect(initialPlanId,initialEventId) {
        if(initialPlanId!=null && initialEventId!=null) {
            loading=true
            try {
                val repository=org.lifevault.app.feature.plans.PlansRepository(runtime.api)
                val selectedEvent=repository.event(initialEventId)
                check(selectedEvent.planId==initialPlanId)
                val selectedPlan=repository.plan(initialPlanId)
                plan=Choice(selectedPlan.id,selectedPlan.name)
                event=Choice(selectedEvent.id,selectedEvent.name)
            } catch(e:CancellationException) {throw e}
            catch(_:Exception) {message="无法载入上传位置，请重新选择计划和事件"}
            finally {loading=false}
        }
    }
    suspend fun load(type: String, token: String = "") {
        loading = true
        try {
            val path = if (type == "plan") "v1/user/plans/list?pageSize=50" else "v1/user/events/list?planId=${plan!!.id}&pageSize=50"
            val data = JSONObject(runtime.api.request("GET", path + "&pageToken=" + URLEncoder.encode(token, "UTF-8")))
            val array = data.optJSONArray("items")
            val page = (0 until (array?.length() ?: 0)).map { index -> array!!.getJSONObject(index).let { Choice(it.getLong("id"), it.getString("name")) } }
            choices = (if (token.isEmpty()) page else choices + page).distinctBy { it.id }
            nextToken = data.optString("nextPageToken").takeUnless { it == token }.orEmpty()
            selectionType = type
        } catch (e: CancellationException) { throw e }
        catch (_: Exception) { message = "加载失败，请检查网络后重试" }
        finally { loading = false }
    }
    val picker = rememberLauncherForActivityResult(MediaPicker.contract()) { uris ->
        val destination = event
        if (destination != null && uris.isNotEmpty()) {
            busy = true
            scope.launch {
                var added = 0
                try {
                    for (uri in uris) {
                        message = "正在准备影像 ${added + 1}/${uris.size}"
                        val source = runtime.sources.prepare(uri.toString())
                        var stored = false
                        try {
                            val isVideo = source.mimeType.startsWith("video/")
                            require(source.mimeType.startsWith("image/") || isVideo)
                            require(source.sizeBytes in 1..(if (isVideo) 500L else 50L) * 1024 * 1024)
                            check(runtime.session.session.value.account?.id == accountId && runtime.session.session.value.generation == generation)
                            withContext(NonCancellable+Dispatchers.IO) {
                                check(runtime.session.session.value.account?.id == accountId && runtime.session.session.value.generation == generation)
                                UploadRepository(runtime.database.uploads(), accountId, "selection", generation)
                                    .enqueue(accountId, destination.id, source)
                                stored = true
                                added++
                            }
                        } finally { if (!stored) withContext(NonCancellable) { runtime.sources.release(source) } }
                    }
                    message = "已加入 $added 个影像，可在下方查看进度"
                } catch (e: CancellationException) { throw e }
                catch (_: Exception) { message = "已加入 $added 个影像，其余未能准备，请检查文件和剩余空间后重试" }
                finally {
                    if (added > 0) scheduler.schedule(accountId, ScheduleReason.USER_UPLOAD)
                    busy = false
                }
            }
        }
    }
    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        picker.launch(MediaPicker.request())
    }
    val eventScope=if(onlyCurrent) event?.id else null
    val scoped=filterUploads(tasks,UploadFilter.ALL,eventScope)
    val shown=filterUploads(tasks,filter,eventScope)
    val summary=uploadSummary(tasks,eventScope)
    LazyColumn(Modifier.weight(1f),contentPadding=PaddingValues(bottom=24.dp),verticalArrangement=Arrangement.spacedBy(16.dp)) {
    item(key="summary") {
        val done=scoped.sumOf {uploadedBytes(it,observations[it.taskId])}
        val total=scoped.sumOf {it.sizeBytes}
        VaultPanel {
            Text("上传任务进度",style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
            Text(if(total>0) "${(done.toDouble()/total*100).toInt().coerceIn(0,100)}%" else "暂无上传任务",style=MaterialTheme.typography.headlineSmall)
            LinearProgressIndicator(progress={if(total>0) (done.toFloat()/total).coerceIn(0f,1f) else 0f},modifier=Modifier.fillMaxWidth())
            Text("任务已完成 ${summary.completedTasks} / ${summary.totalTasks}",style=MaterialTheme.typography.bodySmall)
            Text("已保存 ${summary.savedMedia} 项影像",style=MaterialTheme.typography.bodySmall)
            if(summary.duplicateTasks>0) Text("重复提醒：${summary.duplicateTasks} 个任务对应已有影像，未新增影像",style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.error)
            if(summary.unconfirmedTasks>0) Text("另有 ${summary.unconfirmedTasks} 个已完成任务的影像待核对",style=MaterialTheme.typography.bodySmall)
        }
        Text("可以切换应用或锁屏，上传进度会保留。",Modifier.padding(top=12.dp),style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
    }
    item(key="selection") {VaultPanel {
    OutlinedButton(enabled = !busy && !loading, modifier = Modifier.fillMaxWidth(), onClick = { scope.launch { load("plan") } }) {
        Text(plan?.name ?: "选择计划")
    }
    OutlinedButton(enabled = plan != null && !busy && !loading, modifier = Modifier.fillMaxWidth(), onClick = { scope.launch { load("event") } }) {
        Text(event?.name ?: "选择事件")
    }
    Button(enabled = event != null && !busy && !loading && visible && actionId==null, modifier = Modifier.fillMaxWidth(), onClick = {
        if (Build.VERSION.SDK_INT >= 33 && ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED)
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        else picker.launch(MediaPicker.request())
    }) { Text(if (busy) "正在准备影像…" else "选择影像并上传") }
    if (message.isNotBlank()) Text(message, style = MaterialTheme.typography.bodyMedium)
    TextButton(onClick = { scope.launch {
        try {
            val report = runtime.uploadDiagnostics(accountId)
            context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("上传诊断", report))
            message = "诊断已复制，不含账号、文件名、地址或凭据"
        } catch (e: CancellationException) { throw e }
        catch (_: Exception) { message = "暂时无法生成诊断，请重试" }
    }
    }) { Text("复制上传诊断") }
    }}
    item(key="filters") {Column(verticalArrangement=Arrangement.spacedBy(8.dp)) {
        if(event!=null) Row(verticalAlignment=androidx.compose.ui.Alignment.CenterVertically) {
            Switch(checked=onlyCurrent,onCheckedChange={onlyCurrent=it})
            Text("只看所选事件",Modifier.padding(start=8.dp))
        }
        Row(Modifier.horizontalScroll(rememberScrollState()),horizontalArrangement=Arrangement.spacedBy(8.dp)) {
            UploadFilter.entries.forEach {choice -> FilterChip(selected=filter==choice,onClick={filter=choice},label={Text(choice.label)})}
        }
        Text("任务已完成 ${summary.completedTasks} / ${summary.totalTasks}",style=MaterialTheme.typography.titleSmall)
        val done=scoped.sumOf {uploadedBytes(it,observations[it.taskId])}
        val total=scoped.sumOf {it.sizeBytes}
        Text("已传输 ${String.format(java.util.Locale.ROOT,"%.1f",done/1048576.0)} / ${String.format(java.util.Locale.ROOT,"%.1f",total/1048576.0)} MiB",style=MaterialTheme.typography.bodySmall)
        if(statusFailed) Text("封面状态暂未更新，联网后会自动重试；已保存的文件不受影响",color=MaterialTheme.colorScheme.error,style=MaterialTheme.typography.bodySmall)
        if(shown.isEmpty()) Text("此分类暂无任务")
    }}
        items(shown, key = { it.taskId }) { task ->
            UploadTaskRow(task, observations[task.taskId], tick,actionId==null,networkAvailable,sharedSavedMediaTaskCount(task,scoped),
                identity={UploadTaskIdentity(task,destinations,media,loader,decodeSlots)}) {act(task)}
            if(actionId==task.taskId) Text("正在处理…",style=MaterialTheme.typography.bodySmall)
        }
    }
    if(processingInfo) AlertDialog(onDismissRequest={processingInfo=false},title={Text("封面处理失败")},
        text={Text("原影像已经保存，封面失败不会重新上传原文件。当前服务暂不支持手动重试封面，原片仍可尝试打开查看。")},
        confirmButton={TextButton(onClick={processingInfo=false}) {Text("知道了")}})
    if (selectionType != null) AlertDialog(onDismissRequest = { if (!loading) selectionType = null }, title = {
        Text(if (selectionType == "plan") "选择计划" else "选择事件")
    }, text = {
        LazyColumn {
            if (choices.isEmpty()) item { Text("暂无可选内容，请先创建计划和事件") }
            items(choices, key = { it.id }) { choice ->
                TextButton(enabled = !loading, onClick = {
                    if (selectionType == "plan") { plan = choice; event = null } else event = choice
                    selectionType = null
                }, modifier = Modifier.fillMaxWidth()) { Text(choice.name) }
            }
            if (nextToken.isNotEmpty()) item {
                TextButton(enabled = !loading, onClick = { val type = selectionType!!; scope.launch { load(type, nextToken) } }) { Text("加载更多") }
            }
        }
    }, confirmButton = { TextButton(onClick = { selectionType = null }) { Text("关闭") } })
}

@Composable
private fun UploadTaskRow(task: UploadTaskEntity, live: UploadObservation?, tick: Long,enabled:Boolean,online:Boolean,sharedMediaTasks:Int,identity:@Composable ()->Unit,onAction:()->Unit) {
    VaultPanel {
        identity()
        val persistedLabel = when (task.state) {
            "saved" -> {
                val savedLabel=if(task.mediaId==null) "任务已完成 · 对应影像待核对" else "已保存"
                savedLabel + when(task.processingStatus) {"failed"->" · 封面处理失败";"ready"->"";else->" · 封面处理中"}
            }
            "preparing" -> "正在准备影像"
            "queued" -> if(online) "等待上传" else "等待网络恢复"
            "uploading" -> "正在上传"
            "confirming" -> "正在确认保存"
            "waiting_network" -> "等待网络恢复"
            "waiting_retry" -> "等待自动重试"
            "paused_auth" -> "需要重新登录"
            "source_unavailable" -> "原文件无法读取，请重新选择"
            "event_unavailable" -> "事件已不可用"
            "failed" -> if(task.errorCode=="40005") "文件信息不符合上传要求，请检查文件后重试" else "上传失败"
            else -> "等待上传"
        }
        val label = if (task.state !in setOf("uploading","confirming") || live == null) persistedLabel else when (live.phase) {
            UploadPhase.AUTHORIZING -> "正在准备上传连接"
            UploadPhase.CHECKING_SOURCE -> "正在核对原文件"
            UploadPhase.CHECKING_PARTS -> "正在核对已上传进度"
            UploadPhase.READING_PART -> "正在读取影像"
            UploadPhase.SENDING_PART -> "正在上传"
            UploadPhase.MERGING, UploadPhase.CONFIRMING -> "正在确认保存"
            UploadPhase.CANCELLED -> "等待恢复上传"
            else -> persistedLabel
        }
        Text(label, style = MaterialTheme.typography.bodySmall)
        if(sharedMediaTasks>1) Text("重复提醒：与另外 ${sharedMediaTasks-1} 个任务对应同一项影像",style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.error)
        val bytes = uploadedBytes(task,live)
        val speed = if (task.state=="uploading" && live?.phase == UploadPhase.SENDING_PART && tick - live.updatedAt < 3000) live.bytesPerSecond else 0
        fun mib(value: Long) = String.format(java.util.Locale.ROOT, "%.1f", value / 1_048_576.0)
        Text("${mib(bytes)} / ${mib(task.sizeBytes)} MiB" + if (speed > 0) " · ${mib(speed)} MiB/s" else "",
            style = MaterialTheme.typography.bodySmall)
        LinearProgressIndicator(progress = { if (task.sizeBytes > 0) (bytes.toFloat() / task.sizeBytes).coerceIn(0f, 1f) else 0f }, modifier = Modifier.fillMaxWidth())
        val action=retryAction(task)
        if(action!=RetryAction.NONE) TextButton(enabled=enabled,onClick=onAction) {
            Text(when(action) {RetryAction.PROCESSING_INFO->"处理说明";RetryAction.RESELECT->"重新选择原文件";RetryAction.SIGN_IN->"重新登录";else->"重试上传"})
        }
    }
}
