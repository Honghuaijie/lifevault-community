package org.lifevault.app.core.background

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import java.io.File
import kotlinx.coroutines.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.lifevault.app.BuildConfig
import org.lifevault.app.core.database.UploadDatabase
import org.lifevault.app.core.media.*
import org.lifevault.app.core.network.*
import org.lifevault.app.core.upload.*

class UploadRuntime private constructor(private val context: Context) {
    private val baseUrl = BuildConfig.API_BASE_URL.toHttpUrl()
    val session = SessionCoordinator(baseUrl, SecureCookieStore(context, baseUrl.toString()))
    val database = UploadDatabase.open(context)
    val api = ApiClient(session)
    private val diagnosticFile = File(context.noBackupFilesDir, "upload-diagnostics.txt")
    val telemetry = UploadTelemetry(reportSink = { diagnosticFile.writeText(it) },
        initialReport = runCatching { diagnosticFile.readText() }.getOrDefault(""))
    val sources = SourceResolver(AndroidSourceAccess(context.contentResolver),
        DurableSourceFiles(File(context.noBackupFilesDir, "upload-sources")), 500L * 1024 * 1024,
        { database.uploads().sourceReferences(it) > 0 })

    fun online(): Boolean {
        val connectivity = context.getSystemService(ConnectivityManager::class.java)
        val capabilities = connectivity.getNetworkCapabilities(connectivity.activeNetwork) ?: return false
        return capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
    }

    suspend fun uploadDiagnostics(accountId: Long): String = withContext(Dispatchers.IO) {
        val spec = UploadSchedulePolicy.forAccount(android.os.Build.VERSION.SDK_INT, accountId)
        val executor = try {
            if (android.os.Build.VERSION.SDK_INT >= 34) {
                val scheduler = context.getSystemService(android.app.job.JobScheduler::class.java).forNamespace(spec.uniqueName)
                "pendingJobs=${scheduler.allPendingJobs.size}"
            } else {
                val work = androidx.work.WorkManager.getInstance(context).getWorkInfosForUniqueWork(spec.uniqueName)
                    .get(2, java.util.concurrent.TimeUnit.SECONDS)
                work.groupingBy { it.state }.eachCount().toSortedMap(compareBy { it.name })
                    .entries.joinToString(" ") { "${it.key}=${it.value}" } +
                    " maxRunAttempts=${work.maxOfOrNull { it.runAttemptCount } ?: 0}"
            }
        } catch (_: Exception) { "executorSnapshot=unavailable" }
        "LifeVault ${BuildConfig.VERSION_NAME}; Android API ${android.os.Build.VERSION.SDK_INT}\n" +
            "online=${online()} running=${UploadProcessState.isRunning(accountId)} held=${UploadProcessState.isHeld(accountId)} installing=${UploadProcessState.installing}\n" +
            "executor=${spec.executor} $executor\n" +
            uploadTaskDiagnostics(database.uploads().list(accountId), System.currentTimeMillis()) +
            "--- phase history (independent labels) ---\n" + telemetry.report()
    }

    suspend fun run(accountId: Long, progress: (String, Long, Long) -> Unit): RunOutcome = withContext(Dispatchers.IO) {
        val token = UploadProcessState.begin(accountId, currentCoroutineContext().job) ?: return@withContext RunOutcome.ALREADY_RUNNING
        val dao = database.uploads()
        try {
            UploadRunner(RoomUploadRunStore(dao), session.session, { id, owner, generation ->
                val store = RoomUploadTaskStore(dao, accountId, owner, generation)
                UploadEngine(store, ServerUploadApi(api), TencentCosMultipartClient(context), ResolverUploadSources(sources),
                    online = ::online, progress = { taskId, done, total ->
                        telemetry.progress(taskId, done, total)
                        progress(taskId, done, total)
                    }, phase = telemetry::phase, failure = telemetry::failure).run(id)
            }, ::online, queueChanges = UploadProcessState.queueChanges(accountId)).run(accountId)
        } catch (e: CancellationException) { throw e }
        catch (e: Exception) { telemetry.failure("executor", e); throw e }
        finally { UploadProcessState.end(accountId, token) }
    }

    suspend fun pauseUploads(accountId: Long) = withContext(Dispatchers.IO + NonCancellable) {
        // 先阻止新执行器，再取消并等待当前传输完成清理，最后持久化暂停状态。
        val active = UploadProcessState.holdAccount(accountId, session.session.value.generation)
        UploadScheduler(context).cancel(accountId)
        active?.cancelAndJoin()
        database.uploads().pauseAccount(accountId, System.currentTimeMillis())
    }

    suspend fun resumeUploadsAfterRejectedPassword(accountId: Long, generation: Long) =
        withContext(Dispatchers.Main.immediate) {
            val current = session.session.value
            check(current.account?.id == accountId && current.generation == generation) {
                "登录账号已变化，请重新进入账号设置"
            }
            UploadProcessState.releaseAccount(accountId)
            // 系统暂缓调度时保留队列，下次回到前台仍可继续。
            UploadScheduler(context).schedule(accountId, ScheduleReason.APP_VISIBLE)
            Unit
        }

    private val mutableUpdateInstalling = kotlinx.coroutines.flow.MutableStateFlow(false)
    val updateInstalling: kotlinx.coroutines.flow.StateFlow<Boolean> = mutableUpdateInstalling
    private var installGuard: org.lifevault.app.core.update.InstallUploadGuard? = null

    suspend fun prepareUpdateInstall() = session.accountOperation.run {
        check(installGuard == null) { "更新安装正在处理中" }
        val identity = session.session.value
        val id = identity.account?.id
        val previouslyHeld = id?.let(UploadProcessState::isHeld) ?: false
        val guard = org.lifevault.app.core.update.InstallUploadGuard(
            UploadProcessState::holdForInstall, UploadProcessState::releaseInstall,
            pause = { if (id != null) pauseUploads(id) },
            resume = {
                if (id != null && !previouslyHeld && session.session.value == identity)
                    UploadProcessState.releaseAccount(id)
                session.session.value.account?.id?.let { UploadScheduler(context).schedule(it, ScheduleReason.APP_VISIBLE) }
            },
        )
        installGuard = guard
        mutableUpdateInstalling.value = true
        try { guard.prepare() }
        catch (e: Exception) { installGuard = null; mutableUpdateInstalling.value = false; throw e }
    }

    fun finishUpdateInstall() {
        try { installGuard?.finish() }
        finally { installGuard = null; mutableUpdateInstalling.value = false }
    }

    companion object {
        private val mutex = Mutex()
        private var instance: UploadRuntime? = null
        suspend fun get(context: Context): UploadRuntime = withContext(Dispatchers.IO) {
            mutex.withLock {
                instance ?: UploadRuntime(context.applicationContext).also {
                    it.database.uploads().recoverAfterProcessStart(System.currentTimeMillis())
                    instance = it
                }
            }
        }
    }
}
