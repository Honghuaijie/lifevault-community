package org.lifevault.app.feature.events

import android.app.DatePickerDialog
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import org.lifevault.app.core.design.vaultFieldColors
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.lifevault.app.core.model.*
import org.lifevault.app.core.network.ApiFailure
import org.lifevault.app.feature.plans.PlansRepository
import java.time.LocalDate
import org.lifevault.app.core.design.VaultPanel

data class ManagementResult(val kind:String,val id:Long,val planId:Long,val oldPlanId:Long=planId)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ManagementEditor(target:String,read:PlansRepository,write:EventsRepository,onClose:()->Unit,onDone:(ManagementResult)->Unit) {
    // plan:id (0=create), event:id:planId (0=create)
    val pieces=target.split(':');val isPlan=pieces[0]=="plan";val id=pieces[1].toLong()
    var plan by remember(target) {mutableStateOf<Plan?>(null)}
    var event by remember(target) {mutableStateOf<Event?>(null)}
    var loaded by remember(target) {mutableStateOf(false)}
    var loadError by remember(target) {mutableStateOf(false)}
    var retry by remember {mutableIntStateOf(0)}
    LaunchedEffect(target,retry) {
        loadError=false
        try {
            if(isPlan && id>0) plan=read.plan(id)
            if(!isPlan) {
                if(id>0) event=read.event(id)
                plan=read.plan(event?.planId?:pieces[2].toLong())
            }
            loaded=true
        } catch(e:CancellationException) {throw e} catch(_:Exception) {loadError=true}
    }
    Dialog(onDismissRequest={if(!loaded) onClose()},properties=DialogProperties(usePlatformDefaultWidth=false,dismissOnBackPress=false,dismissOnClickOutside=false)) {
        Surface(Modifier.fillMaxSize().safeDrawingPadding()) {
            if(!loaded) Column(Modifier.padding(24.dp)) {
                TextButton(onClick=onClose) {Text("返回")}
                if(loadError) TextButton(onClick={retry++}) {Text("加载失败，点击重试")} else CircularProgressIndicator()
                BackHandler {onClose()}
            } else EditorFields(isPlan,id,plan,event,read,write,onClose,onDone)
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun EditorFields(isPlan:Boolean,id:Long,plan:Plan?,event:Event?,read:PlansRepository,write:EventsRepository,onClose:()->Unit,onDone:(ManagementResult)->Unit) {
    val originalName=if(isPlan) plan?.name.orEmpty() else event?.name.orEmpty()
    val originalDate=event?.eventDate?:LocalDate.now().toString()
    var name by rememberSaveable {mutableStateOf(originalName)}
    var description by rememberSaveable {mutableStateOf(plan?.description.orEmpty())}
    var date by rememberSaveable {mutableStateOf(originalDate)}
    var location by rememberSaveable {mutableStateOf(event?.location.orEmpty())}
    val originalNote=event?.noteJson.orEmpty()
    var note by rememberSaveable {mutableStateOf(originalNote)}
    var noteExpanded by rememberSaveable {mutableStateOf(false)}
    var busy by remember {mutableStateOf(false)}
    var error by remember {mutableStateOf<String?>(null)}
    var errors by remember {mutableStateOf(emptyMap<String,String>())}
    var discard by remember {mutableStateOf(false)}
    var deleting by remember {mutableStateOf(false)}
    var moving by remember {mutableStateOf(false)}
    var moveTarget by remember {mutableStateOf<Plan?>(null)}
    val scope=rememberCoroutineScope();val context=LocalContext.current
    val dirty=name!=originalName || if(isPlan) description!=plan?.description.orEmpty() else date!=originalDate || location!=event?.location.orEmpty() || note!=originalNote
    fun close() {if(busy) return;if(dirty) discard=true else onClose()}
    fun perform(action:suspend ()->ManagementResult) {
        if(busy) return
        busy=true;error=null
        scope.launch {
            try {onDone(action())}
            catch(e:CancellationException) {throw e}
            catch(e:Exception) {error=when(e) {is ApiFailure->e.message;is IllegalArgumentException->e.message;else->"操作未完成，请检查网络后重试"}}
            finally {busy=false}
        }
    }
    BackHandler {close()}
    Scaffold(topBar={CenterAlignedTopAppBar(title={Text((if(id==0L) "新建" else "编辑")+if(isPlan) "计划" else "事件")},navigationIcon={TextButton(enabled=!busy,onClick={close()}) {Text("取消")}})}) {padding->
        Column(Modifier.fillMaxSize().padding(padding).imePadding().verticalScroll(rememberScrollState()).padding(20.dp),verticalArrangement=Arrangement.spacedBy(16.dp)) {
            if(isPlan && id==0L) {
                Text("想留下怎样的回忆？",style=MaterialTheme.typography.headlineSmall)
                Text("把相关的经历放在同一个计划里。",style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if(!isPlan) Text("所属计划：${plan?.name.orEmpty()}",color=MaterialTheme.colorScheme.onSurfaceVariant)
            OutlinedTextField(name,{name=it},enabled=!busy,colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label={Text("名称")},isError=errors.containsKey("name"),supportingText={errors["name"]?.let {Text(it)}},modifier=Modifier.fillMaxWidth())
            if(isPlan) OutlinedTextField(description,{description=it},enabled=!busy,colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label={Text("简介（选填）")},isError=errors.containsKey("description"),supportingText={errors["description"]?.let {Text(it)}},modifier=Modifier.fillMaxWidth(),minLines=3)
            else {
                OutlinedButton(enabled=!busy,onClick={
                    val current=runCatching {LocalDate.parse(date)}.getOrDefault(LocalDate.now())
                    DatePickerDialog(context,{_,year,month,day->date=LocalDate.of(year,month+1,day).toString()},current.year,current.monthValue-1,current.dayOfMonth).show()
                }) {Text("日期：$date")}
                errors["date"]?.let {Text(it,color=MaterialTheme.colorScheme.error)}
                OutlinedTextField(location,{location=it},enabled=!busy,colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label={Text("地点（选填）")},isError=errors.containsKey("location"),supportingText={errors["location"]?.let {Text(it)}},modifier=Modifier.fillMaxWidth())
                TextButton(enabled=!busy,onClick={noteExpanded=!noteExpanded}) {Text(if(noteExpanded) "收起心得" else "心得（选填）")}
                if(noteExpanded) NoteEditor(note,!busy) {note=it}
                errors["note"]?.let {Text(it,color=MaterialTheme.colorScheme.error)}
            }
            if(isPlan) VaultPanel {
                Text("封面会自动生成",style=MaterialTheme.typography.titleSmall)
                Text("有影像后，这里会选取最近上传影像的事件封面，组成计划拼图。",style=MaterialTheme.typography.bodySmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if(error!=null) Text(error!!,color=MaterialTheme.colorScheme.error)
            Button(enabled=!busy,shape=MaterialTheme.shapes.medium,modifier=Modifier.fillMaxWidth().heightIn(min=52.dp),onClick={
                val draft=EventDraft(plan?.id?:0,name,date,location,originalNote,if(note!=originalNote) NoteDocument(note) else null)
                errors=if(isPlan) buildMap {
                    if(name.isBlank() || name.trim().codePointCount(0,name.trim().length)>100) put("name","名称需填写，最多 100 字")
                    if(description.codePointCount(0,description.length)>500) put("description","简介最多 500 字")
                } else EventValidation.errors(draft)
                if(errors.isEmpty()) perform {
                    if(isPlan) ManagementResult("planSaved",write.savePlan(id.takeIf {it>0},name,description),0)
                    else ManagementResult("eventSaved",write.saveEvent(id.takeIf {it>0},draft),draft.planId)
                }
            }) {Text(if(busy) "正在处理…" else "保存")}
            if(id>0) {
                if(!isPlan) OutlinedButton(enabled=!busy,onClick={if(dirty) error="请先保存修改，再移动事件" else moving=true}) {Text("移动到其他计划")}
                TextButton(enabled=!busy,onClick={
                    if(isPlan && (plan?.eventCount?:0)>0) error="计划中仍有事件，请先移动或删除事件" else deleting=true
                }) {Text(if(isPlan) "删除计划" else "删除事件",color=MaterialTheme.colorScheme.error)}
            }
        }
    }
    if(discard) AlertDialog(onDismissRequest={discard=false},title={Text("放弃未保存的修改？")},confirmButton={TextButton(onClick=onClose) {Text("放弃修改")}},dismissButton={TextButton(onClick={discard=false}) {Text("继续编辑")}})
    if(deleting) AlertDialog(onDismissRequest={if(!busy) deleting=false},title={Text(if(isPlan) "删除这个计划？" else "将事件移入回收站？")},text={Text(if(isPlan) "仅能删除不含任何事件的计划，包括回收站中的事件。删除后无法恢复计划。" else "事件及其影像将移入回收站。未保存的修改不会保留。")},confirmButton={TextButton(enabled=!busy,onClick={
        deleting=false;perform {
            if(isPlan) {write.deletePlan(plan!!);ManagementResult("planDeleted",id,0)}
            else {write.deleteEvent(id);ManagementResult("eventDeleted",id,plan!!.id)}
        }
    }) {Text("确认删除")}},dismissButton={TextButton(enabled=!busy,onClick={deleting=false}) {Text("取消")}})
    if(moving) MovePlanPicker(read,plan!!.id,onClose={moving=false},onPick={moveTarget=it;moving=false})
    moveTarget?.let {selected -> AlertDialog(onDismissRequest={if(!busy) moveTarget=null},title={Text("移动事件")},text={Text("移动到「${selected.name}」？")},confirmButton={TextButton(enabled=!busy,onClick={moveTarget=null;perform {write.move(id,selected.id);ManagementResult("eventMoved",id,selected.id,plan!!.id)}}) {Text("确认移动")}},dismissButton={TextButton(enabled=!busy,onClick={moveTarget=null}) {Text("取消")}}) }
}

@Composable
private fun MovePlanPicker(read:PlansRepository,current:Long,onClose:()->Unit,onPick:(Plan)->Unit) {
    val pager=remember {org.lifevault.app.feature.plans.PagedList<Plan>({it.id},read::list)}
    val state by pager.state.collectAsState();val scope=rememberCoroutineScope()
    LaunchedEffect(Unit) {pager.loadNext()}
    AlertDialog(onDismissRequest=onClose,title={Text("选择目标计划")},text={
        Column(Modifier.heightIn(max=420.dp).verticalScroll(rememberScrollState())) {
            state.items.filter {it.id!=current}.forEach {plan -> TextButton(onClick={onPick(plan)},modifier=Modifier.fillMaxWidth()) {Text(plan.name)} }
            if(state.loading) CircularProgressIndicator()
            if(state.error) TextButton(onClick={scope.launch {pager.retry()}}) {Text("加载失败，重试")}
            else if(state.next!=null) TextButton(onClick={scope.launch {pager.loadNext()}}) {Text("加载更多")}
            else if(state.loaded && state.items.none {it.id!=current}) Text("没有其他计划，请先创建一个计划")
        }
    },confirmButton={TextButton(onClick=onClose) {Text("取消")}})
}
