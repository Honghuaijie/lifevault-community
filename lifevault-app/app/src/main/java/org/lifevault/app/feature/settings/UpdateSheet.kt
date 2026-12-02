package org.lifevault.app.feature.settings

import android.content.Intent
import androidx.core.net.toUri
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.work.WorkInfo
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.flowOf
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.lifevault.app.BuildConfig
import org.lifevault.app.core.background.*
import org.lifevault.app.core.update.*

@Composable
fun UpdateSheet(runtime: UploadRuntime, onClose: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val downloads = remember { UpdateDownloads(context.applicationContext) }
    var manifest by remember { mutableStateOf(downloads.selected()?.takeIf { it.versionCode > BuildConfig.VERSION_CODE }) }
    var workId by remember { mutableStateOf(downloads.workId()) }
    val work by remember(workId) {
        workId?.let { downloads.manager.getWorkInfoByIdFlow(it) } ?: flowOf<WorkInfo?>(null)
    }.collectAsState(initial = null)
    var checking by remember { mutableStateOf(false) }
    var starting by remember { mutableStateOf(false) }
    var preparing by remember { mutableStateOf(false) }
    val handoff by runtime.updateInstalling.collectAsState()
    val installing = preparing || handoff
    var message by rememberSaveable { mutableStateOf("") }
    val accountBusy by runtime.session.accountOperation.busy.collectAsState()
    val active = starting || work?.state in setOf(WorkInfo.State.ENQUEUED, WorkInfo.State.RUNNING, WorkInfo.State.BLOCKED)
    val selected = manifest
    val compatible = selected != null && selected.applicationId == context.packageName && selected.minSdk <= Build.VERSION.SDK_INT
    val ready = !active && selected != null && work?.id == workId && work?.state == WorkInfo.State.SUCCEEDED &&
        downloads.selected()?.sha256 == selected.sha256 && downloads.file(selected).isFile

    fun finishInstallation() {
        runtime.finishUpdateInstall()
        preparing = false
    }
    val installer = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        finishInstallation()
        message = "已返回 App；取消安装可再次尝试，原上传任务已保留。"
    }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        message = if (context.packageManager.canRequestPackageInstalls()) "已允许安装，请点击安装新版。" else "未允许安装，可稍后重试。"
    }
    LaunchedEffect(work?.id) { if (work?.id == workId) starting = false }
    AlertDialog(
        onDismissRequest = { if (!installing) onClose() },
        title = { Text("应用更新") },
        text = {
            Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text("当前版本 ${BuildConfig.VERSION_NAME}")
                if (selected != null) {
                    Text("发现新版本 ${selected.versionName}", style = MaterialTheme.typography.titleMedium)
                    Text(selected.releaseNotes.ifBlank { "修复问题并改善使用体验。" })
                    Text("安装包 %.1f MB".format(selected.apkSize / 1048576.0))
                    if (!compatible) Text(if (selected.applicationId != context.packageName)
                        "更新包与当前应用不匹配，请稍后重试。" else "新版需要 Android API ${selected.minSdk} 或更高版本。")
                }
                if (checking) { LinearProgressIndicator(Modifier.fillMaxWidth()); Text("正在检查更新…") }
                if (active) {
                    val total = work?.progress?.getLong("total", 0) ?: 0
                    val done = work?.progress?.getLong("done", 0) ?: 0
                    if (total > 0) {
                        LinearProgressIndicator(progress = { (done.toFloat() / total).coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
                        Text("已下载 ${(100 * done / total).coerceIn(0, 100)}%")
                    } else { LinearProgressIndicator(Modifier.fillMaxWidth()); Text("等待网络或系统调度…") }
                    TextButton(onClick = { workId?.let { downloads.manager.cancelWorkById(it) } }, enabled = !installing) { Text("暂停下载") }
                }
                if (work?.state == WorkInfo.State.FAILED)
                    Text(work?.outputData?.getString("error") ?: "下载失败，可重试。")
                if (work?.state == WorkInfo.State.CANCELLED) Text("下载已暂停，进度已保留。")
                if (message.isNotEmpty()) Text(message)
                if (installing) { LinearProgressIndicator(Modifier.fillMaxWidth()); Text("正在保存上传断点并准备安装…") }
                TextButton(enabled = !checking && !active && !installing, onClick = {
                    checking = true; message = ""
                    scope.launch {
                        try {
                            val result = UpdateClient(BuildConfig.UPDATE_MANIFEST_URL.toHttpUrl(), BuildConfig.VERSION_CODE.toLong()).check()
                            withContext(Dispatchers.IO) { downloads.recordCheck(result) }
                            workId = downloads.workId()
                            manifest = result
                            message = if (result == null) "已是最新版本" else ""
                        } catch (e: CancellationException) { throw e }
                        catch (_: Exception) { message = "检查更新失败，请稍后重试。当前版本仍可正常使用。" }
                        finally { checking = false }
                    }
                }) { Text("检查更新") }
                if (selected != null && compatible && !ready) {
                    Button(enabled = !active && !installing && !checking, onClick = {
                        try { starting = true; workId = downloads.start(selected); message = "" }
                        catch (_: Exception) { starting = false; message = "无法开始下载，请重试。" }
                    }) { Text(if (work?.state in setOf(WorkInfo.State.CANCELLED, WorkInfo.State.FAILED)) "继续下载" else "下载新版") }
                }
                if (ready && compatible) {
                    Button(enabled = !installing && !accountBusy && !checking, onClick = {
                        if (!context.packageManager.canRequestPackageInstalls()) {
                            try {
                                permission.launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, "package:${context.packageName}".toUri()))
                            } catch (_: Exception) { message = "无法打开安装权限设置，请在系统设置中允许此应用安装。" }
                        } else {
                            preparing = true; message = ""
                            scope.launch {
                                var handedOff = false
                                try {
                                    val intent = withContext(Dispatchers.IO) {
                                        UpdateInstaller(context).intent(downloads.file(selected), selected)
                                    }
                                    runtime.prepareUpdateInstall()
                                    ensureActive()
                                    installer.launch(intent)
                                    handedOff = true
                                } catch (e: CancellationException) { throw e }
                                catch (_: Exception) { message = "暂时无法安装，上传任务已保留，请重试。" }
                                finally { if (!handedOff) finishInstallation() }
                            }
                        }
                    }) { Text("安装新版") }
                }
            }
        },
        confirmButton = { TextButton(enabled = !installing, onClick = onClose) { Text(if (active) "后台下载" else "关闭") } },
    )
}
