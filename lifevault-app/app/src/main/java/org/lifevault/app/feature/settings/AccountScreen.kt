package org.lifevault.app.feature.settings

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import org.lifevault.app.core.design.vaultFieldColors
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.lifevault.app.core.design.VaultPanel
import org.lifevault.app.core.design.ContentState
import org.lifevault.app.core.design.actionError

@Composable
fun AccountScreen(repository: AccountRepository, logout: suspend (Boolean) -> Unit,
    changePassword: suspend (String,String) -> Unit, onBusy: (Boolean) -> Unit, operationBusy: Boolean = false) {
    var account by remember { mutableStateOf<AccountDetails?>(null) }
    var loadError by remember { mutableStateOf(false) }
    var attempt by remember { mutableIntStateOf(0) }
    var current by remember { mutableStateOf("") }
    var replacement by remember { mutableStateOf("") }
    var confirmation by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var pending by remember { mutableStateOf<String?>(null) }
    var localBusy by remember { mutableStateOf(false) }
    val busy = localBusy || operationBusy
    val scope = rememberCoroutineScope()
    BackHandler(busy) {}
    DisposableEffect(Unit) { onDispose { onBusy(false) } }
    LaunchedEffect(attempt) {
        loadError = false
        try { account = repository.get() }
        catch (e: CancellationException) { throw e }
        catch (_: Exception) { loadError = true }
    }
    Column(Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp)) {
        VaultPanel {
            Text("当前账号", style = MaterialTheme.typography.titleLarge)
            if (loadError) ContentState("账号信息加载失败", onRetry = { attempt++ })
            else if (account == null) ContentState("正在加载账号…", loading = true)
            account?.let {
                Text(it.username)
                Text("创建时间：${displayDate(it.createdAt)}", style = MaterialTheme.typography.bodyMedium)
        }
        }
        VaultPanel {
            Text("修改密码", style = MaterialTheme.typography.titleLarge)
            PasswordInput("当前密码", current, !busy) { current = it; error = null }
            PasswordInput("新密码（至少 8 个字符）", replacement, !busy) { replacement = it; error = null }
            PasswordInput("再次输入新密码", confirmation, !busy) { confirmation = it; error = null }
            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            Button(enabled = !busy, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp), onClick = {
                error = passwordError(current, replacement, confirmation)
                if (error == null) pending = "password"
            }) { Text("修改密码") }
        }
        VaultPanel {
            Text("设备登录", style = MaterialTheme.typography.titleLarge)
            Text("退出会暂停本机上传，保留任务与断点。同账号重新登录后可继续。")
            OutlinedButton(enabled = !busy, modifier = Modifier.fillMaxWidth(), onClick = { pending = "logout" }) { Text("退出当前设备") }
            OutlinedButton(enabled = !busy, modifier = Modifier.fillMaxWidth(), onClick = { pending = "all" }) { Text("退出所有设备", color = MaterialTheme.colorScheme.error) }
        }
        if (busy) ContentState("正在保存上传进度并处理账号操作…", loading = true)
    }
    pending?.let { action ->
        AlertDialog(onDismissRequest = { if (!busy) pending = null },
            title = { Text(when(action) { "password" -> "确认修改密码"; "all" -> "退出所有设备"; else -> "退出当前设备" }) },
            text = { Text(if (action == "password") "修改成功后所有设备需要重新登录。本机上传将暂停，任务和断点保留。"
                else "本机上传将暂停，任务和断点保留。" + if(action == "all") "其他设备下次验证会话时需要重新登录。" else "确认退出当前设备吗？") },
            confirmButton = { TextButton(enabled = !busy, onClick = {
                localBusy = true; onBusy(true); error = null
                scope.launch {
                    try {
                        if (action == "password") changePassword(current,replacement) else logout(action == "all")
                        current = ""; replacement = ""; confirmation = ""
                    } catch (e: CancellationException) { throw e }
                    catch (e: Exception) { error = if(e is AccountActionFailure) {
                        actionError(e.cause as Exception,"账号操作失败，请重试") +
                            if(e.uploadsPaused) "。上传任务已暂停，可重试本次操作。" else "。尚未完成上传暂停，账号操作未提交，请重试。"
                    } else actionError(e,"账号操作失败，请重试") }
                    finally { pending = null; localBusy = false; onBusy(false) }
                }
            }) { Text(if (busy) "处理中…" else "确认") } },
            dismissButton = { TextButton(enabled = !busy, onClick = { pending = null }) { Text("取消") } })
    }
}

@Composable
private fun PasswordInput(label: String, value: String, enabled: Boolean, onChange: (String) -> Unit) {
    OutlinedTextField(value,onChange,colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label = { Text(label) },enabled = enabled,singleLine = true,
        visualTransformation = PasswordVisualTransformation(),keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
        modifier = Modifier.fillMaxWidth().semantics { contentType = if(label == "当前密码") ContentType.Password else ContentType.NewPassword })
}

fun displayDate(value: String): String = runCatching {
    java.time.Instant.parse(value).atZone(java.time.ZoneId.systemDefault())
        .format(java.time.format.DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm"))
}.getOrDefault(value.ifBlank { "未知时间" })
