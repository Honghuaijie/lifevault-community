package org.lifevault.app.core.background

import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

object UploadProcessState {
    @Volatile var installing: Boolean = false
        private set
    @Synchronized fun holdForInstall() { check(!installing); installing = true }
    @Synchronized fun releaseInstall() { installing = false }
    private val heldAccounts = mutableMapOf<Long, Long>()
    private val jobs = mutableMapOf<Long, kotlinx.coroutines.Job>()
    private val queueChanges = mutableMapOf<Long, kotlinx.coroutines.flow.MutableStateFlow<Long>>()
    @Synchronized fun queueChanges(accountId: Long): kotlinx.coroutines.flow.StateFlow<Long> =
        queueChanges.getOrPut(accountId) { kotlinx.coroutines.flow.MutableStateFlow(0L) }
    @Synchronized fun notifyQueueChanged(accountId: Long) {
        val changes = queueChanges.getOrPut(accountId) { kotlinx.coroutines.flow.MutableStateFlow(0L) }
        changes.value++
    }
    @Synchronized fun holdAccount(accountId: Long, generation: Long = 0): kotlinx.coroutines.Job? {
        heldAccounts[accountId] = generation
        return jobs[accountId]
    }
    @Synchronized fun releaseAccount(accountId: Long) { heldAccounts.remove(accountId) }
    @Synchronized fun resumeAccountForSession(accountId: Long, generation: Long) {
        // 页面重建沿用原 generation，只有新登录才解除退出操作留下的暂停。
        if (heldAccounts[accountId]?.let { it != generation } == true) heldAccounts.remove(accountId)
    }
    @Synchronized fun isHeld(accountId: Long): Boolean = accountId in heldAccounts
    private val owners = ConcurrentHashMap<Long, String>()
    @Synchronized fun begin(accountId: Long, job: kotlinx.coroutines.Job? = null): String? {
        if (installing || accountId in heldAccounts) return null
        val token = UUID.randomUUID().toString()
        if (owners.putIfAbsent(accountId, token) != null) return null
        if (job != null) jobs[accountId] = job
        return token
    }
    @Synchronized fun end(accountId: Long, token: String) {
        if (owners.remove(accountId, token)) jobs.remove(accountId)
    }
    fun isRunning(accountId: Long): Boolean = owners.containsKey(accountId)
}
