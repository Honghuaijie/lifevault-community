package org.lifevault.app

import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.*
import org.lifevault.app.core.background.*
import org.lifevault.app.core.update.*
import java.io.File

/** Bundled payload is provided only by the probe packaging script, never in release builds. */
@Composable
fun UpdateProbe(runtime: UploadRuntime, accountId: Long?, scheduler: UploadScheduler) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var available by remember { mutableStateOf(false) }
    var busy by rememberSaveable { mutableStateOf(false) }
    var message by rememberSaveable { mutableStateOf("") }
    val currentAccount by rememberUpdatedState(accountId)
    fun resume() {
        UploadProcessState.releaseInstall()
        busy = false
        currentAccount?.let { scheduler.schedule(it, ScheduleReason.APP_VISIBLE) }
    }
    val install = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        resume()
        message = "已返回 App，未完成的上传会继续；安装成功后请核对版本。"
    }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        message = "允许安装后，再次点击安装验证新版。"
    }
    LaunchedEffect(Unit) {
        available = withContext(Dispatchers.IO) { runCatching { context.assets.open("update-probe/manifest.json").close() }.isSuccess }
    }
    Text("版本 ${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})", style = MaterialTheme.typography.bodySmall)
    if (available) {
        TextButton(enabled = !busy, onClick = {
            if (!context.packageManager.canRequestPackageInstalls()) {
                permission.launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}")))
            } else {
                busy = true
                scope.launch {
                    var handedOff = false
                    var held = false
                    try {
                        message = "正在校验新版…"
                        val (file, manifest) = withContext(Dispatchers.IO) {
                            val manifest = context.assets.open("update-probe/manifest.json").bufferedReader().use { parseUpdateManifest(it.readText()) }
                            val directory = File(context.cacheDir, "verified-updates").apply { mkdirs() }
                            val file = File(directory, "candidate.apk")
                            context.assets.open("update-probe/candidate.apk").use { input -> file.outputStream().use { input.copyTo(it) } }
                            check(UpdateInstaller(context).verify(file, manifest))
                            file to manifest
                        }
                        UploadProcessState.holdForInstall()
                        held = true
                        message = "正在保存上传断点…"
                        currentAccount?.let { id ->
                            scheduler.cancel(id)
                            withTimeout(15_000) { while (UploadProcessState.isRunning(id)) delay(100) }
                        }
                        val intent = withContext(Dispatchers.IO) { UpdateInstaller(context).intent(file, manifest) }
                        message = "请在系统界面确认安装；取消后可继续上传。"
                        install.launch(intent)
                        handedOff = true
                    } catch (e: CancellationException) { throw e }
                    catch (_: Exception) { message = "暂时无法安装，已保留上传任务，请重试。" }
                    finally {
                        if (!handedOff) { if (held) resume() else busy = false }
                    }
                }
            }
        }) { Text(if (busy) "正在准备更新…" else "安装验证新版") }
    }
    if (message.isNotEmpty()) Text(message, style = MaterialTheme.typography.bodySmall)
}
