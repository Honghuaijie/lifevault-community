package org.lifevault.app.feature.events

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import org.lifevault.app.core.design.vaultFieldColors
import androidx.compose.ui.Modifier
import org.lifevault.app.core.design.VaultPanel
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp

private fun styled(block:NoteBlock):AnnotatedString = buildAnnotatedString {
    append(block.text)
    block.bold.forEachIndexed {index,bold->if(bold) addStyle(SpanStyle(fontWeight=FontWeight.Bold),index,index+1)}
}

@Composable
fun NoteSummary(raw:String,expandInDialog:Boolean=false) {
    var expanded by remember(raw) {mutableStateOf(false)}
    val parsed=remember(raw) {NoteCodec.decode(raw)}
    val blocks=remember(raw) {parsed.document?.let(NoteCodec::blocks).orEmpty()}
    if(raw.isNotBlank() && (parsed.problem!=null || blocks.any {it.text.isNotBlank()})) {
        if(expandInDialog) {
            OutlinedButton(onClick={expanded=true},modifier=Modifier.fillMaxWidth().heightIn(min=48.dp)) {Text("展开心得")}
            if(expanded) AlertDialog(onDismissRequest={expanded=false},title={Text("事件心得")},
                text={Column(Modifier.heightIn(max=360.dp).verticalScroll(rememberScrollState()),verticalArrangement=Arrangement.spacedBy(12.dp)) {
                    NoteContent(blocks,parsed.problem)
                }},confirmButton={TextButton(onClick={expanded=false}) {Text("关闭")}})
            return
        }
        VaultPanel {
        TextButton(onClick={expanded=!expanded}) {Text(if(expanded) "收起心得" else "展开心得")}
        if(expanded) NoteContent(blocks,parsed.problem)
        }
    }
}

@Composable
private fun NoteContent(blocks:List<NoteBlock>,problem:String?) {
            if(problem!=null) Text(problem,color=MaterialTheme.colorScheme.error)
            else blocks.forEach {block ->
                Column(Modifier.padding(start=(block.depth.coerceAtMost(4)*12).dp)) {
                    if(block.label!="正文") Text(block.label,style=MaterialTheme.typography.labelMedium,color=MaterialTheme.colorScheme.primary)
                    Text(styled(block),style=when {block.label.endsWith("H1")->MaterialTheme.typography.headlineSmall;block.label.endsWith("H2")->MaterialTheme.typography.titleLarge;else->MaterialTheme.typography.bodyLarge})
                }
            }
}

@Composable
fun NoteEditor(raw:String,enabled:Boolean,onChange:(String)->Unit) {
    val parsed=remember(raw) {NoteCodec.decode(raw)}
    val document=parsed.document
    if(document==null) {Text(parsed.problem.orEmpty(),color=MaterialTheme.colorScheme.error);return}
    var error by remember {mutableStateOf<String?>(null)}
    fun update(action:()->NoteDocument) {
        try {onChange(NoteCodec.encode(action()));error=null}
        catch(_:IllegalArgumentException) {error="心得过长或格式不支持，修改未应用"}
    }
    val blocks=remember(raw) {NoteCodec.blocks(document)}
    Row(Modifier.horizontalScroll(rememberScrollState()),horizontalArrangement=Arrangement.spacedBy(8.dp)) {
        listOf("正文" to "paragraph","H1" to "h1","H2" to "h2","无序列表" to "bulletList","有序列表" to "orderedList","引用" to "blockquote").forEach {(label,style)->
            OutlinedButton(enabled=enabled,onClick={update {NoteCodec.append(document,style)}}) {Text("+ $label")}
        }
    }
    if(blocks.isEmpty()) Text("添加一段文字，记录这次经历。",color=MaterialTheme.colorScheme.onSurfaceVariant)
    blocks.forEach {block -> key(block.path) {
        var value by remember {mutableStateOf(TextFieldValue(styled(block)))}
        // Keep IME selection/composition across unrelated edits and refresh only external changes.
        if(value.text!=block.text || value.annotatedString!=styled(block)) value=value.copy(annotatedString=styled(block))
        Column(Modifier.padding(start=(block.depth.coerceAtMost(3)*8).dp),verticalArrangement=Arrangement.spacedBy(4.dp)) {
            OutlinedTextField(value=value,onValueChange={next ->
                if(next.text!=block.text) update {NoteCodec.editBlock(document,block.path,next.text)}
                value=next
            },enabled=enabled,colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label={Text(block.label)},modifier=Modifier.fillMaxWidth(),minLines=2)
            TextButton(enabled=enabled && !value.selection.collapsed,onClick={update {NoteCodec.toggleBold(document,block.path,value.selection.start,value.selection.end)}}) {Text("加粗 / 取消加粗")}
        }
    }}
    if(error!=null) Text(error!!,color=MaterialTheme.colorScheme.error)
}
